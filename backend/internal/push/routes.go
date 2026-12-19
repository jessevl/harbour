// @file routes.go
// @description The push endpoints (docs/api/push.md): the VAPID public key, and a person's subscriptions (list, subscribe, change what a device is told, remove). Endpoints must be https and public (netguard).
// Used by: internal/server (registerRoutes).
package push

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/netguard"
	"harbour/internal/push/webpush"
)

// RetryJob is the job type that tries a push again after a 429 or 5xx.
const RetryJob = "care-notify"

// RegisterRoutes binds the push endpoints. Every handler starts with household.Require; only adults have push (a kid has no device).
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/push/key", s.getKey)
	r.GET("/api/push/subscriptions", s.listSubscriptions)
	r.POST("/api/push/subscriptions", s.subscribe)
	r.PATCH("/api/push/subscriptions/{id}", s.patchSubscription)
	r.DELETE("/api/push/subscriptions/{id}", s.unsubscribe)
}

// RegisterJobs registers the retry of failed sends.
func RegisterJobs(m *jobs.Manager, s *Service) {
	m.Register(RetryJob, s.retryJob, jobs.Options{MaxAttempts: 4, Timeout: 5 * time.Minute})
}

func member(e *core.RequestEvent) (*household.Person, error) {
	return household.Require(e, household.RoleAdult)
}

func (s *Service) getKey(e *core.RequestEvent) error {
	if _, err := member(e); err != nil {
		return err
	}
	k, err := s.vapid()
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]string{"publicKey": k.public})
}

func (s *Service) listSubscriptions(e *core.RequestEvent) error {
	if _, err := member(e); err != nil {
		return err
	}
	subs, err := s.Subscriptions(e.Auth.Id)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, subs)
}

type subscribeBody struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Label string `json:"label"`
}

func (s *Service) subscribe(e *core.RequestEvent) error {
	if _, err := member(e); err != nil {
		return err
	}
	var b subscribeBody
	if err := e.BindBody(&b); err != nil {
		return router.NewBadRequestError("The subscription must be JSON.", nil)
	}
	if err := s.checkEndpoint(e.Request.Context(), b.Endpoint); err != nil {
		return router.NewBadRequestError(err.Error(), map[string]any{"endpoint": err.Error()})
	}
	// Keys must be usable: a trial encryption proves they are a P-256 point and 16 auth bytes.
	if _, err := webpush.Encrypt(webpush.Subscription{Endpoint: b.Endpoint, P256dh: b.Keys.P256dh, Auth: b.Keys.Auth}, []byte("x"), 0); err != nil {
		return router.NewBadRequestError("The subscription keys are not valid.", map[string]any{"keys": err.Error()})
	}
	label := strings.TrimSpace(b.Label)
	if len(label) > 200 {
		label = label[:200]
	}
	now := s.opts.Now().UTC().Format("2006-01-02 15:04:05.000Z")
	var id, owner string
	err := s.app.DB().NewQuery("SELECT id, `user` FROM push_subscriptions WHERE endpoint = {:e}").Bind(dbx.Params{"e": b.Endpoint}).Row(&id, &owner)
	if err == nil { // the same endpoint replaces its row, whoever had it
		_, err = s.app.DB().NewQuery("UPDATE push_subscriptions SET `user` = {:u}, p256dh = {:p}, auth = {:a}, label = {:l}, failures = 0, updated = {:now} WHERE id = {:id}").
			Bind(dbx.Params{"u": e.Auth.Id, "p": b.Keys.P256dh, "a": b.Keys.Auth, "l": label, "now": now, "id": id}).Execute()
		if err == nil && owner != e.Auth.Id { // a device that changes hands starts from the defaults
			_, err = s.app.DB().NewQuery("UPDATE push_subscriptions SET kinds = '[\"care\"]', mailAccounts = '[]', preview = TRUE WHERE id = {:id}").Bind(dbx.Params{"id": id}).Execute()
		}
	} else {
		id = core.GenerateDefaultRandomId()
		_, err = s.app.DB().NewQuery("INSERT INTO push_subscriptions (id, `user`, endpoint, p256dh, auth, label, failures, kinds, mailAccounts, preview, created, updated) VALUES ({:id}, {:u}, {:e}, {:p}, {:a}, {:l}, 0, '[\"care\"]', '[]', TRUE, {:now}, {:now})").
			Bind(dbx.Params{"id": id, "u": e.Auth.Id, "e": b.Endpoint, "p": b.Keys.P256dh, "a": b.Keys.Auth, "l": label, "now": now}).Execute()
	}
	if err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, map[string]string{"id": id})
}

func (s *Service) unsubscribe(e *core.RequestEvent) error {
	if _, err := member(e); err != nil {
		return err
	}
	sub, err := s.subscriptionByID(e.Request.PathValue("id"))
	if err != nil || sub.User != e.Auth.Id {
		return router.NewNotFoundError("That subscription does not exist.", nil)
	}
	if _, err := s.app.DB().NewQuery("DELETE FROM push_subscriptions WHERE id = {:id}").Bind(dbx.Params{"id": sub.ID}).Execute(); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// checkEndpoint accepts an https URL whose host resolves to public addresses only. Hosts in Options.AllowHosts (the
// fake push service) skip the address check.
func (s *Service) checkEndpoint(ctx context.Context, endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || len(endpoint) > 2000 {
		return errString("The endpoint must be a URL.")
	}
	if u.Scheme != "https" {
		return errString("The endpoint must be https.")
	}
	host := u.Hostname()
	for _, h := range s.opts.AllowHosts {
		if strings.EqualFold(h, host) {
			return nil
		}
	}
	var addrs []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		addrs = append(addrs, ip)
	} else {
		ips, err := (&net.Resolver{}).LookupNetIP(ctx, "ip", host)
		if err != nil || len(ips) == 0 {
			return errString("The endpoint's host cannot be found.")
		}
		addrs = ips
	}
	for _, a := range addrs {
		if netguard.Blocked(a.Unmap()) {
			return errString("The endpoint must be a public address.")
		}
	}
	return nil
}

type errString string

func (e errString) Error() string { return string(e) }

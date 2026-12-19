// @file flow.go
// @description The Microsoft sign-in: POST /api/connect/microsoft starts a device code flow (connect_flows, 15 minutes, the device code sealed), a server job polls the token endpoint at the interval Microsoft gives (slower after slow_down), and a finished sign-in sets up the connector, its mail account and the contacts move in one go.
// Used by: internal/server (RegisterRoutes, RegisterJobs).
//
// The browser never polls Microsoft and never sees the device code: it follows the flow (GET /api/connect/flows/{id} or the
// `connect/<id>` realtime topic) until it is done, expired, denied or failed. A page that closes mid-sign-in still ends with
// the connector set up, because the job finishes it. Signing in again to the same account is Reconnect (connectors.Create).
package msgraph

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/connectors"
	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/realtime"
	"harbour/internal/secrets"
)

// JobPoll is the job type that polls one pending sign-in.
const JobPoll = "connect-microsoft-poll"

// flowLife is how long a device code works (Microsoft's own limit is 15 minutes).
const flowLife = 15 * time.Minute

// Purpose is the body of POST /api/connect/microsoft.
type Purpose struct {
	Calendar bool   `json:"calendar"`
	Contacts string `json:"contacts"` // keep, move or none
	Mail     bool   `json:"mail"`
	ReturnTo string `json:"returnTo"`
}

// RegisterRoutes binds POST /api/connect/microsoft.
func RegisterRoutes(r *router.Router[*core.RequestEvent], p *Provider) {
	r.POST("/api/connect/microsoft", p.start)
}

// RegisterJobs registers the polling job.
func RegisterJobs(m *jobs.Manager, p *Provider) {
	m.Register(JobPoll, p.runPoll, jobs.Options{Concurrency: 4, MaxAttempts: 1, Timeout: time.Minute})
	jobs.Every(p.app, "connect-flows-prune", "23 3 * * *", p.prune)
}

func flowContext(id string) string { return "flows/" + id }

func (p *Provider) start(e *core.RequestEvent) error {
	me, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	var in Purpose
	if err := e.BindBody(&in); err != nil {
		return router.NewBadRequestError("Send {calendar, contacts, mail, returnTo}.", nil)
	}
	switch in.Contacts {
	case "", "none":
		in.Contacts = "none"
	case "keep", "move":
	default:
		return router.NewBadRequestError("Some fields are wrong.", map[string]any{"fields": map[string]string{"contacts": "keep, move or none"}})
	}
	if !in.Calendar && !in.Mail && in.Contacts == "none" {
		return router.NewBadRequestError("Choose what to connect.", map[string]any{"fields": map[string]string{"calendar": "choose calendar, contacts or mail"}})
	}
	if in.ReturnTo != "" && !connectors.LocalPath(in.ReturnTo) {
		return router.NewBadRequestError("Some fields are wrong.", map[string]any{"fields": map[string]string{"returnTo": "a path on this server"}})
	}
	clientID := p.reg.ClientID("microsoft")
	if clientID == "" {
		return router.NewApiError(http.StatusConflict, "Ask your admin to add Microsoft under Connectors.", nil)
	}
	ans, err := postForm(e.Request.Context(), p.reg.HTTPClient(), loginBase+"/devicecode",
		url.Values{"client_id": {clientID}, "scope": {scopesFor(in.Calendar, in.Contacts != "none", in.Mail)}})
	switch {
	case errors.Is(err, connectors.ErrUnreachable):
		return router.NewApiError(http.StatusServiceUnavailable, "Microsoft did not answer. Try again in a moment.", nil)
	case err != nil:
		return e.InternalServerError("", err)
	case ans.DeviceCode == "" || ans.UserCode == "":
		return router.NewApiError(http.StatusUnprocessableEntity, "Microsoft did not accept this app. Ask your admin to check the client ID under Connectors.", nil)
	}
	col, err := p.app.FindCollectionByNameOrId("connect_flows")
	if err != nil {
		return e.InternalServerError("", err)
	}
	rec := core.NewRecord(col)
	rec.Id = core.GenerateDefaultRandomId()
	box, err := secrets.ForApp(p.app)
	if err != nil {
		return e.InternalServerError("", err)
	}
	sealed, err := box.Seal([]byte(ans.DeviceCode), flowContext(rec.Id))
	if err != nil {
		return e.InternalServerError("", err)
	}
	now := p.now()
	life := flowLife
	if d := time.Duration(ans.ExpiresIn) * time.Second; d > 0 && d < life {
		life = d
	}
	interval := max(ans.Interval, 1)
	for k, v := range map[string]any{"user": me.ID, "provider": "microsoft", "state": "pending", "secret": base64.StdEncoding.EncodeToString(sealed),
		"purpose": in, "returnTo": in.ReturnTo, "userCode": ans.UserCode, "verificationUri": ans.VerifyURI, "interval": interval,
		"expiresAt": now.Add(life).UTC().Format("2006-01-02 15:04:05.000Z")} {
		rec.Set(k, v)
	}
	if err := p.app.Save(rec); err != nil {
		return e.InternalServerError("", err)
	}
	p.schedule(rec.Id, p.wait(interval))
	return e.JSON(http.StatusCreated, flowView(rec))
}

func (p *Provider) now() time.Time {
	if m := jobs.Get(p.app); m != nil {
		return m.Now()
	}
	return time.Now()
}

func (p *Provider) wait(seconds int) time.Duration {
	if p.opts.PollEvery != nil {
		return p.opts.PollEvery(seconds)
	}
	return time.Duration(max(seconds, 1)) * time.Second
}

// schedule queues the next poll of a flow.
func (p *Provider) schedule(flowID string, after time.Duration) {
	m := jobs.Get(p.app)
	if m == nil {
		return
	}
	_, _ = m.EnqueueSpec(context.Background(), jobs.Spec{Type: JobPoll, Target: flowID, RunAfter: p.now().Add(after)})
}

// flowView is the flow as GET /api/connect/flows/{id} shows it.
func flowView(rec *core.Record) map[string]any {
	var connector any
	if c := rec.GetString("connector"); c != "" {
		connector = c
	}
	return map[string]any{"id": rec.Id, "provider": rec.GetString("provider"), "state": rec.GetString("state"), "userCode": rec.GetString("userCode"),
		"verificationUri": rec.GetString("verificationUri"), "expiresAt": rec.GetDateTime("expiresAt").Time().UTC().Format(time.RFC3339),
		"connector": connector, "error": rec.GetString("error")}
}

// publish tells the person who started the flow where it stands.
func (p *Provider) publish(rec *core.Record) {
	owner := rec.GetString("user")
	view := flowView(rec)
	realtime.Publish(p.app, "connect/"+rec.Id, func(viewer *core.Record) (any, bool) { return view, viewer.Id == owner })
}

// end closes a flow with a state and a short error code.
func (p *Provider) end(rec *core.Record, state, code string) {
	rec.Set("state", state)
	rec.Set("error", code)
	rec.Set("secret", "") // the device code is of no use any more
	if err := p.app.Save(rec); err != nil {
		return
	}
	p.publish(rec)
}

// runPoll is one poll of one pending sign-in.
func (p *Provider) runPoll(ctx context.Context, job jobs.Job) error {
	rec, err := p.app.FindRecordById("connect_flows", job.Target)
	if err != nil || rec.GetString("state") != "pending" {
		return nil
	}
	if !p.now().Before(rec.GetDateTime("expiresAt").Time()) {
		p.end(rec, "expired", "")
		return nil
	}
	interval := max(rec.GetInt("interval"), 1)
	code, err := p.deviceCode(rec)
	if err != nil {
		p.end(rec, "failed", "unreadable")
		return nil
	}
	ans, err := postForm(ctx, p.reg.HTTPClient(), loginBase+"/token", url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
		"client_id": {p.reg.ClientID("microsoft")}, "device_code": {code}})
	var rl *connectors.RateLimitedError
	switch {
	case errors.Is(err, connectors.ErrUnreachable) || errors.As(err, &rl):
		p.schedule(rec.Id, p.wait(interval)) // Microsoft is slow right now: ask again
		return nil
	case err != nil:
		p.end(rec, "failed", "error")
		return nil
	}
	switch ans.Error {
	case "":
		return p.finish(ctx, rec, ans)
	case "authorization_pending":
	case "slow_down":
		interval += 5
		rec.Set("interval", interval)
		_ = p.app.Save(rec)
	case "authorization_declined", "access_denied":
		p.end(rec, "denied", "")
		return nil
	case "expired_token", "code_expired":
		p.end(rec, "expired", "")
		return nil
	default:
		p.end(rec, "failed", "refused")
		return nil
	}
	p.schedule(rec.Id, p.wait(interval))
	return nil
}

func (p *Provider) deviceCode(rec *core.Record) (string, error) {
	box, err := secrets.ForApp(p.app)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(rec.GetString("secret"))
	if err != nil {
		return "", err
	}
	plain, err := box.Open(raw, flowContext(rec.Id))
	return string(plain), err
}

func purposeOf(rec *core.Record) Purpose {
	var pu Purpose
	_ = json.Unmarshal([]byte(rec.GetString("purpose")), &pu)
	return pu
}

// prune deletes sign-in flows a day after they ended or expired, whatever their provider.
func (p *Provider) prune() error {
	_, err := p.app.DB().NewQuery("DELETE FROM connect_flows WHERE expiresAt < {:t}").
		Bind(map[string]any{"t": p.now().Add(-24 * time.Hour).UTC().Format("2006-01-02 15:04:05.000Z")}).Execute()
	if err != nil {
		return fmt.Errorf("prune sign-in flows: %w", err)
	}
	return nil
}

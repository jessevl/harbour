// @file transport.go
// @description The fakes' network: a RoundTripper that answers for the providers' real host names inside the process and refuses every other host, and the Set that owns the fakes. With HARBOUR_FAKE=1 and in tests the connectors use it instead of netguard.
// Used by: internal/server (fake mode), internal/seed, the connectors tests.
//
// Nothing leaves the machine: a host that no fake serves is an error, so a bug that calls a real provider fails loudly
// instead of reaching the internet. netguard keeps its rules for every other host in real mode.
package fakes

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

// Set owns the fakes of one process: the ICS server, and the handlers other packages add for their providers.
type Set struct {
	ICS       *ICS
	Microsoft *Microsoft
	ICloud    *DAV // iCloud's CalDAV and CardDAV hosts
	CalDAV    *DAV // any other server: dav.fake.harbour.test
	Google    *Google

	mu    sync.RWMutex
	hosts map[string]http.Handler
	ctrl  map[string]Controller
}

// Controller handles a test control (`approve`, `revoke`, `down`, ...) of one provider.
type Controller func(action string) error

// New returns a set with the ICS fake on its hosts.
func New() *Set {
	s := &Set{ICS: NewICS(), hosts: map[string]http.Handler{}, ctrl: map[string]Controller{}}
	s.Microsoft = NewMicrosoft()
	for _, h := range []string{"login.microsoftonline.com", "graph.microsoft.com"} {
		s.hosts[h] = s.Microsoft
	}
	s.ctrl["microsoft"] = s.Microsoft.Control
	s.ICloud, s.CalDAV = NewDAV(true), NewDAV(false)
	for _, h := range []string{"caldav.icloud.com", "contacts.icloud.com", "p42-caldav.icloud.com", "p42-contacts.icloud.com"} {
		s.hosts[h] = s.ICloud
	}
	s.hosts["dav.fake.harbour.test"] = s.CalDAV
	s.Google = NewGoogle()
	for _, h := range []string{"accounts.google.com", "oauth2.googleapis.com", "www.googleapis.com", "people.googleapis.com"} {
		s.hosts[h] = s.Google
	}
	s.ctrl["google"] = s.Google.Control
	s.ctrl["icloud"], s.ctrl["caldav"] = s.ICloud.Control, s.CalDAV.Control
	for _, h := range []string{"outlook.office365.com", "calendar.google.com"} {
		s.hosts[h] = s.ICS
	}
	s.ctrl["ics"] = func(action string) error {
		switch action {
		case "down":
			s.ICS.Down(true)
		case "up":
			s.ICS.Down(false)
		default:
			return fmt.Errorf("the ics fake knows down and up")
		}
		return nil
	}
	return s
}

var (
	defaultOnce sync.Once
	defaultSet  *Set
)

// Default is the set of the process in fake mode: the seed and the server share it.
func Default() *Set {
	defaultOnce.Do(func() { defaultSet = New() })
	return defaultSet
}

// Handle makes h answer for a host (used by the provider fakes).
func (s *Set) Handle(host string, h http.Handler) {
	s.mu.Lock()
	s.hosts[strings.ToLower(host)] = h
	s.mu.Unlock()
}

// Control registers the test controls of a provider.
func (s *Set) Control(provider string, c Controller) {
	s.mu.Lock()
	s.ctrl[provider] = c
	s.mu.Unlock()
}

func (s *Set) lookup(host string) http.Handler {
	host = strings.ToLower(host)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if h, ok := s.hosts[host]; ok {
		return h
	}
	if strings.HasSuffix(host, ".fake.harbour.test") {
		return s.ICS
	}
	return nil
}

// Transport returns the RoundTripper that serves the fakes.
func (s *Set) Transport() http.RoundTripper { return transport{s} }

type transport struct{ s *Set }

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	h := t.s.lookup(req.URL.Hostname())
	if h == nil {
		return nil, fmt.Errorf("fakes: %s is not a host any fake answers for", req.URL.Hostname())
	}
	if u, ok := h.(interface{ Unavailable() bool }); ok && u.Unavailable() {
		return nil, fmt.Errorf("dial tcp %s: connect: connection refused", req.URL.Host)
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	rec := httptest.NewRecorder()
	r := req.Clone(req.Context())
	r.Host = req.URL.Host
	h.ServeHTTP(rec, r)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// RegisterRoutes binds POST /api/fake/connectors/{provider}/{action}. Call it only with HARBOUR_FAKE=1: the e2e suite
// and a person trying the buoy by hand use it to approve, decline, revoke or take a provider down.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Set) {
	r.POST("/api/fake/connectors/{provider}/{action}", func(e *core.RequestEvent) error {
		if _, err := household.Require(e); err != nil {
			return err
		}
		s.mu.RLock()
		c := s.ctrl[e.Request.PathValue("provider")]
		s.mu.RUnlock()
		if c == nil {
			return router.NewNotFoundError("No such fake.", nil)
		}
		if err := c(e.Request.PathValue("action")); err != nil {
			return router.NewBadRequestError(err.Error(), nil)
		}
		return e.NoContent(http.StatusNoContent)
	})
}

// RegisterAuthorize binds GET /api/fake/google/authorize, the stand-in for Google's consent page with HARBOUR_FAKE=1: it
// answers at once with the redirect back to Harbour that carries a code (or error=access_denied after the `decline` control).
// The browser cannot reach accounts.google.com there, so the Google provider sends it here (google.Options.AuthorizeURL).
func RegisterAuthorize(r *router.Router[*core.RequestEvent], s *Set) {
	r.GET("/api/fake/google/authorize", func(e *core.RequestEvent) error {
		back, err := s.Google.Authorize("https://accounts.google.com/o/oauth2/v2/auth?" + e.Request.URL.RawQuery)
		if err != nil {
			return router.NewBadRequestError(err.Error(), nil)
		}
		return e.Redirect(http.StatusSeeOther, back)
	})
}

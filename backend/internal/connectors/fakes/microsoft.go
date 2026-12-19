// @file microsoft.go
// @description The fake Microsoft: login.microsoftonline.com (device code flow, refresh tokens per resource) and graph.microsoft.com (calendars, events and contacts) in one handler, with the controls the tests and HARBOUR_FAKE=1 use (approve, decline, revoke, down, throttle, expire the delta tokens, change something at Outlook) and a log of every write.
// Used by: transport.go (the two hosts), the msgraph, connectors and server tests, HARBOUR_FAKE=1.
//
// Behaves as the Microsoft Learn pages say, so a reviewer can compare: "Microsoft identity platform and the OAuth 2.0 device
// authorization grant flow" (devicecode and token, errors authorization_pending, slow_down, authorization_declined,
// expired_token; the refresh token is redeemed per resource with a ".default" scope and may rotate), "event: delta" and
// "calendarView: delta" (pages with @odata.nextLink, then an @odata.deltaLink; @removed tombstones; 410 syncStateNotFound
// for an expired token), "contact: delta", "Update event" (PATCH with If-Match answers 412), "event: instances" and "Use
// OAuth to authenticate IMAP and SMTP connections" (the Outlook token that mail uses for XOAUTH2, see ValidOutlookToken).
// Where it differs: a changed series appears in a delta as ONE occurrence (real Graph lists every occurrence in the
// window), and every id is a short readable string.
package fakes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// MSAddress is the account the fake signs in (Mila's Outlook.com).
const MSAddress = "mila@outlook.com"

// MSWrite is one write the fake Graph received.
type MSWrite struct {
	Method, Path, IfMatch string
	Body                  map[string]any
}

type msFlow struct {
	userCode          string
	polls             int
	approved, decline bool
	expired, slow     bool
	created           time.Time
}

type msToken struct {
	resource string
	expires  time.Time
}

// Microsoft is the fake. It is safe for concurrent use.
type Microsoft struct {
	// PendingPolls is how many polls answer authorization_pending before the sign-in is approved; -1 waits for Approve.
	PendingPolls int
	// Interval is the polling interval (seconds) the device code answer gives.
	Interval int
	// Now is the clock (a test clock or time.Now).
	Now func() time.Time
	// CalendarPage, when above zero, is how many calendars one page of /me/calendars holds (the rest follow @odata.nextLink).
	CalendarPage int

	mu       sync.Mutex
	seq      int
	flows    map[string]*msFlow // by device code
	refresh  map[string]bool    // refresh token -> valid
	access   map[string]msToken
	down     bool
	throttle int
	writes   []MSWrite
	devPolls int
	reqs     []string
	data     *msData
	mux      *http.ServeMux
}

// NewMicrosoft returns the fake with Mila's account: 412 events and 312 contacts.
func NewMicrosoft() *Microsoft {
	m := &Microsoft{PendingPolls: 2, Interval: 1, Now: time.Now, flows: map[string]*msFlow{}, refresh: map[string]bool{}, access: map[string]msToken{}}
	m.data = newMSData()
	m.routes()
	return m
}

func (m *Microsoft) next(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%d", prefix, m.seq)
}

// Unavailable makes the transport refuse connections (Down).
func (m *Microsoft) Unavailable() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.down
}

// Down turns connection refusals on or off.
func (m *Microsoft) Down(on bool) { m.mu.Lock(); m.down = on; m.mu.Unlock() }

// Throttle makes the next n Graph requests answer 429 with Retry-After: 2.
func (m *Microsoft) Throttle(n int) { m.mu.Lock(); m.throttle = n; m.mu.Unlock() }

// Writes returns every write (POST, PATCH, DELETE) Graph received, in order.
func (m *Microsoft) Writes() []MSWrite {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]MSWrite(nil), m.writes...)
}

// Requests returns "METHOD path" of every Graph request.
func (m *Microsoft) Requests() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.reqs...)
}

// Approve approves every pending device sign-in at its next poll.
func (m *Microsoft) Approve() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, f := range m.flows {
		f.approved = true
	}
	m.PendingPolls = 0
}

// Decline makes the next poll of every pending sign-in answer authorization_declined.
func (m *Microsoft) Decline() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, f := range m.flows {
		f.decline = true
	}
}

// Expire makes every pending device code expire.
func (m *Microsoft) Expire() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, f := range m.flows {
		f.expired = true
	}
}

// SlowDown makes the next poll of every pending sign-in answer slow_down once.
func (m *Microsoft) SlowDown() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, f := range m.flows {
		f.slow = true
	}
}

// Revoke ends the grant: every refresh token gives invalid_grant and every access token is refused.
func (m *Microsoft) Revoke() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.refresh {
		m.refresh[k] = false
	}
	m.access = map[string]msToken{}
}

// ValidOutlookToken says whether token is a live Outlook access token for the account: the IMAP and SMTP fakes use it
// to accept XOAUTH2, so a token the fake issued is the only one that signs in.
func (m *Microsoft) ValidOutlookToken(user, token string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.access[token]
	return ok && t.resource == "outlook" && strings.EqualFold(user, MSAddress) && m.Now().Before(t.expires)
}

// Control handles POST /api/fake/connectors/microsoft/{action}.
func (m *Microsoft) Control(action string) error {
	switch action {
	case "approve":
		m.Approve()
	case "hold":
		m.mu.Lock()
		m.PendingPolls = -1
		m.mu.Unlock()
	case "decline":
		m.Decline()
	case "expire":
		m.Expire()
	case "slow-down":
		m.SlowDown()
	case "revoke":
		m.Revoke()
	case "down":
		m.Down(true)
	case "up":
		m.Down(false)
	case "throttle":
		m.Throttle(1)
	case "expire-delta":
		m.ExpireDeltas()
	case "change":
		m.ChangeSomething()
	default:
		return fmt.Errorf("the microsoft fake knows approve, hold, decline, expire, slow-down, revoke, down, up, throttle, expire-delta and change")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func graphError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": msg}})
}

// ServeHTTP routes by host: the login host serves the OAuth endpoints, the Graph host the API.
func (m *Microsoft) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mux.ServeHTTP(w, r)
}

func (m *Microsoft) routes() {
	m.mux = http.NewServeMux()
	m.mux.HandleFunc("POST /common/oauth2/v2.0/devicecode", m.deviceCode)
	m.mux.HandleFunc("POST /common/oauth2/v2.0/token", m.token)
	g := func(h http.HandlerFunc) http.HandlerFunc { return m.graph(h) }
	m.mux.HandleFunc("GET /v1.0/me", g(m.me))
	m.mux.HandleFunc("GET /v1.0/me/calendars", g(m.calendars))
	m.mux.HandleFunc("GET /v1.0/me/calendars/{id}/calendarView/delta", g(m.calendarDelta))
	m.mux.HandleFunc("GET /v1.0/me/events/{id}", g(m.getEvent))
	m.mux.HandleFunc("GET /v1.0/me/events/{id}/instances", g(m.instances))
	m.mux.HandleFunc("POST /v1.0/me/calendars/{id}/events", g(m.createEvent))
	m.mux.HandleFunc("PATCH /v1.0/me/events/{id}", g(m.patchEvent))
	m.mux.HandleFunc("DELETE /v1.0/me/events/{id}", g(m.deleteEvent))
	m.mux.HandleFunc("GET /v1.0/me/contacts/delta", g(m.contactDelta))
	m.mux.HandleFunc("POST /v1.0/me/contacts", g(m.createContact))
	m.mux.HandleFunc("PATCH /v1.0/me/contacts/{id}", g(m.patchContact))
	m.mux.HandleFunc("DELETE /v1.0/me/contacts/{id}", g(m.deleteContact))
}

// graph wraps a Graph handler: bearer token check, throttling, request and write logs, and the lock.
func (m *Microsoft) graph(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.reqs = append(m.reqs, r.Method+" "+r.URL.Path)
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		t, ok := m.access[tok]
		if !ok || t.resource != "graph" || !m.Now().Before(t.expires) {
			graphError(w, http.StatusUnauthorized, "InvalidAuthenticationToken", "Access token is empty, expired or invalid.")
			return
		}
		if m.throttle > 0 {
			m.throttle--
			w.Header().Set("Retry-After", "2")
			graphError(w, http.StatusTooManyRequests, "TooManyRequests", "Too many requests.")
			return
		}
		h(w, r)
	}
}

// logWrite records a write; the caller holds the lock.
func (m *Microsoft) logWrite(r *http.Request, body map[string]any) {
	m.writes = append(m.writes, MSWrite{Method: r.Method, Path: r.URL.Path, IfMatch: r.Header.Get("If-Match"), Body: body})
}

func readBody(r *http.Request) (map[string]any, bool) {
	var b map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20)).Decode(&b); err != nil {
		return nil, false
	}
	return b, true
}

// deviceCode answers POST devicecode.
func (m *Microsoft) deviceCode(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if r.Form.Get("client_id") == "" || r.Form.Get("scope") == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "error_description": "client_id and scope are required"})
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	code := m.next("fakems-device")
	f := &msFlow{userCode: fmt.Sprintf("HK4P-%04d", m.seq), created: m.Now()}
	m.flows[code] = f
	writeJSON(w, http.StatusOK, map[string]any{"device_code": code, "user_code": f.userCode, "verification_uri": "https://microsoft.com/devicelogin",
		"expires_in": 900, "interval": m.Interval, "message": "To sign in, use a web browser to open https://microsoft.com/devicelogin and enter the code " + f.userCode})
}

func oauthError(w http.ResponseWriter, code string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": code, "error_description": code})
}

// token answers POST token for the device code grant and the refresh token grant.
func (m *Microsoft) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	m.mu.Lock()
	defer m.mu.Unlock()
	switch r.Form.Get("grant_type") {
	case "urn:ietf:params:oauth:grant-type:device_code":
		m.devPolls++
		f := m.flows[r.Form.Get("device_code")]
		switch {
		case f == nil:
			oauthError(w, "bad_verification_code")
		case f.expired || m.Now().Sub(f.created) > 15*time.Minute:
			oauthError(w, "expired_token")
		case f.decline:
			oauthError(w, "authorization_declined")
		case f.slow:
			f.slow = false
			oauthError(w, "slow_down")
		default:
			f.polls++
			if !f.approved && (m.PendingPolls < 0 || f.polls <= m.PendingPolls) {
				oauthError(w, "authorization_pending")
				return
			}
			f.approved = true
			m.issue(w, "graph")
		}
	case "refresh_token":
		if !m.refresh[r.Form.Get("refresh_token")] {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": "AADSTS70008: The refresh token has expired or is invalid."})
			return
		}
		resource := "graph"
		if strings.Contains(r.Form.Get("scope"), "outlook.office.com") {
			resource = "outlook"
		}
		m.issue(w, resource)
	default:
		oauthError(w, "unsupported_grant_type")
	}
}

// issue answers with a new access token for the resource and a new refresh token (the old one stays valid, as for a
// real tenant's rotation grace period).
func (m *Microsoft) issue(w http.ResponseWriter, resource string) {
	at := m.next("fakems-" + resource)
	rt := m.next("fakems-refresh")
	m.access[at] = msToken{resource: resource, expires: m.Now().Add(time.Hour)}
	m.refresh[rt] = true
	writeJSON(w, http.StatusOK, map[string]any{"token_type": "Bearer", "expires_in": 3600, "access_token": at, "refresh_token": rt, "scope": resource})
}

func (m *Microsoft) me(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"id": "a1b2c3d4e5f60718", "displayName": "Mila", "mail": MSAddress, "userPrincipalName": MSAddress})
}

// DevicePolls is how many times the token endpoint was asked about a device code.
func (m *Microsoft) DevicePolls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.devPolls
}

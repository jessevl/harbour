// @file google.go
// @description The fake Google: accounts.google.com and oauth2.googleapis.com (authorization code with PKCE S256, refresh tokens, revoke), www.googleapis.com (Calendar API v3) and people.googleapis.com (People API v1) in one handler, with the controls the tests and HARBOUR_FAKE=1 use and a log of every write.
// Used by: transport.go (the four hosts and the authorize route), the google, connectors and server tests, HARBOUR_FAKE=1.
//
// Behaves as Google's pages say: "Using OAuth 2.0 for Web Server Applications" (access_type=offline and prompt=consent give a
// refresh token; invalid_grant for a wrong code_verifier, a used code or a revoked refresh token), "Revoke token", "Synchronize
// resources efficiently" (events.list with syncToken: pages with nextPageToken, then nextSyncToken; 410 for a sync token that is
// not valid any more), "Perform a sync with the People API" (requestSyncToken, 400 EXPIRED_SYNC_TOKEN) and "Events: update"
// (If-Match answers 412). Where it differs: ids are short readable strings, and the access token is valid for an hour of the fake's clock.
package fakes

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// GoogleAddress is the account the fake signs in (Mila's Google account); it is the id of her primary calendar.
const GoogleAddress = "mila.fake@gmail.com"

// GoogleWrite is one write the fake received.
type GoogleWrite struct {
	Method, Path, IfMatch string
	Body                  map[string]any
}

type googleCode struct {
	challenge, redirect, clientID string
	used                          bool
}

// Google is the fake. It is safe for concurrent use.
type Google struct {
	// Now is the clock for token expiry (a test clock or time.Now).
	Now func() time.Time
	// PageSize is how many items one list page holds.
	PageSize int
	// ClientID and ClientSecret are what the fake expects at the token endpoint ("" accepts any).
	ClientID, ClientSecret string

	mu      sync.Mutex
	seq     int
	codes   map[string]*googleCode
	refresh map[string]bool // refresh token -> valid
	access  map[string]time.Time
	deny    bool
	down    bool
	revoked int
	writes  []GoogleWrite
	reqs    []string
	cal     *gCalendars
	people  *gPeople
}

// NewGoogle returns the fake with Mila's calendars and contacts.
func NewGoogle() *Google {
	g := &Google{Now: time.Now, PageSize: 3, codes: map[string]*googleCode{}, refresh: map[string]bool{}, access: map[string]time.Time{}}
	g.cal, g.people = newGCalendars(), newGPeople()
	return g
}

func (g *Google) next(prefix string) string {
	g.seq++
	return fmt.Sprintf("%s-%d", prefix, g.seq)
}

// Unavailable makes the transport refuse connections (Down).
func (g *Google) Unavailable() bool { g.mu.Lock(); defer g.mu.Unlock(); return g.down }

// Down turns connection refusals on or off.
func (g *Google) Down(on bool) { g.mu.Lock(); g.down = on; g.mu.Unlock() }

// Deny makes the authorization answer access_denied, as when the person presses Cancel.
func (g *Google) Deny(on bool) { g.mu.Lock(); g.deny = on; g.mu.Unlock() }

// RevokeAll makes every refresh token fail with invalid_grant and every access token with 401 (the person removed the grant).
func (g *Google) RevokeAll() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refresh, g.access = map[string]bool{}, map[string]time.Time{}
}

// RevokeCalls is how many times the revoke endpoint was called.
func (g *Google) RevokeCalls() int { g.mu.Lock(); defer g.mu.Unlock(); return g.revoked }

// ExpireAccessTokens makes every issued access token invalid (401), so a client must refresh.
func (g *Google) ExpireAccessTokens() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.access = map[string]time.Time{}
}

// Writes returns every write (POST, PATCH, PUT, DELETE) the APIs received, in order.
func (g *Google) Writes() []GoogleWrite {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]GoogleWrite(nil), g.writes...)
}

// Requests returns "METHOD path" of every API request.
func (g *Google) Requests() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.reqs...)
}

// Control handles POST /api/fake/connectors/google/{action}.
func (g *Google) Control(action string) error {
	switch action {
	case "approve", "up":
		g.Down(false)
		g.Deny(false)
	case "decline":
		g.Deny(true)
	case "revoke":
		g.RevokeAll()
	case "down":
		g.Down(true)
	case "change":
		g.ChangeEvent("pottery", map[string]any{"summary": "Pottery (moved)"})
	default:
		return fmt.Errorf("the google fake knows approve, decline, revoke, down, up and change")
	}
	return nil
}

// Authorize is the consent page: it checks the request as Google does and returns the address the browser is sent back to,
// with a code (or error=access_denied when Deny is on).
func (g *Google) Authorize(authURL string) (string, error) {
	u, err := url.Parse(authURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	g.mu.Lock()
	defer g.mu.Unlock()
	redirect := q.Get("redirect_uri")
	switch {
	case q.Get("response_type") != "code" || redirect == "":
		return "", fmt.Errorf("invalid_request")
	case g.ClientID != "" && q.Get("client_id") != g.ClientID:
		return "", fmt.Errorf("invalid_client")
	case q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "":
		return "", fmt.Errorf("pkce is required")
	}
	back, err := url.Parse(redirect)
	if err != nil {
		return "", err
	}
	bq := back.Query()
	bq.Set("state", q.Get("state"))
	if g.deny {
		bq.Set("error", "access_denied")
	} else {
		code := g.next("code")
		g.codes[code] = &googleCode{challenge: q.Get("code_challenge"), redirect: redirect, clientID: q.Get("client_id")}
		bq.Set("code", code)
	}
	back.RawQuery = bq.Encode()
	return back.String(), nil
}

// ServeHTTP answers for the four hosts.
func (g *Google) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch r.Host {
	case "oauth2.googleapis.com":
		g.oauth(w, r)
	case "people.googleapis.com":
		g.logReq(r)
		if g.authorised(w, r) {
			g.servePeople(w, r)
		}
	case "www.googleapis.com":
		g.logReq(r)
		if g.authorised(w, r) {
			g.serveCalendar(w, r)
		}
	default:
		http.NotFound(w, r)
	}
}

func (g *Google) logReq(r *http.Request) { g.reqs = append(g.reqs, r.Method+" "+r.URL.Path) }

func (g *Google) authorised(w http.ResponseWriter, r *http.Request) bool {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if exp, ok := g.access[tok]; ok && g.Now().Before(exp) {
		return true
	}
	gError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Invalid Credentials", "")
	return false
}

func (g *Google) oauth(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	switch r.URL.Path {
	case "/token":
		g.token(w, r)
	case "/revoke":
		g.revoked++
		t := r.PostForm.Get("token")
		delete(g.refresh, t)
		delete(g.access, t)
		writeJSON(w, http.StatusOK, map[string]any{})
	default:
		http.NotFound(w, r)
	}
}

func (g *Google) token(w http.ResponseWriter, r *http.Request) {
	f := r.PostForm
	if g.ClientSecret != "" && f.Get("client_secret") != g.ClientSecret {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_client"})
		return
	}
	answer := map[string]any{"token_type": "Bearer", "expires_in": 3600}
	switch f.Get("grant_type") {
	case "authorization_code":
		c := g.codes[f.Get("code")]
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		switch {
		case c == nil || c.used || f.Get("redirect_uri") != c.redirect:
			oauthError(w, "invalid_grant")
			return
		case base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge:
			c.used = true
			oauthError(w, "invalid_grant")
			return
		}
		c.used = true
		rt := g.next("refresh")
		g.refresh[rt] = true
		answer["refresh_token"] = rt
	case "refresh_token":
		if !g.refresh[f.Get("refresh_token")] {
			oauthError(w, "invalid_grant")
			return
		}
	default:
		oauthError(w, "unsupported_grant_type")
		return
	}
	at := g.next("access")
	g.access[at] = g.Now().Add(time.Hour)
	answer["access_token"] = at
	writeJSON(w, http.StatusOK, answer)
}

// gError writes Google's error shape. reason goes into error.errors[0].reason and, for the People API, details[0].reason.
func gError(w http.ResponseWriter, status int, statusText, message, reason string) {
	e := map[string]any{"code": status, "message": message, "status": statusText}
	if reason != "" {
		e["errors"] = []any{map[string]any{"reason": reason, "message": message}}
		e["details"] = []any{map[string]any{"@type": "type.googleapis.com/google.rpc.ErrorInfo", "reason": reason}}
	}
	writeJSON(w, status, map[string]any{"error": e})
}

func (g *Google) logWrite(r *http.Request, body map[string]any) {
	g.writes = append(g.writes, GoogleWrite{Method: r.Method, Path: r.URL.Path, IfMatch: r.Header.Get("If-Match"), Body: body})
}

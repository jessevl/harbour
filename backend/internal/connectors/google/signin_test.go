// @file signin_test.go
// @description Tests the Google sign-in against the fake: PKCE (a wrong verifier fails), the return redirect for done, denied and expired, a state used once, the checks before a consent starts (client ID, public address, no mail), signing in again as Reconnect, the refresh of an expired access token, a revoked grant and the revoke on Disconnect.
// Used by: go test.
package google_test

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"harbour/internal/connectors/fakes"
)

func TestGoogleConsentFlowSetsUpTheConnector(t *testing.T) {
	e := newEnv(t)
	f := e.start("mila", bothParts)
	au, err := url.Parse(str(f["authorizeUrl"]))
	if err != nil || au.Host != "accounts.google.com" {
		t.Fatalf("authorizeUrl = %q", f["authorizeUrl"])
	}
	q := au.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("access_type") != "offline" || q.Get("prompt") != "consent" || q.Get("state") != str(f["id"]) ||
		q.Get("redirect_uri") != publicURL+"/api/connect/google/return" || q.Get("client_id") != clientID {
		t.Errorf("consent parameters = %v", q)
	}
	if !strings.Contains(q.Get("scope"), "auth/calendar") || !strings.Contains(q.Get("scope"), "auth/contacts") || strings.Contains(q.Get("scope"), "mail") || strings.Contains(q.Get("scope"), "gmail") {
		t.Errorf("scopes = %q", q.Get("scope"))
	}
	if f["state"] != "pending" || f["connector"] != nil {
		t.Errorf("flow = %v", f)
	}
	code, loc := e.consent(f)
	if code != http.StatusSeeOther || loc != "/settings/connectors?flow="+str(f["id"]) {
		t.Fatalf("return = %d %s", code, loc)
	}
	done := e.flow("mila", str(f["id"]))
	if done["state"] != "done" || done["error"] != "" || done["connector"] == nil {
		t.Fatalf("flow = %v", done)
	}
	id := str(done["connector"])
	e.waitFirst(id)
	view := e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))
	if view["provider"] != "google" || view["account"] != fakes.GoogleAddress || view["label"] != "Google" {
		t.Errorf("connector = %v", view)
	}
	perms := view["permissions"].(map[string]any)
	if perms["calendar"] != "write" || perms["contacts"] != "write" || perms["mail"] != false {
		t.Errorf("permissions = %v", perms)
	}
	// Tokens never leave the server.
	all := e.do("GET", "/api/connectors", "mila", "").Body.String() + e.do("GET", "/api/connect/flows/"+str(f["id"]), "mila", "").Body.String()
	for _, secret := range []string{clientSecret, "refresh-", "access-", "code-"} {
		if strings.Contains(all, secret) {
			t.Errorf("%q is in an answer", secret)
		}
	}
	// The state is used once.
	if code, loc := e.consentAgain(f); code != http.StatusSeeOther || loc != "/settings/connectors?error=expired" {
		t.Errorf("second return = %d %s", code, loc)
	}
}

// consentAgain replays the return address of a flow that already ended.
func (e *env) consentAgain(f map[string]any) (int, string) {
	back, err := e.g.Authorize(str(f["authorizeUrl"]))
	if err != nil {
		e.t.Fatal(err)
	}
	return e.ret(back)
}

func TestGooglePKCEWrongVerifierFails(t *testing.T) {
	e := newEnv(t)
	hc := &http.Client{Transport: e.set.Transport()}
	verifier := "a-verifier-of-at-least-forty-three-characters-long-aaa"
	sum := sha256.Sum256([]byte(verifier))
	au := "https://accounts.google.com/o/oauth2/v2/auth?" + url.Values{"client_id": {clientID}, "redirect_uri": {publicURL + "/cb"}, "response_type": {"code"},
		"state": {"s"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}.Encode()
	exchange := func(code, v string) int {
		resp, err := hc.PostForm("https://oauth2.googleapis.com/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {v},
			"redirect_uri": {publicURL + "/cb"}, "client_id": {clientID}, "client_secret": {clientSecret}})
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	back, _ := e.g.Authorize(au)
	u, _ := url.Parse(back)
	if got := exchange(u.Query().Get("code"), "not-the-verifier-not-the-verifier-not-the-verifier"); got != http.StatusBadRequest {
		t.Errorf("a wrong verifier = %d, want 400", got)
	}
	back, _ = e.g.Authorize(au)
	u, _ = url.Parse(back)
	if got := exchange(u.Query().Get("code"), verifier); got != http.StatusOK {
		t.Errorf("the right verifier = %d, want 200", got)
	}
	if got := exchange(u.Query().Get("code"), verifier); got != http.StatusBadRequest {
		t.Errorf("a code used twice = %d, want 400", got)
	}
}

func TestGoogleDeniedAndExpiredAndUnknownState(t *testing.T) {
	e := newEnv(t)
	e.g.Deny(true)
	f := e.start("mila", bothParts)
	code, loc := e.consent(f)
	if code != http.StatusSeeOther || loc != "/settings/connectors?flow="+str(f["id"]) {
		t.Errorf("denied return = %d %s", code, loc)
	}
	if got := e.flow("mila", str(f["id"])); got["state"] != "denied" || got["connector"] != nil {
		t.Errorf("denied flow = %v", got)
	}
	var n int
	_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM connectors").Row(&n)
	if n != 0 {
		t.Errorf("%d connectors after a denial", n)
	}
	e.g.Deny(false)
	// An unknown state.
	if code, loc := e.ret("https://home.example.org/api/connect/google/return?code=x&state=nonexistent0000"); code != http.StatusSeeOther || loc != "/settings/connectors?error=expired" {
		t.Errorf("unknown state = %d %s", code, loc)
	}
	// A flow older than 15 minutes.
	g := e.start("mila", `{"calendar":true,"returnTo":"/onboarding"}`)
	_, err := e.srv.App.DB().NewQuery("UPDATE connect_flows SET expiresAt = {:t} WHERE id = {:i}").Bind(map[string]any{"t": time.Now().Add(-time.Minute).UTC().Format("2006-01-02 15:04:05.000Z"), "i": g["id"]}).Execute()
	if err != nil {
		t.Fatal(err)
	}
	if code, loc := e.consent(g); code != http.StatusSeeOther || loc != "/settings/connectors?error=expired" {
		t.Errorf("expired = %d %s", code, loc)
	}
}

func TestGoogleStartChecks(t *testing.T) {
	e := newEnv(t)
	for body, want := range map[string]int{
		`{"calendar":true,"mail":true}`:                 http.StatusBadRequest,
		`{"contacts":"none"}`:                           http.StatusBadRequest,
		`{"calendar":true,"returnTo":"//evil.example"}`: http.StatusBadRequest,
		`{"calendar":true,"returnTo":"/onboarding"}`:    http.StatusCreated,
	} {
		if got := e.do("POST", "/api/connect/google", "mila", body).Code; got != want {
			t.Errorf("%s = %d, want %d", body, got, want)
		}
	}
	if got := e.do("POST", "/api/connect/google", "nina", `{"calendar":true}`).Code; got != http.StatusForbidden {
		t.Errorf("a kid = %d", got)
	}
	e.public = ""
	if rec := e.do("POST", "/api/connect/google", "mila", `{"calendar":true}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "server address") {
		t.Errorf("no public address = %d %s", rec.Code, rec.Body.String())
	}
	e.public = publicURL
	if err := e.reg.SetApp("google", "", nil, ""); err != nil {
		t.Fatal(err)
	}
	if rec := e.do("POST", "/api/connect/google", "mila", `{"calendar":true}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Ask your admin") {
		t.Errorf("no client ID = %d %s", rec.Code, rec.Body.String())
	}
}

func TestGoogleRefreshesAndReconnects(t *testing.T) {
	e := newEnv(t)
	id := e.signIn("mila", bothParts)
	e.waitFirst(id)
	cal := e.collection(id, "calendar")
	e.eventually(10*time.Second, "the events", func() bool { return e.objects(cal) == 4 })
	// An access token Google ended early is redeemed again from the refresh token.
	e.g.ExpireAccessTokens()
	e.g.ChangeEvent("pottery", map[string]any{"summary": "Pottery (refreshed)"})
	e.sync(id)
	if got := e.text(cal, e.href(cal, "pottery")); !strings.Contains(got, "Pottery (refreshed)") {
		t.Errorf("the check after a token ended did not bring the edit:\n%s", got)
	}
	// Revoked: the grant is gone at Google.
	e.g.RevokeAll()
	if _, err := e.reg.Sync(ctx, id); err == nil {
		t.Fatal("a revoked grant did not fail the check")
	}
	if view := e.json(e.do("GET", "/api/connectors/"+id, "mila", "")); view["state"] != "revoked" || !strings.Contains(str(view["stateWords"]), "sign in again") {
		t.Errorf("view = %v", view)
	}
	// A new sign-in to the same account is Reconnect.
	if again := e.signIn("mila", bothParts); again != id {
		t.Errorf("reconnect made a new connector %s", again)
	}
	e.waitFirst(id)
}

func TestGoogleDisconnectRevokesAtGoogle(t *testing.T) {
	e := newEnv(t)
	id := e.signIn("mila", `{"calendar":true}`)
	e.waitFirst(id)
	rec := e.do("DELETE", "/api/connectors/"+id, "mila", `{"keep":false}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "at-provider") {
		t.Fatalf("disconnect = %d %s", rec.Code, rec.Body.String())
	}
	if e.g.RevokeCalls() != 1 {
		t.Errorf("revoke calls = %d", e.g.RevokeCalls())
	}
}

func TestGoogleDownIsFailing(t *testing.T) {
	e := newEnv(t)
	id := e.signIn("mila", `{"calendar":true}`)
	e.waitFirst(id)
	e.g.Down(true)
	for range 3 {
		_, _ = e.reg.Sync(ctx, id)
	}
	view := e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))
	if view["state"] != "failing" || !strings.Contains(str(view["stateWords"]), "Google") {
		t.Errorf("view = %v", view)
	}
}

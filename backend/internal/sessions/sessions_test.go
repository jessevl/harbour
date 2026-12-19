// @file sessions_test.go
// @description Tests of signed-in browsers against a temporary app: a sign-in makes a session carried in the token, a refresh keeps it, Sign out for one session ends only that token, Sign out everywhere and a password change end them all, tokens from before sessions keep working and get one at their first refresh, lastSeen is written at most every five minutes, old sessions are pruned and a removed session signs its realtime clients out.
package sessions

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"harbour/internal/household"
	"harbour/internal/testutil"
)

type world struct {
	s    *testutil.Server
	svc  *Service
	mila *core.Record
	jan  *core.Record
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{}
	w.s = testutil.NewServer(t, func(app *tests.TestApp) {
		w.svc = New(app)
		w.svc.RegisterHooks(app)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			se.Router.Bind(w.svc.Middleware())
			household.RegisterRoutes(se.Router, household.Options{})
			RegisterRoutes(se.Router, w.svc)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, w.s.App)
	w.mila = testutil.CreateAdult(t, w.s.App, "mila@example.com")
	w.jan = testutil.CreateAdult(t, w.s.App, "jan@example.com")
	return w
}

func (w *world) signIn(t *testing.T, email, agent string) string {
	t.Helper()
	rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password",
		Body: `{"identity":"` + email + `","password":"` + testutil.Password + `"}`, Headers: map[string]string{"User-Agent": agent}})
	if rec.Code != http.StatusOK {
		t.Fatalf("sign in %s: %d %s", email, rec.Code, rec.Body)
	}
	return tokenOf(t, rec.Body.Bytes())
}

func tokenOf(t *testing.T, body []byte) string {
	t.Helper()
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Token == "" {
		t.Fatalf("no token in %s (%v)", body, err)
	}
	return out.Token
}

func sidOf(t *testing.T, token string) string {
	t.Helper()
	claims, err := security.ParseUnverifiedJWT(token)
	if err != nil {
		t.Fatal(err)
	}
	sid, _ := claims[Claim].(string)
	return sid
}

func (w *world) list(t *testing.T, token string) (int, []View) {
	t.Helper()
	rec := w.s.Get("/api/account/sessions", token)
	var out struct {
		Sessions []View `json:"sessions"`
	}
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code, out.Sessions
}

func (w *world) count(t *testing.T, person string) int {
	t.Helper()
	var n int
	if err := w.s.App.DB().NewQuery("SELECT COUNT(*) FROM sessions WHERE person = '" + person + "'").Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const firefox = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14.5; rv:132.0) Gecko/20100101 Firefox/132.0"

func TestSignInMakesASessionCarriedInTheToken(t *testing.T) {
	w := newWorld(t)
	token := w.signIn(t, "mila@example.com", firefox)
	sid := sidOf(t, token)
	if sid == "" {
		t.Fatal("the token carries no session")
	}
	code, list := w.list(t, token)
	if code != http.StatusOK || len(list) != 1 {
		t.Fatalf("list: %d %v", code, list)
	}
	got := list[0]
	if got.ID != sid || !got.Current || got.UserAgent != firefox || got.IP != "192.168.1.9" || got.SignedInAt == "" || got.LastSeenAt == "" {
		t.Errorf("session = %+v", got)
	}
	// Another person's list does not show it.
	if _, other := w.list(t, w.signIn(t, "jan@example.com", firefox)); len(other) != 1 || other[0].ID == sid {
		t.Errorf("jan sees %v", other)
	}
}

func TestSignOutOfOneSessionEndsOnlyThatToken(t *testing.T) {
	w := newWorld(t)
	laptop := w.signIn(t, "mila@example.com", firefox)
	phone := w.signIn(t, "mila@example.com", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Safari/604.1")
	_, list := w.list(t, phone)
	if len(list) != 2 {
		t.Fatalf("two sign-ins, %d sessions", len(list))
	}
	// Jan cannot end Mila's session.
	jan := w.signIn(t, "jan@example.com", firefox)
	if rec := w.s.Do(testutil.Request{Method: http.MethodDelete, URL: "/api/account/sessions/" + sidOf(t, laptop), Token: jan}); rec.Code != http.StatusNotFound {
		t.Fatalf("another person's session: %d", rec.Code)
	}
	if rec := w.s.Do(testutil.Request{Method: http.MethodDelete, URL: "/api/account/sessions/" + sidOf(t, laptop), Token: phone}); rec.Code != http.StatusNoContent {
		t.Fatalf("sign out the laptop: %d %s", rec.Code, rec.Body)
	}
	if code, _ := w.list(t, laptop); code != http.StatusUnauthorized {
		t.Errorf("the laptop's token still works: %d", code)
	}
	// It cannot be refreshed back to life either.
	if rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-refresh", Token: laptop}); rec.Code != http.StatusUnauthorized {
		t.Errorf("refresh of a removed session: %d", rec.Code)
	}
	// A public route still answers to a browser that carries the dead token (the sign-in screen).
	if rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password", Token: laptop,
		Body: `{"identity":"mila@example.com","password":"` + testutil.Password + `"}`}); rec.Code != http.StatusOK {
		t.Errorf("signing in again with the dead token in the header: %d", rec.Code)
	}
	if code, list := w.list(t, phone); code != http.StatusOK || len(list) != 2 {
		t.Errorf("the phone: %d, %d sessions (the phone and the new sign-in)", code, len(list))
	}
}

func TestRefreshKeepsTheSession(t *testing.T) {
	w := newWorld(t)
	token := w.signIn(t, "mila@example.com", firefox)
	rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-refresh", Token: token})
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body)
	}
	fresh := tokenOf(t, rec.Body.Bytes())
	if sidOf(t, fresh) != sidOf(t, token) {
		t.Error("a refresh made a new session")
	}
	if n := w.count(t, w.mila.Id); n != 1 {
		t.Errorf("%d sessions after a refresh", n)
	}
	claims, _ := security.ParseUnverifiedJWT(fresh)
	if r, _ := claims[core.TokenClaimRefreshable].(bool); !r {
		t.Error("the minted token is not refreshable")
	}
}

// Tokens issued before migration 041s carry no session: they keep working, and their first refresh gives them one.
func TestTokensFromBeforeSessionsKeepWorkingAndGetOneAtRefresh(t *testing.T) {
	w := newWorld(t)
	old := testutil.Token(t, w.mila)
	if sidOf(t, old) != "" {
		t.Fatal("the old-style token already has a session")
	}
	if code, list := w.list(t, old); code != http.StatusOK || len(list) != 0 {
		t.Fatalf("old token: %d %v", code, list)
	}
	rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-refresh", Token: old, Headers: map[string]string{"User-Agent": firefox}})
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh: %d", rec.Code)
	}
	fresh := tokenOf(t, rec.Body.Bytes())
	if sidOf(t, fresh) == "" {
		t.Fatal("the refresh gave no session")
	}
	if _, list := w.list(t, fresh); len(list) != 1 || !list[0].Current || list[0].UserAgent != firefox {
		t.Errorf("after the refresh: %v", list)
	}
}

func TestSignOutEverywhereAndAPasswordChangeEndEverySession(t *testing.T) {
	w := newWorld(t)
	a := w.signIn(t, "mila@example.com", firefox)
	b := w.signIn(t, "mila@example.com", firefox)
	rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/account/password", Token: a,
		Body: `{"oldPassword":"` + testutil.Password + `","password":"a-new-password-1"}`})
	if rec.Code != http.StatusOK {
		t.Fatalf("password: %d %s", rec.Code, rec.Body)
	}
	fresh := tokenOf(t, rec.Body.Bytes())
	if code, _ := w.list(t, b); code != http.StatusUnauthorized {
		t.Errorf("another session survived the password change: %d", code)
	}
	code, list := w.list(t, fresh)
	if code != http.StatusOK || len(list) != 1 || !list[0].Current || list[0].ID == sidOf(t, a) {
		t.Errorf("after the password change: %d %v", code, list)
	}
	if rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/account/sign-out-everywhere", Token: fresh}); rec.Code != http.StatusNoContent {
		t.Fatalf("sign out everywhere: %d", rec.Code)
	}
	if n := w.count(t, w.mila.Id); n != 0 {
		t.Errorf("%d sessions after Sign out everywhere", n)
	}
}

func TestSignOutEndsThisBrowsersSession(t *testing.T) {
	w := newWorld(t)
	token := w.signIn(t, "mila@example.com", firefox)
	if rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/account/sign-out", Token: token}); rec.Code != http.StatusNoContent {
		t.Fatalf("sign out: %d", rec.Code)
	}
	if n := w.count(t, w.mila.Id); n != 0 {
		t.Errorf("%d sessions after sign-out", n)
	}
	if code, _ := w.list(t, token); code != http.StatusUnauthorized {
		t.Errorf("the token still works: %d", code)
	}
	// An old token without a session signs out without an error.
	if rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/account/sign-out", Token: testutil.Token(t, w.mila)}); rec.Code != http.StatusNoContent {
		t.Errorf("sign out with an old token: %d", rec.Code)
	}
	if rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/account/sign-out"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", rec.Code)
	}
}

func TestLastSeenIsWrittenAtMostEveryFiveMinutes(t *testing.T) {
	w := newWorld(t)
	clock := time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)
	w.svc.now = func() time.Time { return clock }
	token := w.signIn(t, "mila@example.com", firefox)
	sid := sidOf(t, token)
	seen := func() string {
		var v string
		if err := w.s.App.DB().NewQuery("SELECT lastSeen FROM sessions WHERE id = '" + sid + "'").Row(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	first := seen()
	clock = clock.Add(3 * time.Minute)
	w.list(t, token)
	if seen() != first {
		t.Errorf("lastSeen written after 3 minutes: %s", seen())
	}
	clock = clock.Add(3 * time.Minute)
	w.list(t, token)
	if !strings.HasPrefix(seen(), "2026-11-12 09:06:00") {
		t.Errorf("lastSeen after 6 minutes = %s", seen())
	}
}

func TestPruneDropsSessionsNoTokenCanStillUse(t *testing.T) {
	w := newWorld(t)
	clock := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	w.svc.now = func() time.Time { return clock }
	old := w.signIn(t, "mila@example.com", firefox)
	clock = clock.AddDate(0, 0, 9) // past the seven-day token and the day to spare
	recent := w.signIn(t, "mila@example.com", firefox)
	if err := w.svc.Prune(); err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := w.s.App.DB().NewQuery("SELECT id FROM sessions").Column(&ids); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != sidOf(t, recent) || ids[0] == sidOf(t, old) {
		t.Errorf("after the prune: %v", ids)
	}
}

func TestADatabaseErrorIsAServerErrorNotASignedOutRequest(t *testing.T) {
	w := newWorld(t)
	token := w.signIn(t, "mila@example.com", firefox)
	exec := func(q string) {
		t.Helper()
		if _, err := w.s.App.DB().NewQuery(q).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	forget := func() {
		w.svc.mu.Lock()
		w.svc.known = map[string]entry{} // the next request reads the table
		w.svc.mu.Unlock()
	}
	forget()
	exec("ALTER TABLE sessions RENAME TO sessions_away")
	// The read fails: the request does not go through, and it is not a 401 either (the browser would show the session-expired prompt).
	if code, _ := w.list(t, token); code != http.StatusServiceUnavailable {
		t.Errorf("session table unreadable: %d, want 503", code)
	}
	exec("ALTER TABLE sessions_away RENAME TO sessions")
	if code, list := w.list(t, token); code != http.StatusOK || len(list) != 1 {
		t.Errorf("after the table is back: %d, %d sessions", code, len(list))
	}
	// A missing row is still signed out.
	exec("DELETE FROM sessions")
	forget()
	if code, _ := w.list(t, token); code != http.StatusUnauthorized {
		t.Errorf("removed session: %d, want 401", code)
	}
}

func TestRemovingASessionSignsOutItsRealtimeClients(t *testing.T) {
	w := newWorld(t)
	token := w.signIn(t, "mila@example.com", firefox)
	other := w.signIn(t, "mila@example.com", firefox)
	mine, theirs := subscriptions.NewDefaultClient(), subscriptions.NewDefaultClient()
	for c, tok := range map[subscriptions.Client]string{mine: token, theirs: other} {
		c.Set(apis.RealtimeClientAuthKey, w.mila)
		c.Set(clientKey, sidOf(t, tok))
		w.s.App.SubscriptionsBroker().Register(c)
	}
	if err := w.svc.Remove(w.mila.Id, sidOf(t, token)); err != nil {
		t.Fatal(err)
	}
	if mine.Get(apis.RealtimeClientAuthKey) != nil {
		t.Error("the removed session's realtime client is still signed in")
	}
	if theirs.Get(apis.RealtimeClientAuthKey) == nil {
		t.Error("another session's realtime client was signed out")
	}
}

// PocketBase v0.42 answers 401 to any Authorization header that loads no person; the browser SDK signs out on it.
func TestAnExpiredOrUnknownTokenIsA401AndAValidOneIsNot(t *testing.T) {
	w := newWorld(t)
	good := w.signIn(t, "mila@example.com", firefox)
	if code, _ := w.list(t, good); code != http.StatusOK {
		t.Fatalf("valid token: %d", code)
	}
	col := w.mila.Collection()
	expired, err := security.NewJWT(map[string]any{
		core.TokenClaimId: w.mila.Id, core.TokenClaimCollectionId: col.Id, core.TokenClaimType: core.TokenTypeAuth,
		core.TokenClaimRefreshable: true, Claim: sidOf(t, good),
	}, w.mila.TokenKey()+col.AuthToken.Secret, -time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for name, token := range map[string]string{"expired": expired, "garbage": "not-a-token", "expired with Bearer": "Bearer " + expired, "Basic": "Basic am9objpwdw=="} {
		if rec := w.s.Get("/api/account/sessions", token); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d, want 401", name, rec.Code)
		}
	}
	// A public route (the sign-in screen, /api/config) still answers a browser that holds the expired token.
	if rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password", Token: expired,
		Body: `{"identity":"mila@example.com","password":"` + testutil.Password + `"}`}); rec.Code != http.StatusOK {
		t.Errorf("sign-in with the expired token in the header: %d", rec.Code)
	}
}

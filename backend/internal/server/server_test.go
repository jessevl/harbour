// @file server_test.go
// @description Tests the server wiring end to end: health, config, headers, static serving, the admin UI block, rate limits, the superuser from the environment, the installer, and the fake household on serve.
package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	kitstatic "github.com/jessevl/frameer/go/static"

	"harbour/internal/config"
	"harbour/internal/testutil"
)

// newTestServer builds the full Harbour server on a temporary app, with a small fake frontend build.
func newTestServer(t *testing.T, cfg config.Config) *testutil.Server {
	t.Helper()
	return newTestServerWith(t, cfg, nil)
}

// newTestServerWith is newTestServer with a step that runs on the app after Setup, for tests that bind more hooks.
func newTestServerWith(t *testing.T, cfg config.Config, after func(app *tests.TestApp)) *testutil.Server {
	t.Helper()
	dist := t.TempDir()
	write := func(name, content string) {
		full := filepath.Join(dist, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "<!doctype html><title>Harbour</title>")
	write("assets/index-abc123.js", "console.log('harbour')")
	write("icons/icon-32.png", "png")
	cfg.FrontendDir = dist

	return testutil.NewServer(t, func(app *tests.TestApp) {
		Setup(app, cfg, "1.2.3")
		if after != nil {
			after(app)
		}
	})
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("response is not a JSON object: %v (%s)", err, rec.Body)
	}
	return out
}

func newSuperuser(t *testing.T, app core.App) *core.Record {
	t.Helper()
	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	su := core.NewRecord(col)
	su.SetEmail("root@example.com")
	su.SetPassword("password1234")
	if err := app.Save(su); err != nil {
		t.Fatal(err)
	}
	return su
}

// TestServeCreatesSecretKey: the key exists from the first start, so a backup taken before anything was sealed holds it.
func TestServeCreatesSecretKey(t *testing.T) {
	s := newTestServer(t, config.Config{})
	path := filepath.Join(s.App.DataDir(), "secret.key")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("secret.key after serve: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	first, err := os.ReadFile(path)
	if err != nil || len(first) != 32 {
		t.Fatalf("key: %d bytes, %v", len(first), err)
	}

	// A second start (the cached box dropped, as in a new process) keeps the same key.
	s.App.Store().Remove("harbour.secrets")
	router, err := apis.NewRouter(s.App)
	if err != nil {
		t.Fatal(err)
	}
	err = s.App.OnServe().Trigger(&core.ServeEvent{App: s.App, Router: router}, func(*core.ServeEvent) error { return nil })
	if err != nil {
		t.Fatalf("second serve: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil || string(second) != string(first) {
		t.Fatalf("key changed on second start (%v)", err)
	}
}

func TestHealth(t *testing.T) {
	s := newTestServer(t, config.Config{})

	rec := s.Get("/api/health", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if body := decode(t, rec); body["status"] != "ok" || body["version"] != "1.2.3" {
		t.Fatalf("unexpected body %v", body)
	}

	// Superusers keep PocketBase's own response: the dashboard reads diagnostics from it.
	su := testutil.Token(t, newSuperuser(t, s.App))
	if body := decode(t, s.Get("/api/health", su)); body["message"] == nil {
		t.Fatalf("superuser should get PocketBase's health response, got %v", body)
	}
}

func TestConfigDavURL(t *testing.T) {
	s := newTestServer(t, config.Config{PublicURL: "https://home.example.org"})
	body := decode(t, s.Get("/api/config", ""))
	if body["davUrl"] != "https://home.example.org/dav/" || body["publicUrl"] != "https://home.example.org" {
		t.Errorf("davUrl = %v, publicUrl = %v, want the public address (with /dav/)", body["davUrl"], body["publicUrl"])
	}
}

// HARBOUR_CONTACT is in the config, for "Ask the person who runs this server" on the sign-in page.
func TestConfigContact(t *testing.T) {
	s := newTestServer(t, config.Config{Contact: "Jelle, jelle@example.org"})
	if got := decode(t, s.Get("/api/config", ""))["contact"]; got != "Jelle, jelle@example.org" {
		t.Errorf("contact = %v", got)
	}
}

func TestPublicURLWarningAtStart(t *testing.T) {
	cases := map[string]string{
		"":                         "HARBOUR_PUBLIC_URL is not set",
		"http://home.example.org":  "plain http",
		"home.example.org":         "is not an address",
		"https://home.example.org": "",
	}
	for u, want := range cases {
		app := testutil.NewApp(t)
		log, buf := testLog()
		warnPublicURL(app, log, config.Config{PublicURL: u})
		if got := buf.String(); (want == "") != (got == "") || !strings.Contains(got, want) || (want != "" && !strings.Contains(got, "level=WARN")) {
			t.Errorf("%q: logged %q, want %q", u, got, want)
		}
		if strings.Count(buf.String(), "\n") > 1 {
			t.Errorf("%q: more than one line: %s", u, buf)
		}
	}
}

func TestConfig(t *testing.T) {
	s := newTestServer(t, config.Config{})
	rec := s.Get("/api/config", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := decode(t, rec)
	if body["version"] != "1.2.3" || body["needsSetup"] != true || body["fake"] != false {
		t.Errorf("unexpected config %v", body)
	}
	if len(body) != 7 {
		t.Errorf("the config has exactly version, serverName, needsSetup, fake, davUrl, publicUrl and contact: %v", body)
	}
	if body["davUrl"] != "" || body["publicUrl"] != "" || body["contact"] != "" {
		t.Errorf("without a public address or contact: davUrl %v, publicUrl %v, contact %v, want empty", body["davUrl"], body["publicUrl"], body["contact"])
	}

	testutil.CreateHousehold(t, s.App)
	if body := decode(t, s.Get("/api/config", "")); body["needsSetup"] != false {
		t.Errorf("needsSetup after the household exists: %v", body)
	}
	if body := decode(t, newTestServer(t, config.Config{Fake: true}).Get("/api/config", "")); body["fake"] != true {
		t.Errorf("fake = %v", body["fake"])
	}
}

func TestConfigServerNameAndPublicURL(t *testing.T) {
	if got := serverName(config.Config{}, "harbour.home:8070"); got != "harbour.home" {
		t.Errorf("host with port: %q", got)
	}
	if got := serverName(config.Config{}, "harbour.home"); got != "harbour.home" {
		t.Errorf("bare host: %q", got)
	}
	if got := serverName(config.Config{ServerName: "Home server"}, "harbour.home"); got != "Home server" {
		t.Errorf("configured name: %q", got)
	}
	s := newTestServer(t, config.Config{ServerName: "harbour.home", PublicURL: "https://harbour.example.com"})
	if body := decode(t, s.Get("/api/config", "")); body["serverName"] != "harbour.home" {
		t.Errorf("serverName = %v", body["serverName"])
	}
	if got := s.App.Settings().Meta.AppURL; got != "https://harbour.example.com" {
		t.Errorf("the e-mail links start with %q", got)
	}
	if h := s.App.Settings().TrustedProxy.Headers; len(h) != 0 {
		t.Errorf("trusted proxy headers without the setting: %v", h)
	}
	if got := s.App.Settings().Meta.AppName; got != "Harbour" {
		t.Errorf("the application is called %q", got)
	}
}

func TestSecurityHeaders(t *testing.T) {
	s := newTestServer(t, config.Config{})
	for _, url := range []string{"/", "/api/health", "/api/config", "/assets/index-abc123.js"} {
		h := s.Get(url, "").Header()
		for name, want := range map[string]string{
			"X-Content-Type-Options":  "nosniff",
			"Referrer-Policy":         "strict-origin-when-cross-origin",
			"Permissions-Policy":      permissionsPolicy,
			"Content-Security-Policy": contentSecurityPolicy,
		} {
			if got := h.Get(name); got != want {
				t.Errorf("%s %s = %q, want %q", url, name, got, want)
			}
		}
	}
	if csp := contentSecurityPolicy; strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Errorf("script-src must not allow inline or eval scripts: %s", csp)
	}
}

func TestStaticServingAndCacheHeaders(t *testing.T) {
	s := newTestServer(t, config.Config{})

	tests := []struct {
		url, cache, body string
		status           int
	}{
		{"/", kitstatic.CacheRevalidate, "<title>Harbour</title>", 200},
		{"/some/app/route", kitstatic.CacheRevalidate, "<title>Harbour</title>", 200},
		{"/invite/abc-DEF_123", kitstatic.CacheRevalidate, "<title>Harbour</title>", 200},
		{"/assets/index-abc123.js", kitstatic.CacheImmutable, "console.log", 200},
		{"/icons/icon-32.png", kitstatic.CacheRevalidate, "png", 200},
		{"/assets/missing-deadbeef.js", kitstatic.CacheImmutable, "", 404},
		{"/missing.png", kitstatic.CacheRevalidate, "", 404},
	}
	for _, tc := range tests {
		rec := s.Get(tc.url, "")
		if rec.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.url, rec.Code, tc.status)
			continue
		}
		if tc.status == 200 && !strings.Contains(rec.Body.String(), tc.body) {
			t.Errorf("%s: unexpected body %q", tc.url, rec.Body)
		}
		if got := rec.Header().Get("Cache-Control"); tc.status == 200 && got != tc.cache {
			t.Errorf("%s: Cache-Control %q, want %q", tc.url, got, tc.cache)
		}
	}

	t.Run("links with tokens are not indexed and send no referrer", func(t *testing.T) {
		for _, url := range []string{"/invite/sometoken"} {
			h := s.Get(url, "").Header()
			if h.Get("Referrer-Policy") != "no-referrer" || h.Get("X-Robots-Tag") != "noindex, nofollow" {
				t.Errorf("%s: %v", url, h)
			}
		}
		if got := s.Get("/some/app/route", "").Header().Get("X-Robots-Tag"); got != "" {
			t.Errorf("the app itself is not hidden from robots: %q", got)
		}
	})
	t.Run("unknown API paths are JSON 404s, not the SPA", func(t *testing.T) {
		rec := s.Get("/api/nothing-here", "")
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "<title>") {
			t.Fatalf("status %d body %s", rec.Code, rec.Body)
		}
	})
}

func TestAdminUIRestriction(t *testing.T) {
	t.Run("not found by default", func(t *testing.T) {
		s := newTestServer(t, config.Config{})
		for _, url := range []string{"/_/", "/_", "/_/index.html", "/_/extensions.js"} {
			if rec := s.Get(url, ""); rec.Code != http.StatusNotFound {
				t.Fatalf("%s: status %d, want 404", url, rec.Code)
			}
		}
		// Not even a superuser gets in while it is off.
		su := testutil.Token(t, newSuperuser(t, s.App))
		if rec := s.Get("/_/", su); rec.Code != http.StatusNotFound {
			t.Fatalf("superuser: status %d, want 404", rec.Code)
		}
	})
	t.Run("allowed when enabled, without the app CSP", func(t *testing.T) {
		s := newTestServer(t, config.Config{AllowAdminUI: true})
		rec := s.Get("/_/", "")
		if rec.Code == http.StatusNotFound || rec.Code == http.StatusForbidden {
			t.Fatalf("status %d, want the dashboard", rec.Code)
		}
		if rec.Header().Get("Content-Security-Policy") != "" {
			t.Fatal("the dashboard needs inline scripts and must not get the app CSP")
		}
	})
}

func TestAuthEndpointsAreRateLimited(t *testing.T) {
	s := newTestServer(t, config.Config{})
	login := func(addr string) int {
		return s.Do(testutil.Request{
			Method: http.MethodPost, URL: "/api/collections/users/auth-with-password",
			Body: `{"identity":"x@example.com","password":"wrongwrongwrong"}`, RemoteAddr: addr,
		}).Code
	}

	for i := 0; i < authAttemptsPerMinute; i++ {
		if code := login("203.0.113.7:4000"); code == http.StatusTooManyRequests {
			t.Fatalf("attempt %d was limited too early", i+1)
		}
	}
	if code := login("203.0.113.7:4001"); code != http.StatusTooManyRequests {
		t.Fatalf("attempt %d: status %d, want 429", authAttemptsPerMinute+1, code)
	}
	if code := login("203.0.113.8:4000"); code == http.StatusTooManyRequests {
		t.Fatal("another IP must have its own budget")
	}

	// The superuser login is a brute-force target too.
	su := func() int {
		return s.Do(testutil.Request{
			Method: http.MethodPost, URL: "/api/collections/_superusers/auth-with-password",
			Body: `{"identity":"x@example.com","password":"wrongwrongwrong"}`, RemoteAddr: "203.0.113.9:1",
		}).Code
	}
	for i := 0; i < authAttemptsPerMinute; i++ {
		su()
	}
	if code := su(); code != http.StatusTooManyRequests {
		t.Fatalf("superuser login not limited: status %d", code)
	}
}

func TestSetupAndInvitationsShareTheSignInLimiter(t *testing.T) {
	s := newTestServer(t, config.Config{})
	post := func(url, addr string) int {
		return s.Do(testutil.Request{Method: http.MethodPost, URL: url, Body: `{}`, RemoteAddr: addr}).Code
	}
	// Five requests mixed across the three endpoints use the budget; the sixth is limited, wherever it goes.
	for i, url := range []string{"/api/setup", "/api/invitations/aaa/accept", "/api/setup", "/api/invitations/bbb/accept", "/api/collections/users/auth-with-password"} {
		if code := post(url, "203.0.113.20:1"); code == http.StatusTooManyRequests {
			t.Fatalf("request %d (%s) limited too early", i+1, url)
		}
	}
	for _, url := range []string{"/api/setup", "/api/invitations/ccc/accept"} {
		if code := post(url, "203.0.113.20:1"); code != http.StatusTooManyRequests {
			t.Errorf("%s: status %d, want 429", url, code)
		}
	}
	// Reading is free: the first-run check and the invitation page are not limited.
	for i := 0; i < 10; i++ {
		if code := s.Do(testutil.Request{Method: http.MethodGet, URL: "/api/setup", RemoteAddr: "203.0.113.20:1"}).Code; code != http.StatusOK {
			t.Fatalf("GET /api/setup: %d", code)
		}
	}
}

// Harbour has no mail server to send the link; the sign-in page says to ask whoever runs the server.
func TestPasswordResetByMailAnswers404OnEveryAuthCollection(t *testing.T) {
	s := newTestServer(t, config.Config{})
	testutil.CreateHousehold(t, s.App)
	testutil.CreatePerson(t, s.App, testutil.Person{Email: "jelle@example.com", Admin: true})
	for _, c := range []string{"users", "_superusers"} {
		for _, tc := range []struct{ action, body string }{
			{"request-password-reset", `{"email":"jelle@example.com"}`},
			{"confirm-password-reset", `{"token":"x","password":"another long password","passwordConfirm":"another long password"}`},
		} {
			rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/" + c + "/" + tc.action, Body: tc.body, RemoteAddr: "203.0.113.50:1"})
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s: %d, want 404 (%s)", c, tc.action, rec.Code, rec.Body)
			}
		}
	}
	// The other auth actions are untouched.
	if rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password", Body: `{"identity":"jelle@example.com","password":"wrong wrong wrong"}`, RemoteAddr: "203.0.113.51:1"}); rec.Code != http.StatusBadRequest {
		t.Errorf("auth-with-password: %d", rec.Code)
	}
	if isRateLimitedAuthPath(http.MethodPost, "/api/collections/users/request-password-reset") {
		t.Error("a route that answers 404 needs no limiter")
	}
}

func TestAccountPasswordChangeSharesTheSignInLimiter(t *testing.T) {
	if !isRateLimitedAuthPath(http.MethodPost, "/api/account/password") {
		t.Error("the password change checks the old password and must be limited")
	}
	if isRateLimitedAuthPath(http.MethodGet, "/api/account/password") {
		t.Error("only POST is limited")
	}
}

func TestBackgroundWorkIsWired(t *testing.T) {
	s := newTestServer(t, config.Config{JobWorkers: 1})
	found := false
	for _, j := range s.App.Cron().Jobs() {
		found = found || j.Id() == "harbour_jobs_prune"
	}
	if !found {
		t.Fatal("the job pruning task is not scheduled")
	}
}

func TestFakeHouseholdIsSeededOnServe(t *testing.T) {
	s := newTestServer(t, config.Config{Fake: true, FakePassword: "harbour-dev-only"})
	if need := decode(t, s.Get("/api/config", ""))["needsSetup"]; need != false {
		t.Fatalf("needsSetup = %v after the seed", need)
	}
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password", Body: `{"identity":"jelle@harbour.test","password":"harbour-dev-only"}`})
	if rec.Code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", rec.Code, rec.Body)
	}
	token, _ := decode(t, rec)["token"].(string)
	hh := decode(t, s.Get("/api/household", token))
	if hh["name"] != "The Verbeek home" || len(hh["people"].([]any)) != 5 {
		t.Errorf("household = %v", hh)
	}
	// The seed runs on every start and does nothing the second time.
	s.Restart(t)
	if n, _ := s.App.CountRecords("users"); n != 5 {
		t.Errorf("%d people after a restart", n)
	}
}

func TestInstallerNeverLaunchesABrowser(t *testing.T) {
	app := testutil.NewApp(t)
	Setup(app, config.Config{FrontendDir: t.TempDir()}, "1.2.3")
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	defaultCalled := false
	event := &core.ServeEvent{App: app, Router: router, InstallerFunc: func(core.App, *core.Record, string) error {
		defaultCalled = true
		return nil
	}}
	if err := app.OnServe().Trigger(event, func(e *core.ServeEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.OnTerminate().Trigger(&core.TerminateEvent{App: app}) })

	superusers, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	system := core.NewRecord(superusers)
	system.SetEmail(core.DefaultInstallerEmail)
	system.SetPassword("installer-password")
	if err := app.Save(system); err != nil {
		t.Fatal(err)
	}
	if event.InstallerFunc == nil {
		t.Fatal("installer was removed; the link should still be printed")
	}
	if err := event.InstallerFunc(app, system, "http://127.0.0.1:8090"); err != nil {
		t.Fatalf("installer: %v", err)
	}
	if defaultCalled {
		t.Fatal("PocketBase's default installer (which launches a browser) is still in place")
	}
}

func TestTrustedProxyHeadersApplied(t *testing.T) {
	s := newTestServer(t, config.Config{})
	if err := applyPublicURL(s.App, config.Config{TrustedProxyHeaders: []string{"X-Forwarded-For"}}); err != nil {
		t.Fatal(err)
	}
	if h := s.App.Settings().TrustedProxy.Headers; len(h) != 1 || h[0] != "X-Forwarded-For" {
		t.Errorf("headers = %v", h)
	}
}

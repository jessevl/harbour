// @file cors_test.go
// @description Cross-origin calls: no origin is allowed without HARBOUR_PUBLIC_URL, and only that origin is allowed with it. PocketBase's own default ("*") is replaced.
package server

import (
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"

	"harbour/internal/config"
	"harbour/internal/testutil"
)

// withPocketBaseCORS binds what `serve` binds before the OnServe hooks run, so the test starts where production does.
func withPocketBaseCORS(app *tests.TestApp) {
	app.OnServe().Bind(&hook.Handler[*core.ServeEvent]{
		Id:       "test_pb_cors",
		Priority: -2000,
		Func: func(se *core.ServeEvent) error {
			se.Router.Bind(apis.CORS(apis.CORSConfig{AllowOrigins: []string{"*"}, AllowMethods: []string{http.MethodGet, http.MethodPost}}))
			return se.Next()
		},
	})
}

func allowOrigin(t *testing.T, cfg config.Config, origin string) string {
	t.Helper()
	s := newTestServerWith(t, cfg, withPocketBaseCORS)
	rec := s.Do(testutil.Request{Method: http.MethodGet, URL: "/api/health", Headers: map[string]string{"Origin": origin}})
	return rec.Header().Get("Access-Control-Allow-Origin")
}

func TestCORSIsLimitedToThePublicURL(t *testing.T) {
	if got := allowOrigin(t, config.Config{PublicURL: "https://harbour.example.org"}, "https://evil.example"); got != "" {
		t.Errorf("a foreign origin was allowed: %q", got)
	}
	if got := allowOrigin(t, config.Config{PublicURL: "https://harbour.example.org"}, "https://harbour.example.org"); got != "https://harbour.example.org" {
		t.Errorf("the public origin got %q", got)
	}
}

func TestCORSAlsoCoversPocketBaseRoutes(t *testing.T) {
	s := newTestServerWith(t, config.Config{PublicURL: "https://harbour.example.org"}, withPocketBaseCORS)
	for origin, want := range map[string]string{"https://harbour.example.org": "https://harbour.example.org", "https://evil.example": ""} {
		rec := s.Do(testutil.Request{Method: http.MethodOptions, URL: "/api/collections/users/auth-with-password", Headers: map[string]string{"Origin": origin, "Access-Control-Request-Method": "POST"}})
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("preflight from %s: allow-origin %q, want %q", origin, got, want)
		}
	}
}

func TestNoCORSWithoutAPublicURL(t *testing.T) {
	if got := allowOrigin(t, config.Config{}, "https://evil.example"); got != "" {
		t.Errorf("an origin was allowed without a public URL: %q", got)
	}
}

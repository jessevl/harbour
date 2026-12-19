// @file suiteapps_test.go
// @description GET /api/suite/apps through the real router: a signed-in person gets the apps of HARBOUR_SUITE_APPS, an empty list when it is unset, and a signed-out caller gets 401.
// Used by: make check (go test ./internal/server).
package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"harbour/internal/config"
	"harbour/internal/testutil"
)

func suiteAppsFor(t *testing.T, env string) (*testutil.Server, string) {
	t.Helper()
	cfg := config.Load(func(k string) string {
		if k == "HARBOUR_SUITE_APPS" {
			return env
		}
		return ""
	})
	cfg.Fake, cfg.FakePassword = true, "harbour-dev-only"
	s := newTestServer(t, cfg)
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password", Body: `{"identity":"jelle@harbour.test","password":"harbour-dev-only"}`})
	if rec.Code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", rec.Code, rec.Body)
	}
	token, _ := decode(t, rec)["token"].(string)
	return s, token
}

func TestSuiteAppsListsConfiguredApps(t *testing.T) {
	s, token := suiteAppsFor(t, "Drift=https://drift.home, Yard=http://yard.lan:8080/")
	rec := s.Get("/api/suite/apps", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got struct{ Apps []config.SuiteApp }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Apps) != 2 || got.Apps[0] != (config.SuiteApp{ID: "drift", Name: "Drift", URL: "https://drift.home"}) || got.Apps[1].ID != "yard" {
		t.Errorf("apps = %+v", got.Apps)
	}
}

func TestSuiteAppsEmptyWhenUnset(t *testing.T) {
	s, token := suiteAppsFor(t, "")
	rec := s.Get("/api/suite/apps", token)
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"apps\":[]}\n" && rec.Body.String() != "{\"apps\":[]}" {
		t.Errorf("unset: %d %q", rec.Code, rec.Body)
	}
}

func TestSuiteAppsNeedsSignIn(t *testing.T) {
	s, _ := suiteAppsFor(t, "Drift=https://drift.home")
	if rec := s.Get("/api/suite/apps", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", rec.Code)
	}
}

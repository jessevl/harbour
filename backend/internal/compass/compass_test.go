// @file compass_test.go
// @description Tests of Harbour's Compass settings and endpoints: standalone, an admin stores the address and a
// token (sealed, never returned), switches features and tests the connection; under Yard the address and token cannot
// be changed; members see whether features are on but not the address; only admins change or test anything; a feature
// is "can" only when Compass lists its task.
package compass_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/compass"
	"harbour/internal/compass/compasstest"
	"harbour/internal/testutil"
)

func server(t *testing.T, envURL, envToken string) (*testutil.Server, *compass.Service) {
	t.Helper()
	var svc *compass.Service
	srv := testutil.NewServer(t, func(app *tests.TestApp) {
		svc = compass.New(app, envURL, envToken)
		app.OnServe().BindFunc(func(e *core.ServeEvent) error {
			compass.RegisterRoutes(e.Router, svc)
			return e.Next()
		})
	})
	testutil.CreateHousehold(t, srv.App)
	return srv, svc
}

func decode(t *testing.T, body string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return out
}

func TestStandaloneSettings(t *testing.T) {
	fake := compasstest.New("tok-123")
	defer fake.Close()
	fake.Without("recipe")
	srv, svc := server(t, "", "")
	admin := testutil.Token(t, testutil.CreateAdmin(t, srv.App, "jelle@example.com"))
	member := testutil.Token(t, testutil.CreateAdult(t, srv.App, "mila@example.com"))

	st := decode(t, srv.Get("/api/compass", admin).Body.String())
	if st["configured"] != false || st["managed"] != false || st["url"] != "" || st["tokenSet"] != false {
		t.Errorf("nothing set = %v", st)
	}
	if r := srv.Do(testutil.Request{Method: http.MethodPatch, URL: "/api/compass", Token: member, Body: `{"url":"http://x"}`}); r.Code != http.StatusForbidden {
		t.Errorf("a member changes Compass: %d", r.Code)
	}
	if r := srv.Do(testutil.Request{Method: http.MethodPatch, URL: "/api/compass", Token: admin, Body: `{"url":"ftp://x"}`}); r.Code != http.StatusBadRequest {
		t.Errorf("an ftp address: %d", r.Code)
	}
	r := srv.Do(testutil.Request{Method: http.MethodPatch, URL: "/api/compass", Token: admin, Body: `{"url":"` + fake.URL + `/","token":"tok-123","switches":{"gist":false}}`})
	if r.Code != http.StatusOK {
		t.Fatalf("save = %d %s", r.Code, r.Body.String())
	}
	if strings.Contains(r.Body.String(), "tok-123") {
		t.Error("the token is returned")
	}
	st = decode(t, r.Body.String())
	can := st["can"].(map[string]any)
	if st["configured"] != true || st["url"] != fake.URL || st["tokenSet"] != true || st["model"] != "Fake-4B" || can["gist"] != false || can["recipe"] != false || can["lines"] != true {
		t.Errorf("after save = %v", st)
	}
	var raw string
	if err := srv.App.DB().NewQuery("SELECT value FROM compass_config WHERE key = 'token'").Row(&raw); err != nil || strings.Contains(raw, "tok-123") {
		t.Errorf("the token is stored in the clear (%v)", err)
	}
	if _, ok := can["events"]; ok {
		t.Error("events are still a feature; the rules find them")
	}
	if !svc.Configured() || svc.Switch("gist") || !svc.Switch("lines") {
		t.Error("the service does not read what was saved")
	}

	ms := decode(t, srv.Get("/api/compass", member).Body.String())
	if _, ok := ms["url"]; ok || ms["configured"] != true {
		t.Errorf("a member sees %v", ms)
	}
	if sw, _ := ms["switches"].(map[string]any); sw["gist"] != false || sw["lines"] != true || len(sw) != 4 {
		t.Errorf("a member does not see which features run: %v", ms["switches"])
	}

	// Mail goes to Compass: a public address is refused, and the saved token never goes to a typed address.
	for _, u := range []string{"http://8.8.8.8:8040", "https://compass.example.com", "http://user:pw@compass.lan"} {
		if r := srv.Do(testutil.Request{Method: http.MethodPatch, URL: "/api/compass", Token: admin, Body: `{"url":"` + u + `"}`}); r.Code != http.StatusBadRequest {
			t.Errorf("address %s saved: %d", u, r.Code)
		}
	}
	tr0 := decode(t, srv.Do(testutil.Request{Method: http.MethodPost, URL: "/api/compass/test", Token: admin, Body: `{"url":"http://compass.lan:8040"}`}).Body.String())
	if tr0["ok"] != false || tr0["message"] != "Give the token Compass made for Harbour" {
		t.Errorf("a new address tested with the saved token: %v", tr0)
	}
	tr0 = decode(t, srv.Do(testutil.Request{Method: http.MethodPost, URL: "/api/compass/test", Token: admin, Body: `{"url":"https://compass.example.com","token":"x"}`}).Body.String())
	if tr0["ok"] != false || !strings.HasPrefix(tr0["message"].(string), "Compass must be on your own network") {
		t.Errorf("a public address tested: %v", tr0)
	}

	if r := srv.Do(testutil.Request{Method: http.MethodPost, URL: "/api/compass/test", Token: member}); r.Code != http.StatusForbidden {
		t.Errorf("a member tests: %d", r.Code)
	}
	tr := decode(t, srv.Do(testutil.Request{Method: http.MethodPost, URL: "/api/compass/test", Token: admin}).Body.String())
	if tr["ok"] != true || tr["version"] != "0.1.0" || len(tr["missing"].([]any)) != 1 {
		t.Errorf("test = %v", tr)
	}
	tr = decode(t, srv.Do(testutil.Request{Method: http.MethodPost, URL: "/api/compass/test", Token: admin, Body: `{"token":"wrong"}`}).Body.String())
	if tr["ok"] != false || tr["message"] != "Compass does not know this token" {
		t.Errorf("a wrong token = %v", tr)
	}

	// An empty token clears it: Compass is off again.
	srv.Do(testutil.Request{Method: http.MethodPatch, URL: "/api/compass", Token: admin, Body: `{"token":""}`})
	if svc.Configured() {
		t.Error("a cleared token still configures Compass")
	}
}

func TestManagedByYard(t *testing.T) {
	fake := compasstest.New("yard-tok")
	defer fake.Close()
	srv, svc := server(t, fake.URL, "yard-tok")
	admin := testutil.Token(t, testutil.CreateAdmin(t, srv.App, "jelle@example.com"))
	if r := srv.Do(testutil.Request{Method: http.MethodPatch, URL: "/api/compass", Token: admin, Body: `{"url":"http://elsewhere"}`}); r.Code != http.StatusConflict {
		t.Errorf("the address under Yard: %d", r.Code)
	}
	if r := srv.Do(testutil.Request{Method: http.MethodPatch, URL: "/api/compass", Token: admin, Body: `{"switches":{"lines":false}}`}); r.Code != http.StatusOK {
		t.Errorf("a switch under Yard: %d", r.Code)
	}
	st := decode(t, srv.Get("/api/compass", admin).Body.String())
	if st["managed"] != true || st["ready"] != true || st["switches"].(map[string]any)["lines"] != false {
		t.Errorf("status = %v", st)
	}
	if svc.Can(t.Context(), "lines") || !svc.Can(t.Context(), "gist") {
		t.Error("Can does not follow the switches")
	}
	if r := srv.Get("/api/compass", ""); r.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", r.Code)
	}
}

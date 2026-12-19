// @file router_auth_test.go
// @description DAV through PocketBase's real router: the Basic device password reaches the DAV server (rejectUnknownToken is left off these routes), a wrong one is the DAV 401 with its challenge, and the same header on an /api route is still PocketBase's 401.
package dav

import (
	"context"
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calstore"
	"harbour/internal/devices"
	"harbour/internal/household"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

func TestDeviceBasicAuthWorksThroughTheRouter(t *testing.T) {
	var store *calstore.Store
	var devs *devices.Service
	s := testutil.NewServer(t, func(app *tests.TestApp) {
		store = calstore.New(app)
		vis := visibility.New(app, store)
		devs = devices.New(app, func() string { return "https://home.test" })
		srv, err := New(app, store, vis, devs, Config{})
		if err != nil {
			t.Fatal(err)
		}
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			RegisterRoutes(se.Router, app, srv)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, s.App)
	rec := testutil.CreatePerson(t, s.App, testutil.Person{Name: "Jelle", Email: "jelle@harbour.test", Admin: true})
	owner := &household.Person{ID: rec.Id, Role: household.Role(rec.GetString("role")), Admin: true, Email: rec.Email()}
	c, err := devs.Create(context.Background(), owner, devices.CreateInput{Name: "Phone", Platform: "ios", Books: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureFamilySpace(context.Background()); err != nil {
		t.Fatal(err)
	}

	basic := func(user, pass string) string {
		r, _ := http.NewRequest("GET", "/", nil)
		r.SetBasicAuth(user, pass)
		return r.Header.Get("Authorization")
	}
	for _, path := range []string{"/dav/", "/.well-known/caldav"} {
		wellKnown := path != "/dav/" // answers a redirect before any sign-in
		ok := s.Do(testutil.Request{Method: "PROPFIND", URL: path, Token: basic("jelle@harbour.test", c.Password), Headers: map[string]string{"Depth": "0"}})
		if ok.Code == http.StatusUnauthorized || ok.Code >= 500 {
			t.Errorf("%s with the right device password: %d %s", path, ok.Code, ok.Body)
		}
		bad := s.Do(testutil.Request{Method: "PROPFIND", URL: path, Token: basic("jelle@harbour.test", "wrong"), Headers: map[string]string{"Depth": "0"}})
		if wellKnown {
			continue
		}
		if bad.Code != http.StatusUnauthorized || bad.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s with a wrong password: %d, challenge %q", path, bad.Code, bad.Header().Get("WWW-Authenticate"))
		}
	}
	// The exemption is the DAV routes only: a Basic header on an API route is PocketBase's 401.
	if got := s.Do(testutil.Request{Method: "GET", URL: "/api/collections/users/records", Token: basic("jelle@harbour.test", c.Password)}); got.Code != http.StatusUnauthorized {
		t.Errorf("Basic on /api: %d, want 401", got.Code)
	}
}

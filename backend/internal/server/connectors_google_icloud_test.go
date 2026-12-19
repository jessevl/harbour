// @file connectors_google_icloud_test.go
// @description Tests the Google and iCloud wiring in fake mode: Mila walks Google's consent through the stand-in page (no accounts.google.com), PKCE and all, and iCloud accepts an app password shaped xxxx-xxxx-xxxx-xxxx and refuses another shape, all against the in-process fakes with no network.
// Used by: make check (go test ./internal/server).
package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"harbour/internal/config"
	"harbour/internal/testutil"
)

func TestFakeGoogleConsentEndToEnd(t *testing.T) {
	s := newTestServer(t, config.Config{Fake: true, FakePassword: "harbour-dev-only"})
	mila := fakeSignIn(t, s, "mila")
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/connect/google", Token: mila, Body: `{"calendar": true, "contacts": "keep", "returnTo": "/onboarding"}`})
	if rec.Code != http.StatusCreated {
		t.Fatalf("start = %d %s", rec.Code, rec.Body)
	}
	flow := decode(t, rec)
	au, err := url.Parse(flow["authorizeUrl"].(string))
	if err != nil || au.Host != "" || au.Path != "/api/fake/google/authorize" {
		t.Fatalf("authorizeUrl = %v, want Harbour's stand-in page", flow["authorizeUrl"])
	}
	// The stand-in consent page answers at once with the redirect back to Harbour.
	page := s.Do(testutil.Request{Method: http.MethodGet, URL: au.Path + "?" + au.RawQuery})
	back, err := url.Parse(page.Header().Get("Location"))
	if page.Code != http.StatusSeeOther || err != nil || back.Path != "/api/connect/google/return" || back.Query().Get("code") == "" {
		t.Fatalf("consent page = %d %s", page.Code, page.Header().Get("Location"))
	}
	ret := s.Do(testutil.Request{Method: http.MethodGet, URL: back.Path + "?" + back.RawQuery})
	if ret.Code != http.StatusSeeOther || ret.Header().Get("Location") != "/onboarding?flow="+flow["id"].(string) {
		t.Fatalf("return = %d %s", ret.Code, ret.Header().Get("Location"))
	}
	got := decode(t, s.Get("/api/connect/flows/"+flow["id"].(string), mila))
	if got["state"] != "done" || got["connector"] == nil {
		t.Fatalf("flow = %v", got)
	}
	// The decline control makes the next consent end denied.
	if c := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/fake/connectors/google/decline", Token: mila}); c.Code != http.StatusNoContent {
		t.Fatalf("decline control = %d", c.Code)
	}
	flow = decode(t, s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/connect/google", Token: mila, Body: `{"calendar": true}`}))
	au, _ = url.Parse(flow["authorizeUrl"].(string))
	page = s.Do(testutil.Request{Method: http.MethodGet, URL: au.Path + "?" + au.RawQuery})
	back, _ = url.Parse(page.Header().Get("Location"))
	if !strings.Contains(back.RawQuery, "error=access_denied") {
		t.Fatalf("a declined consent went back with %q", back.RawQuery)
	}
	s.Do(testutil.Request{Method: http.MethodGet, URL: back.Path + "?" + back.RawQuery})
	if got := decode(t, s.Get("/api/connect/flows/"+flow["id"].(string), mila)); got["state"] != "denied" {
		t.Errorf("flow = %v, want denied", got)
	}
	time.Sleep(100 * time.Millisecond) // let the first check's job start before the app closes
}

func TestFakeICloudAcceptsAnAppPassword(t *testing.T) {
	s := newTestServer(t, config.Config{Fake: true, FakePassword: "harbour-dev-only"})
	mila := fakeSignIn(t, s, "mila")
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/connect/icloud", Token: mila, Body: `{"email":"mila@icloud.com","appPassword":"abcd-efgh-ijkl-mnop","calendar":true,"contacts":"keep"}`})
	if rec.Code != http.StatusCreated {
		t.Fatalf("icloud = %d %s", rec.Code, rec.Body)
	}
	if c := decode(t, rec); c["provider"] != "icloud" || c["account"] != "mila@icloud.com" {
		t.Errorf("connector = %v", c)
	}
	if rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/connect/icloud", Token: mila, Body: `{"email":"jelle@icloud.com","appPassword":"my apple password","calendar":true}`}); rec.Code != http.StatusBadRequest {
		t.Errorf("a password of another shape = %d, want 400", rec.Code)
	}
	time.Sleep(100 * time.Millisecond)
}

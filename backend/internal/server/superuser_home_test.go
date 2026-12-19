// @file superuser_home_test.go
// @description The database admin (PocketBase's superuser and /_/) answers only home, loopback and tailnet clients.
package server

import (
	"testing"

	"harbour/internal/config"
	"harbour/internal/testutil"
)

const adminMsg = "The database admin is only available from your home network."
const suPassword = "password1234"

func suSignIn(s *testutil.Server, collection, addr string) int {
	return s.Do(testutil.Request{Method: "POST", URL: "/api/collections/" + collection + "/auth-with-password",
		Body: `{"identity":"root@example.com","password":"` + suPassword + `"}`, RemoteAddr: addr}).Code
}

func TestSuperuserOnlyFromHome(t *testing.T) {
	s := newTestServer(t, config.Config{AllowAdminUI: true, TrustedProxyHeaders: []string{"X-Forwarded-For"}})
	su := newSuperuser(t, s.App)
	tok := testutil.Token(t, su)

	for _, c := range []struct {
		addr string
		want int
	}{{"203.0.113.9:1", 403}, {"[2001:db8::1]:1", 403}, {"192.168.1.9:1", 200}, {"127.0.0.1:1", 200}, {"100.101.102.103:1", 200}} {
		if got := suSignIn(s, "_superusers", c.addr); got != c.want {
			t.Errorf("superuser sign-in from %s: %d, want %d", c.addr, got, c.want)
		}
	}
	if got := suSignIn(s, "pbc_3142635823", "203.0.113.9:1"); got == 200 {
		t.Errorf("superuser sign-in by collection id from outside: %d", got)
	}
	if rec := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/_superusers/request-otp", Body: `{"email":"root@example.com"}`, RemoteAddr: "203.0.113.9:1"}); rec.Code != 403 {
		t.Errorf("superuser OTP from outside: %d", rec.Code)
	}

	pub := s.Do(testutil.Request{Method: "GET", URL: "/api/collections", Token: tok, RemoteAddr: "203.0.113.9:1"})
	if pub.Code != 403 || decode(t, pub)["message"] != adminMsg {
		t.Errorf("superuser token from outside: %d %s", pub.Code, pub.Body)
	}
	if rec := s.Do(testutil.Request{Method: "GET", URL: "/api/collections", Token: tok, RemoteAddr: "192.168.1.9:1"}); rec.Code != 200 {
		t.Errorf("superuser token at home: %d", rec.Code)
	}

	if rec := s.Do(testutil.Request{Method: "GET", URL: "/_/", RemoteAddr: "203.0.113.9:1"}); rec.Code != 403 {
		t.Errorf("/_/ from outside: %d", rec.Code)
	}
	if rec := s.Do(testutil.Request{Method: "GET", URL: "/_/", RemoteAddr: "192.168.1.9:1"}); rec.Code == 403 {
		t.Errorf("/_/ at home: %d", rec.Code)
	}

	// Normal users are unaffected from anywhere.
	user := testutil.CreateAdult(t, s.App, "jelle@example.com")
	if rec := s.Do(testutil.Request{Method: "GET", URL: "/api/health", Token: testutil.Token(t, user), RemoteAddr: "203.0.113.9:1"}); rec.Code != 200 {
		t.Errorf("user token from outside: %d", rec.Code)
	}
	if got := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password",
		Body: `{"identity":"jelle@example.com","password":"` + testutil.Password + `"}`, RemoteAddr: "203.0.113.9:1"}).Code; got != 200 {
		t.Errorf("user sign-in from outside: %d", got)
	}

	// Trusted proxy header: a public client behind the proxy is refused, a home client behind it is not.
	hdr := func(xff string) int {
		return s.Do(testutil.Request{Method: "GET", URL: "/api/collections", Token: tok, RemoteAddr: "127.0.0.1:1", Headers: map[string]string{"X-Forwarded-For": xff}}).Code
	}
	if c := hdr("203.0.113.9"); c != 403 {
		t.Errorf("superuser token via proxy, public client: %d", c)
	}
	if c := hdr("192.168.1.9"); c != 200 {
		t.Errorf("superuser token via proxy, home client: %d", c)
	}
}

func TestWithoutProxyHeadersForwardedForIsIgnored(t *testing.T) {
	s := newTestServer(t, config.Config{})
	tok := testutil.Token(t, newSuperuser(t, s.App))
	rec := s.Do(testutil.Request{Method: "GET", URL: "/api/collections", Token: tok, RemoteAddr: "203.0.113.9:1", Headers: map[string]string{"X-Forwarded-For": "192.168.1.9"}})
	if rec.Code != 403 {
		t.Errorf("forged X-Forwarded-For from a public peer: %d", rec.Code)
	}
}

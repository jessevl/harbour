// @file setupsecret_test.go
// @description The first setup of a standalone server needs the one-time secret; Yard's token flow and the environment's admin are unchanged.
package server

import (
	"strings"
	"testing"
	"time"

	"harbour/internal/config"
	"harbour/internal/household"
	"harbour/internal/testutil"
)

const setupBody = `{"household":{"name":"Home","timeZone":"UTC"},"admin":{"name":"Jo","email":"jo@example.com","password":"a-long-password"},"people":[]}`

func postSetup(s *testutil.Server, secret, addr string) int {
	h := map[string]string{}
	if secret != "" {
		h[household.SetupTokenHeader] = secret
	}
	return s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody, Headers: h, RemoteAddr: addr}).Code
}

func TestSetupNeedsTheGeneratedSecret(t *testing.T) {
	s := newTestServer(t, config.Config{SetupSecret: "s3cret-s3cret", SetupSecretExpires: farFuture()})
	if got := postSetup(s, "", ""); got != 401 {
		t.Fatalf("no secret: %d, want 401", got)
	}
	if got := postSetup(s, "wrong", ""); got != 401 {
		t.Fatalf("wrong secret: %d, want 401", got)
	}
	// The secret never shows in the unauthenticated answers.
	for _, url := range []string{"/api/setup", "/api/config"} {
		if body := s.Get(url, "").Body.String(); strings.Contains(body, "s3cret") {
			t.Fatalf("%s leaks the secret: %s", url, body)
		}
	}
	if got := postSetup(s, "s3cret-s3cret", ""); got != 200 {
		t.Fatalf("right secret: %d, want 200", got)
	}
	if got := postSetup(s, "s3cret-s3cret", ""); got != 409 {
		t.Fatalf("second setup: %d, want 409", got)
	}
}

func TestSetupSecretWrongGuessesAreRateLimited(t *testing.T) {
	s := newTestServer(t, config.Config{SetupSecret: "s3cret-s3cret", SetupSecretExpires: farFuture()})
	for i := 0; i < 5; i++ {
		postSetup(s, "guess", "")
	}
	if got := postSetup(s, "s3cret-s3cret", ""); got != 429 {
		t.Fatalf("after five wrong guesses: %d, want 429", got)
	}
}

func TestSetupSecretIsGeneratedAtStart(t *testing.T) {
	// No secret preset, no token, no environment admin: the server makes its own, so a bare POST is refused.
	s := newTestServer(t, config.Config{})
	if got := postSetup(s, "", ""); got != 401 {
		t.Fatalf("bare setup on a fresh server: %d, want 401", got)
	}
}

func TestSetupSecretExpires(t *testing.T) {
	s := newTestServer(t, config.Config{SetupSecret: "s3cret-s3cret", SetupSecretExpires: pastTime()})
	if got := postSetup(s, "s3cret-s3cret", ""); got != 401 {
		t.Fatalf("expired secret: %d, want 401", got)
	}
}

func TestSetupTokenFlowUnchanged(t *testing.T) {
	tok := strings.Repeat("ab", 32)
	s := newTestServer(t, config.Config{SetupToken: tok})
	if got := postSetup(s, "", ""); got != 401 {
		t.Fatalf("token set, none sent: %d", got)
	}
	if got := postSetup(s, tok, ""); got != 200 {
		t.Fatalf("token set, right token: %d", got)
	}
}

func TestEnvAdminNeedsNoSecret(t *testing.T) {
	s := newTestServer(t, config.Config{AdminEmail: "root@example.com", AdminPassword: "a-long-password-1"})
	if got := s.Get("/api/setup", "").Body.String(); !strings.Contains(got, "false") {
		t.Fatalf("the environment admin makes the household: %s", got)
	}
}

func farFuture() time.Time { return time.Now().Add(time.Hour) }
func pastTime() time.Time  { return time.Now().Add(-time.Hour) }

// @file claim_test.go
// @description Tests of the setup claim: no token changes nothing, a token gates the ordinary setup, the claim is constant-time guarded, rate limited, spent once, and its link is hashed, single-use and expires after an hour.
// Used by: go test.
package household_test

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/household"
	"harbour/internal/testutil"
)

const claimToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

const claimBody = `{"household":{"name":"The Verbeeks","timeZone":"Europe/Amsterdam"},"admin":{"name":"Jelle","email":"jelle@example.com"},"publicUrl":"https://harbour.local"}`

func claimServer(t *testing.T, token string) *testutil.Server {
	t.Helper()
	return testutil.NewServer(t, func(app *tests.TestApp) {
		household.RegisterHooks(app)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			household.RegisterRoutes(se.Router, household.Options{SetupToken: token})
			return se.Next()
		})
	})
}

func postClaim(s *testutil.Server, token, body string) *httptest.ResponseRecorder {
	h := map[string]string{}
	if token != "" {
		h[household.SetupTokenHeader] = token
	}
	return s.Do(testutil.Request{Method: "POST", URL: "/api/setup/claim", Body: body, Headers: h})
}

func TestClaimWithoutTokenChangesNothing(t *testing.T) {
	s := claimServer(t, "")
	wantStatus(t, postClaim(s, claimToken, claimBody), http.StatusNotFound)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody}), http.StatusOK)
}

func TestSetupRefusesWithoutTheTokenUntilClaimed(t *testing.T) {
	s := claimServer(t, claimToken)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody}), http.StatusUnauthorized)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody, Headers: map[string]string{household.SetupTokenHeader: "wrong"}}), http.StatusUnauthorized)
	if need, _ := household.NeedsSetup(s.App); !need {
		t.Fatal("a refused setup created a household")
	}
	wantStatus(t, postClaim(s, claimToken, claimBody), http.StatusOK)
	// Spent: the ordinary setup is the usual 409, with or without the token.
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody}), http.StatusConflict)
}

func TestClaimErrors(t *testing.T) {
	s := claimServer(t, claimToken)
	wantStatus(t, postClaim(s, "", claimBody), http.StatusUnauthorized)
	wantStatus(t, postClaim(s, strings.Repeat("a", 64), claimBody), http.StatusUnauthorized)
	wantStatus(t, postClaim(s, claimToken, `not json`), http.StatusBadRequest)
	wantStatus(t, postClaim(s, claimToken, `{"household":{"name":"","timeZone":"Europe/Amsterdam"},"admin":{"name":"J","email":"j@example.com"},"publicUrl":"https://h.local"}`), http.StatusBadRequest)
	wantStatus(t, postClaim(s, claimToken, strings.Replace(claimBody, "Europe/Amsterdam", "Mars/Base", 1)), http.StatusBadRequest)
	wantStatus(t, postClaim(s, claimToken, strings.Replace(claimBody, "jelle@example.com", "nope", 1)), http.StatusBadRequest)
	wantStatus(t, postClaim(s, claimToken, strings.Replace(claimBody, "https://harbour.local", "javascript:x", 1)), http.StatusBadRequest)
	wantStatus(t, postClaim(s, claimToken, `{"x":"`+strings.Repeat("a", 5000)+`"}`), http.StatusBadRequest)
	if need, _ := household.NeedsSetup(s.App); !need {
		t.Fatal("a failed claim spent the token")
	}
	wantStatus(t, postClaim(s, claimToken, claimBody), http.StatusOK)
}

func TestClaimRefreshesBeforeAcceptance(t *testing.T) {
	s := claimServer(t, claimToken)
	rec := postClaim(s, claimToken, claimBody)
	wantStatus(t, rec, http.StatusOK)
	_, first := claimURLToken(t, rec)
	rec = postClaim(s, claimToken, claimBody)
	wantStatus(t, rec, http.StatusOK)
	_, second := claimURLToken(t, rec)
	if first == second {
		t.Fatal("the refresh answered with the same link")
	}
	people, err := household.People(s.App)
	if err != nil || len(people) != 1 {
		t.Fatalf("people = %d, %v", len(people), err)
	}
	invs, err := s.App.FindAllRecords("invitations")
	if err != nil || len(invs) != 1 || invs[0].GetString("tokenHash") != household.HashToken(second) {
		t.Fatalf("invitations = %d, %v; want only the fresh link, hashed", len(invs), err)
	}
	// An expired link is refreshed too: the claim is open until a password is set.
	invs[0].Set("expiresAt", time.Now().Add(-time.Minute))
	if err := s.App.Save(invs[0]); err != nil {
		t.Fatal(err)
	}
	rec = postClaim(s, claimToken, claimBody)
	wantStatus(t, rec, http.StatusOK)
	_, third := claimURLToken(t, rec)
	wantStatus(t, s.Get("/api/claim/"+third, ""), http.StatusOK)
	// The ordinary setup stays closed while the claim is open.
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody}), http.StatusConflict)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody, Headers: map[string]string{household.SetupTokenHeader: claimToken}}), http.StatusConflict)
}

func TestClaimRefreshRefusesTheOldLink(t *testing.T) {
	s := claimServer(t, claimToken)
	_, first := claimURLToken(t, postClaim(s, claimToken, claimBody))
	_, second := claimURLToken(t, postClaim(s, claimToken, claimBody))
	wantStatus(t, s.Get("/api/claim/"+first, ""), http.StatusNotFound)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + first + "/accept", Body: `{"password":"correct horse battery"}`}), http.StatusNotFound)
	wantStatus(t, s.Get("/api/claim/"+second, ""), http.StatusOK)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + second + "/accept", Body: `{"password":"correct horse battery"}`}), http.StatusOK)
}

func TestClaimIsSpentOnceTheAdminSetAPassword(t *testing.T) {
	s := claimServer(t, claimToken)
	_, token := claimURLToken(t, postClaim(s, claimToken, claimBody))
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: `{"password":"correct horse battery"}`}), http.StatusOK)
	wantStatus(t, postClaim(s, claimToken, claimBody), http.StatusConflict)
	wantStatus(t, postClaim(s, claimToken, strings.Replace(claimBody, "Jelle", "Other", 1)), http.StatusConflict)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody}), http.StatusConflict)
	people, err := household.People(s.App)
	if err != nil || len(people) != 1 {
		t.Fatalf("people = %d, %v", len(people), err)
	}
}

func TestClaimRefreshWithAnotherBodyIs409(t *testing.T) {
	s := claimServer(t, claimToken)
	_, first := claimURLToken(t, postClaim(s, claimToken, claimBody))
	for _, other := range []string{
		strings.Replace(claimBody, "The Verbeeks", "Someone Else", 1),
		strings.Replace(claimBody, "Europe/Amsterdam", "UTC", 1),
		strings.Replace(claimBody, "Jelle", "Other", 1),
		strings.Replace(claimBody, "jelle@example.com", "other@example.com", 1),
	} {
		wantStatus(t, postClaim(s, claimToken, other), http.StatusConflict)
	}
	// Nothing changed: the first link still works.
	wantStatus(t, s.Get("/api/claim/"+first, ""), http.StatusOK)
}

func TestClaimLogsNoTokens(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	s := claimServer(t, claimToken)
	_, first := claimURLToken(t, postClaim(s, claimToken, claimBody))
	_, second := claimURLToken(t, postClaim(s, claimToken, claimBody))
	wantStatus(t, postClaim(s, claimToken, strings.Replace(claimBody, "Jelle", "Other", 1)), http.StatusConflict)
	logged := buf.String()
	for _, secret := range []string{claimToken, first, second} {
		if strings.Contains(logged, secret) {
			t.Fatalf("a secret reached the logs: %q", secret)
		}
	}
}

func TestClaimRateLimit(t *testing.T) {
	s := claimServer(t, claimToken)
	for i := 0; i < 5; i++ {
		wantStatus(t, postClaim(s, "wrong", claimBody), http.StatusUnauthorized)
	}
	wantStatus(t, postClaim(s, "wrong", claimBody), http.StatusTooManyRequests)
	wantStatus(t, postClaim(s, claimToken, claimBody), http.StatusTooManyRequests)
}

func claimURLToken(t *testing.T, rec *httptest.ResponseRecorder) (url, token string) {
	t.Helper()
	out := decode(t, rec)
	url, _ = out["url"].(string)
	const prefix = "https://harbour.local/claim/"
	if !strings.HasPrefix(url, prefix) {
		t.Fatalf("url = %q", url)
	}
	if _, err := time.Parse(time.RFC3339, out["expiresAt"].(string)); err != nil {
		t.Fatalf("expiresAt: %v", err)
	}
	return url, strings.TrimPrefix(url, prefix)
}

func TestClaimLinkIsHashedSingleUseAndSignsIn(t *testing.T) {
	s := claimServer(t, claimToken)
	rec := postClaim(s, claimToken, claimBody)
	wantStatus(t, rec, http.StatusOK)
	_, token := claimURLToken(t, rec)

	invs, err := s.App.FindAllRecords("invitations")
	if err != nil || len(invs) != 1 {
		t.Fatalf("invitations = %d, %v", len(invs), err)
	}
	if got := invs[0].GetString("tokenHash"); got == token || got != household.HashToken(token) {
		t.Fatalf("the link is not stored as its hash: %q", got)
	}
	if left := time.Until(invs[0].GetDateTime("expiresAt").Time()); left > household.ClaimLifetime || left < 59*time.Minute {
		t.Fatalf("link lasts %s, want an hour", left)
	}

	shown := decode(t, s.Get("/api/claim/"+token, ""))
	if shown["person"].(map[string]any)["email"] != "jelle@example.com" || shown["household"].(map[string]any)["name"] != "The Verbeeks" {
		t.Fatalf("claim page data = %v", shown)
	}
	// The ordinary invitation accept refuses it: the person already has an address.
	rec = s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/" + token + "/accept", Body: `{"email":"x@example.com","password":"correct horse battery"}`})
	if rec.Code == http.StatusOK {
		t.Fatal("an invitation accept took a claim link")
	}
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: `{"password":"short"}`}), http.StatusBadRequest)
	rec = s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: `{"password":"correct horse battery"}`})
	wantStatus(t, rec, http.StatusOK)
	if decode(t, rec)["token"] == "" {
		t.Fatal("no sign-in token")
	}
	// One use.
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: `{"password":"another long password"}`}), http.StatusNotFound)
	wantStatus(t, s.Get("/api/claim/"+token, ""), http.StatusNotFound)
	// The chosen password works for the usual sign-in.
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password", Body: `{"identity":"jelle@example.com","password":"correct horse battery"}`}), http.StatusOK)
}

func TestClaimLinkExpiresAfterAnHour(t *testing.T) {
	s := claimServer(t, claimToken)
	rec := postClaim(s, claimToken, claimBody)
	wantStatus(t, rec, http.StatusOK)
	_, token := claimURLToken(t, rec)
	invs, err := s.App.FindAllRecords("invitations")
	if err != nil || len(invs) != 1 {
		t.Fatalf("invitations = %d, %v", len(invs), err)
	}
	invs[0].Set("expiresAt", time.Now().Add(-time.Minute))
	if err := s.App.Save(invs[0]); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, s.Get("/api/claim/"+token, ""), http.StatusNotFound)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: `{"password":"correct horse battery"}`}), http.StatusNotFound)
}

func managedClaimServer(t *testing.T) *testutil.Server {
	t.Helper()
	return testutil.NewServer(t, func(app *tests.TestApp) {
		household.RegisterHooks(app)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			household.RegisterRoutes(se.Router, household.Options{SetupToken: claimToken, Managed: true})
			return se.Next()
		})
	})
}

// Under Yard the claim link sets no password: GET says managed, accept signs in without one (a password sent is ignored,
// never set) and spends the link; standalone still needs a password.
func TestManagedClaimAcceptsWithoutAPasswordAndIgnoresOneSent(t *testing.T) {
	for name, body := range map[string]string{"no password": `{}`, "password sent": `{"password":"correct horse battery"}`} {
		t.Run(name, func(t *testing.T) {
			s := managedClaimServer(t)
			_, token := claimURLToken(t, postClaim(s, claimToken, claimBody))
			if decode(t, s.Get("/api/claim/"+token, ""))["managed"] != true {
				t.Fatal("claim GET does not say managed")
			}
			rec := s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: body})
			wantStatus(t, rec, http.StatusOK)
			if decode(t, rec)["token"] == "" {
				t.Fatal("no sign-in token")
			}
			wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: body}), http.StatusNotFound)
			wantStatus(t, postClaim(s, claimToken, claimBody), http.StatusConflict)
			u, err := s.App.FindAuthRecordByEmail("users", "jelle@example.com")
			if err != nil || u.ValidatePassword("correct horse battery") {
				t.Fatalf("the sent password was set (err %v)", err)
			}
		})
	}
}

func TestStandaloneClaimStillNeedsAPassword(t *testing.T) {
	s := claimServer(t, claimToken)
	_, token := claimURLToken(t, postClaim(s, claimToken, claimBody))
	if decode(t, s.Get("/api/claim/"+token, ""))["managed"] != false {
		t.Fatal("standalone claim GET says managed")
	}
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: `{}`}), http.StatusBadRequest)
}

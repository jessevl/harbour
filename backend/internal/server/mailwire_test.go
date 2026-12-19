// @file mailwire_test.go
// @description Tests the mail wiring of the server: with HARBOUR_FAKE=1 the seed's accounts exist (Jelle's and the Home mailbox), Mila's can be discovered and added with the fake password, and a restart adds nothing; without it the real adapters run behind netguard, which refuses a loopback mail server unless an admin allows it with `lan`.
package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"harbour/internal/config"
	"harbour/internal/mailsrc/imap/imapfake"
	"harbour/internal/mailsrc/smtp/smtpfake"
	"harbour/internal/testutil"
)

func signIn(t *testing.T, s *testutil.Server, email, password string) string {
	t.Helper()
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password", Body: `{"identity":"` + email + `","password":"` + password + `"}`})
	if rec.Code != http.StatusOK {
		t.Fatalf("sign-in as %s: %d %s", email, rec.Code, rec.Body)
	}
	return decode(t, rec)["token"].(string)
}

func jsonCall(s *testutil.Server, method, url, token, body string) (int, map[string]any, string) {
	rec := s.Do(testutil.Request{Method: method, URL: url, Token: token, Body: body})
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Body.String()
}

func TestFakeMailAccountsAreSeeded(t *testing.T) {
	const pw = "harbour-dev-only"
	s := newTestServer(t, config.Config{Fake: true, FakePassword: pw})
	jelle, mila := signIn(t, s, "jelle@harbour.test", pw), signIn(t, s, "mila@harbour.test", pw)

	list := func(token string) []any {
		rec := s.Get("/api/mail/accounts", token)
		var l []any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &l) != nil {
			t.Fatalf("list: %d %s", rec.Code, rec.Body)
		}
		return l
	}
	if l := list(jelle); len(l) != 2 || l[0].(map[string]any)["address"] != "jelle@harbour.test" || l[0].(map[string]any)["home"] != false ||
		l[1].(map[string]any)["address"] != "home@harbour.test" || l[1].(map[string]any)["home"] != true {
		t.Errorf("jelle's accounts = %v", l)
	}
	if l := list(mila); len(l) != 1 || l[0].(map[string]any)["address"] != "home@harbour.test" {
		t.Errorf("mila's accounts = %v, want only the Home mailbox", l)
	}

	// Mila's address is discovered without the network and her mailbox accepts the fake password only.
	code, found, _ := jsonCall(s, "POST", "/api/mail/discover", mila, `{"address":"mila@harbour.test"}`)
	if code != 200 || found["protocol"] != "imap" || found["username"] != "mila@harbour.test" {
		t.Fatalf("discover = %d %v", code, found)
	}
	code, out, _ := jsonCall(s, "POST", "/api/mail/accounts", mila, `{"address":"mila@harbour.test","password":"wrong"}`)
	if data, _ := out["data"].(map[string]any); code != 422 || data["step"] != "imap" || data["reason"] != "auth" {
		t.Errorf("wrong password = %d %v", code, out)
	}
	code, out, _ = jsonCall(s, "POST", "/api/mail/accounts", mila, `{"address":"mila@harbour.test","password":"`+pw+`"}`)
	if code != http.StatusCreated || out["state"] != "indexing" {
		t.Fatalf("add mila's mailbox = %d %v", code, out)
	}
	// An unknown address cannot be discovered in fake mode.
	if code, _, _ := jsonCall(s, "POST", "/api/mail/discover", mila, `{"address":"someone@example.org"}`); code != http.StatusNotFound {
		t.Errorf("unknown domain = %d, want 404", code)
	}
	// A restart adds nothing.
	s.Restart(t)
	if n, _ := s.App.CountRecords("mail_accounts"); n != 3 {
		t.Errorf("%d accounts after a restart, want 3 (Jelle, Home, Mila)", n)
	}
}

func TestRealAdaptersRunBehindNetguard(t *testing.T) {
	imapSrv := imapfake.New(t, "jelle@mail.example", "pw")
	smtpSrv := smtpfake.New(t, "jelle@mail.example", "pw")
	s := newTestServer(t, config.Config{})
	admin := testutil.CreateAdmin(t, s.App, "admin@example.com")
	testutil.CreateHousehold(t, s.App)
	token := testutil.Token(t, admin)
	body := func(lan bool, sec string) string {
		b, _ := json.Marshal(map[string]any{
			"address": "jelle@mail.example", "password": "pw", "protocol": "imap", "lan": lan,
			"imap": map[string]any{"host": "127.0.0.1", "port": imapSrv.Port, "security": sec},
			"smtp": map[string]any{"host": "127.0.0.1", "port": smtpSrv.Port, "security": sec},
		})
		return string(b)
	}
	// A loopback server is refused, even for an admin, until `lan` allows it.
	code, out, _ := jsonCall(s, "POST", "/api/mail/accounts", token, body(false, "starttls"))
	if data, _ := out["data"].(map[string]any); code != 422 || data["step"] != "imap" || data["reason"] != "connect" || !strings.Contains(data["detail"].(string), "local network") {
		t.Fatalf("loopback without lan = %d %v", code, out)
	}
	if n, _ := s.App.CountRecords("mail_accounts"); n != 0 {
		t.Fatal("an account was saved although the sign-in failed")
	}
	code, out, raw := jsonCall(s, "POST", "/api/mail/accounts", token, body(true, "none"))
	if code != http.StatusCreated || out["lan"] != true {
		t.Fatalf("loopback with lan = %d %s", code, raw)
	}
	if strings.Contains(raw, `"pw"`) {
		t.Errorf("the answer carries the password: %s", raw)
	}
}

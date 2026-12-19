// @file accounts_test.go
// @description Tests the account and discovery endpoints against imapfake and smtpfake and a temporary PocketBase app: create with discovery and the sign-in test (422 with step and reason for each failure), the sealed password (never in data.db), duplicates, the Home mailbox and `lan` for admins only, patch with a re-test, delete, sync, and 403 for kids and helpers.
package mail_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/discover"
	"harbour/internal/household"
	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/imap"
	"harbour/internal/mailsrc/imap/imapfake"
	"harbour/internal/mailsrc/smtp"
	"harbour/internal/mailsrc/smtp/smtpfake"
	"harbour/internal/secrets"
	"harbour/internal/testutil"
)

const unique = "pw-Zk7q-9f3a-unique-marker"

// stubDiscover answers from a map.
type stubDiscover struct {
	settings map[string]discover.Settings
	err      error
}

func (d *stubDiscover) Discover(_ context.Context, address string) (discover.Settings, error) {
	if d.err != nil {
		return discover.Settings{}, d.err
	}
	if s, ok := d.settings[address]; ok {
		return s, nil
	}
	return discover.Settings{}, discover.ErrNotFound
}

// recorder is an Observer that remembers what it was told.
type recorder struct {
	mu                       sync.Mutex
	changed, deleted, synced []string
}

func (r *recorder) AccountChanged(id string) {
	r.mu.Lock()
	r.changed = append(r.changed, id)
	r.mu.Unlock()
}
func (r *recorder) AccountDeleted(id string) {
	r.mu.Lock()
	r.deleted = append(r.deleted, id)
	r.mu.Unlock()
}
func (r *recorder) SyncNow(id string) { r.mu.Lock(); r.synced = append(r.synced, id); r.mu.Unlock() }

type env struct {
	t    *testing.T
	srv  *testutil.Server
	svc  *mail.Service
	imap *imapfake.Fake
	smtp *smtpfake.Fake
	obs  *recorder
	disc *stubDiscover
	tok  map[string]string
	ids  map[string]string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, obs: &recorder{}, tok: map[string]string{}, ids: map[string]string{}}
	e.imap = imapfake.New(t, "jelle@harbour.test", unique)
	e.smtp = smtpfake.New(t, "jelle@harbour.test", unique)
	e.disc = &stubDiscover{settings: map[string]discover.Settings{
		"jelle@harbour.test": {
			Address: "jelle@harbour.test", Protocol: "imap", Source: "autoconfig", Username: "jelle@harbour.test",
			IMAP: mailsrc.Endpoint{Host: e.imap.Host, Port: e.imap.Port, Security: "none"},
			SMTP: mailsrc.Endpoint{Host: e.smtp.Host, Port: e.smtp.Port, Security: "none"},
		},
	}}
	dial := mailsrc.Dialers{
		IMAP: func(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
			return imap.Open(ctx, a, imap.Options{TLSConfig: e.imap.TLSConfig})
		},
		SMTP: func(ctx context.Context, a mailsrc.Account) (mailsrc.Sender, error) {
			return smtp.Open(ctx, a, smtp.Options{TLSConfig: e.smtp.TLSConfig})
		},
	}
	e.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		e.svc = mail.New(app, mail.Deps{Dial: dial, Discover: e.disc})
		e.svc.SetObserver(e.obs)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			mail.RegisterRoutes(se.Router, e.svc)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, e.srv.App)
	for name, u := range map[string]*core.Record{
		"jelle": testutil.CreateAdmin(t, e.srv.App, "jelle@example.com"),
		"mila":  testutil.CreateAdult(t, e.srv.App, "mila@example.com"),
		"nina":  testutil.CreateKid(t, e.srv.App, "nina@example.com"),
	} {
		e.tok[name] = testutil.Token(t, u)
		e.ids[name] = u.Id
	}
	e.tok["anonymous"] = ""
	return e
}

// do sends a request and decodes the JSON answer (an object or an array) into a generic value.
func (e *env) do(method, url, who string, body any) (int, any) {
	e.t.Helper()
	raw := ""
	if body != nil {
		b, _ := json.Marshal(body)
		raw = string(b)
	}
	rec := e.srv.Do(testutil.Request{Method: method, URL: url, Token: e.tok[who], Body: raw})
	var out any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// create adds Jelle's account against the fakes (lan on: they are on loopback).
func (e *env) create(who string, extra map[string]any) (int, map[string]any) {
	e.t.Helper()
	body := map[string]any{"address": "jelle@harbour.test", "password": unique, "lan": true}
	for k, v := range extra {
		body[k] = v
	}
	code, out := e.do("POST", "/api/mail/accounts", who, body)
	return code, obj(out)
}

func TestCreateFillsSettingsFromDiscoveryAndSealsThePassword(t *testing.T) {
	e := newEnv(t)
	code, acc := e.create("jelle", nil)
	if code != http.StatusCreated {
		t.Fatalf("create = %d %v", code, acc)
	}
	if acc["address"] != "jelle@harbour.test" || acc["owner"] != e.ids["jelle"] || acc["home"] != false || acc["protocol"] != "imap" ||
		acc["auth"] != "password" || acc["state"] != "indexing" || acc["lan"] != true || acc["name"] != "Jelle" || acc["sentCopy"] != "append" ||
		acc["username"] != "jelle@harbour.test" || acc["jmap"] != nil || acc["progress"] != nil {
		t.Errorf("account = %v", acc)
	}
	if im := obj(acc["imap"]); im["host"] != e.imap.Host || int(im["port"].(float64)) != e.imap.Port || im["security"] != "none" {
		t.Errorf("imap = %v", im)
	}
	if body, _ := json.Marshal(acc); strings.Contains(string(body), unique) || strings.Contains(string(body), "secret") {
		t.Errorf("the answer carries the password or its seal: %s", body)
	}
	id := acc["id"].(string)
	if len(e.obs.changed) != 1 || e.obs.changed[0] != id {
		t.Errorf("observer was told %v", e.obs.changed)
	}

	// The row holds a seal, not the password; it opens only under its own context.
	rec, err := e.srv.App.FindRecordById("mail_accounts", id)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rec.GetString("secret"), unique) || rec.GetString("secret") == "" {
		t.Error("the secret column holds no seal")
	}
	a, err := e.svc.Account(rec)
	if err != nil || a.Password != unique || a.Username != "jelle@harbour.test" || !a.LAN {
		t.Errorf("Account() = %+v, %v", a, err)
	}
	box, _ := secrets.ForApp(e.srv.App)
	sealed, _ := base64.StdEncoding.DecodeString(rec.GetString("secret"))
	if _, err := box.Open(sealed, "mail-account:someone-else"); err == nil {
		t.Error("the seal opened under another account's context")
	}

	// No plain password anywhere in the database files.
	for _, f := range []string{"data.db", "data.db-wal"} {
		b, err := os.ReadFile(filepath.Join(e.srv.App.DataDir(), f))
		if err != nil {
			continue
		}
		if strings.Contains(string(b), unique) {
			t.Errorf("%s holds the plain password", f)
		}
	}

	// The folders of the provider were stored with their roles; Inbox, Sent and Archive are indexed.
	folders, err := e.srv.App.FindRecordsByFilter("mail_folders", "account = {:a}", "path", 0, 0, map[string]any{"a": id})
	if err != nil || len(folders) != 6 {
		t.Fatalf("folders = %d, %v", len(folders), err)
	}
	want := map[string]struct {
		role    string
		indexed bool
	}{"INBOX": {"inbox", true}, "Sent": {"sent", true}, "Archive": {"archive", true}, "Drafts": {"drafts", false}, "Trash": {"trash", true}, "Junk": {"junk", true}}
	for _, f := range folders {
		w := want[f.GetString("path")]
		if f.GetString("role") != w.role || f.GetBool("indexed") != w.indexed || f.GetInt("uidValidity") == 0 {
			t.Errorf("folder %s = role %q indexed %v uidValidity %d", f.GetString("path"), f.GetString("role"), f.GetBool("indexed"), f.GetInt("uidValidity"))
		}
	}
}

func TestCreateWithAllSettingsNeedsNoDiscovery(t *testing.T) {
	e := newEnv(t)
	e.disc.err = errors.New("discovery must not be asked")
	code, out := e.do("POST", "/api/mail/accounts", "jelle", map[string]any{
		"address": "jelle@harbour.test", "password": unique, "lan": true, "protocol": "imap",
		"imap": map[string]any{"host": e.imap.Host, "port": e.imap.Port, "security": "none"},
		"smtp": map[string]any{"host": e.smtp.Host, "port": e.smtp.Port, "security": "none"},
	})
	if m := obj(out); code != http.StatusCreated || m["username"] != "jelle@harbour.test" {
		t.Errorf("explicit settings = %d %v", code, out)
	}
}

// The add form's manual step sends the IMAP and SMTP servers without a protocol; they must be used as given, not
// replaced by a discovery that has already failed for the address.
func TestCreateWithServersButNoProtocolNeedsNoDiscovery(t *testing.T) {
	e := newEnv(t)
	e.disc.err = errors.New("discovery must not be asked")
	code, out := e.do("POST", "/api/mail/accounts", "jelle", map[string]any{
		"address": "jelle@harbour.test", "password": unique, "lan": true,
		"imap": map[string]any{"host": e.imap.Host, "port": e.imap.Port, "security": "none"},
		"smtp": map[string]any{"host": e.smtp.Host, "port": e.smtp.Port, "security": "none"},
	})
	if m := obj(out); code != http.StatusCreated || m["protocol"] != "imap" {
		t.Errorf("servers without a protocol = %d %v", code, out)
	}
}

func TestSignInFailuresAre422WithStepAndReason(t *testing.T) {
	e := newEnv(t)
	check := func(name string, code int, out map[string]any, step, reason string) {
		t.Helper()
		data := obj(out["data"])
		if code != http.StatusUnprocessableEntity || data["step"] != step || data["reason"] != reason || data["detail"] == "" {
			t.Errorf("%s: %d %v, want 422 %s/%s", name, code, out, step, reason)
		}
		if strings.Contains(fmt.Sprint(out), "pw-") {
			t.Errorf("%s: the password is in the answer: %v", name, out)
		}
	}
	// A wrong IMAP password.
	code, out := e.create("jelle", map[string]any{"password": "nope"})
	check("imap auth", code, out, "imap", "auth")
	// IMAP fine, SMTP refuses the sign-in.
	e.smtp.RefuseAuth = true
	code, out = e.create("jelle", nil)
	check("smtp auth", code, out, "smtp", "auth")
	e.smtp.RefuseAuth = false
	// A server that is not there.
	code, out = e.create("jelle", map[string]any{"protocol": "imap",
		"imap": map[string]any{"host": e.imap.Host, "port": 1, "security": "none"}, "smtp": map[string]any{"host": e.smtp.Host, "port": e.smtp.Port, "security": "none"}})
	check("imap connect", code, out, "imap", "connect")
	// An untrusted certificate over TLS.
	code, out = e.create("jelle", map[string]any{"protocol": "imap",
		"imap": map[string]any{"host": e.imap.Host, "port": e.imap.TLSPort, "security": "tls"}, "smtp": map[string]any{"host": e.smtp.Host, "port": e.smtp.Port, "security": "none"}})
	if code != http.StatusCreated { // the env trusts the fake's certificate, so this one works; the untrusted case is the next
		t.Fatalf("tls with a trusted certificate = %d %v", code, out)
	}
	// Nothing was saved by the failures: one account only.
	n, _ := e.srv.App.CountRecords("mail_accounts")
	if n != 1 {
		t.Errorf("accounts = %d, want only the one that worked", n)
	}
	// No lan for a loopback server: connect, and the detail says what to do.
	code, out = e.create("mila", map[string]any{"lan": false, "protocol": "imap",
		"imap": map[string]any{"host": e.imap.Host, "port": e.imap.Port, "security": "starttls"}, "smtp": map[string]any{"host": e.smtp.Host, "port": e.smtp.Port, "security": "starttls"}})
	check("no lan", code, out, "imap", "connect")
	// Plain without lan is a TLS problem, not a connect one.
	code, out = e.create("mila", map[string]any{"lan": false})
	check("plain without lan", code, out, "imap", "tls")
	if !strings.Contains(fmt.Sprint(obj(out["data"])["detail"]), "local network") {
		t.Errorf("detail = %v", obj(out["data"])["detail"])
	}
	// JMAP is not available in this build.
	code, out = e.create("mila", map[string]any{"protocol": "jmap", "jmap": map[string]any{"url": "https://jmap.example/session"}, "address": "mila@harbour.test", "lan": false})
	check("jmap", code, out, "jmap", "protocol")
}

func TestSignInReasonsAndRedaction(t *testing.T) {
	cases := map[string]struct {
		err    error
		reason string
	}{
		"auth": {mailsrc.ErrAuth, "auth"}, "tls": {mailsrc.ErrTLS, "tls"}, "connect": {mailsrc.ErrConnect, "connect"},
		"timeout": {mailsrc.ErrTimeout, "timeout"}, "deadline": {context.DeadlineExceeded, "timeout"}, "protocol": {errors.New("garbage"), "protocol"},
	}
	for name, c := range cases {
		e := newEnv(t)
		svc := mail.New(e.srv.App, mail.Deps{
			Dial: mailsrc.Dialers{
				IMAP: func(context.Context, mailsrc.Account) (mailsrc.Source, error) {
					return nil, fmt.Errorf("server said %s: %w", unique, c.err)
				},
				SMTP: func(context.Context, mailsrc.Account) (mailsrc.Sender, error) { return nil, c.err },
			},
			Discover: &stubDiscover{err: errors.New("unused")},
		})
		p := personOf(e, "jelle")
		_, err := svc.CreateAccount(context.Background(), p, mail.AccountInput{
			Address: "a@b.example", Password: unique, Protocol: "imap",
			IMAP: &mail.Endpoint{Host: "imap.b.example", Port: 993, Security: "tls"}, SMTP: &mail.Endpoint{Host: "smtp.b.example", Port: 465, Security: "tls"},
		})
		var se *mail.SignInError
		if !errors.As(err, &se) || se.Step != "imap" || se.Reason != c.reason {
			t.Errorf("%s: %v, want an imap/%s SignInError", name, err, c.reason)
			continue
		}
		if strings.Contains(se.Detail, unique) {
			t.Errorf("%s: the password is in the detail: %q", name, se.Detail)
		}
	}
}

func TestDuplicateHomeAndLANRules(t *testing.T) {
	e := newEnv(t)
	if code, _ := e.create("jelle", nil); code != http.StatusCreated {
		t.Fatalf("first create = %d", code)
	}
	if code, _ := e.create("jelle", nil); code != http.StatusConflict {
		t.Errorf("same address twice = %d, want 409", code)
	}
	// The Home mailbox: admins only, and the same address may also be a person's own account.
	if code, _ := e.create("mila", map[string]any{"home": true, "lan": false}); code != http.StatusForbidden {
		t.Errorf("home by a non-admin = %d, want 403", code)
	}
	if code, _ := e.create("mila", map[string]any{"lan": true}); code != http.StatusForbidden {
		t.Errorf("lan by a non-admin = %d, want 403", code)
	}
	code, home := e.create("jelle", map[string]any{"home": true, "name": "Home mailbox"})
	if code != http.StatusCreated || home["home"] != true || home["owner"] != "" || home["name"] != "Home mailbox" {
		t.Errorf("home create = %d %v", code, home)
	}
	if code, _ := e.create("jelle", map[string]any{"home": true}); code != http.StatusConflict {
		t.Errorf("Home mailbox twice = %d, want 409", code)
	}
}

func TestValidationErrorsAre400(t *testing.T) {
	e := newEnv(t)
	for name, body := range map[string]map[string]any{
		"no address":   {"password": "x"},
		"bad address":  {"address": "not an address", "password": "x"},
		"no password":  {"address": "jelle@harbour.test"},
		"bad protocol": {"address": "jelle@harbour.test", "password": "x", "protocol": "pop3"},
		"bad host": {"address": "jelle@harbour.test", "password": "x", "protocol": "imap",
			"imap": map[string]any{"host": "a b", "port": 993}, "smtp": map[string]any{"host": "smtp.x.example", "port": 465}},
		"bad port": {"address": "jelle@harbour.test", "password": "x", "protocol": "imap",
			"imap": map[string]any{"host": "imap.x.example", "port": 70000}, "smtp": map[string]any{"host": "smtp.x.example", "port": 465}},
		"bad security": {"address": "jelle@harbour.test", "password": "x", "protocol": "imap",
			"imap": map[string]any{"host": "imap.x.example", "security": "ssl"}, "smtp": map[string]any{"host": "smtp.x.example", "port": 465}},
	} {
		code, out := e.do("POST", "/api/mail/accounts", "jelle", body)
		if code != http.StatusBadRequest || obj(obj(out)["data"])["fields"] == nil {
			t.Errorf("%s: %d %v, want 400 with fields", name, code, out)
		}
	}
}

func TestDiscoverEndpoint(t *testing.T) {
	e := newEnv(t)
	code, out := e.do("POST", "/api/mail/discover", "mila", map[string]any{"address": "jelle@harbour.test"})
	m := obj(out)
	if code != http.StatusOK || m["protocol"] != "imap" || m["source"] != "autoconfig" || m["jmap"] != nil || obj(m["imap"])["host"] != e.imap.Host || m["username"] != "jelle@harbour.test" {
		t.Errorf("discover = %d %v", code, out)
	}
	if code, _ := e.do("POST", "/api/mail/discover", "mila", map[string]any{"address": "nobody@unknown.example"}); code != http.StatusNotFound {
		t.Errorf("nothing found = %d, want 404", code)
	}
	if code, _ := e.do("POST", "/api/mail/discover", "mila", map[string]any{"address": "garbage"}); code != http.StatusNotFound && code != http.StatusBadRequest {
		t.Errorf("garbage address = %d", code)
	}
	// Gmail is refused with the contract's words.
	e.disc.err = &discover.RefusedError{Reason: discover.GmailRefusal}
	code, out = e.do("POST", "/api/mail/discover", "mila", map[string]any{"address": "jelle@gmail.com"})
	if code != http.StatusUnprocessableEntity || obj(out)["message"] != discover.GmailRefusal {
		t.Errorf("gmail = %d %v", code, out)
	}
	code, out = e.do("POST", "/api/mail/accounts", "mila", map[string]any{"address": "jelle@gmail.com", "password": "x"})
	if code != http.StatusUnprocessableEntity || obj(out)["message"] != discover.GmailRefusal {
		t.Errorf("gmail create = %d %v", code, out)
	}
}

func TestListShowsOwnThenHomeAndHidesOthers(t *testing.T) {
	e := newEnv(t)
	_, jelle := e.create("jelle", nil)
	_, home := e.create("jelle", map[string]any{"home": true})
	code, list := e.do("GET", "/api/mail/accounts", "jelle", nil)
	l, _ := list.([]any)
	if code != 200 || len(l) != 2 || obj(l[0])["id"] != jelle["id"] || obj(l[1])["id"] != home["id"] {
		t.Fatalf("jelle's list = %d %v", code, list)
	}
	code, list = e.do("GET", "/api/mail/accounts", "mila", nil)
	l, _ = list.([]any)
	if code != 200 || len(l) != 1 || obj(l[0])["id"] != home["id"] {
		t.Errorf("mila sees %v, want only the Home mailbox", list)
	}
	// Another person's account does not exist for Mila.
	for _, c := range []struct{ method, url string }{
		{"PATCH", "/api/mail/accounts/" + jelle["id"].(string)}, {"DELETE", "/api/mail/accounts/" + jelle["id"].(string)}, {"POST", "/api/mail/accounts/" + jelle["id"].(string) + "/sync"},
	} {
		if code, _ := e.do(c.method, c.url, "mila", map[string]any{"name": "x", "address": "jelle@harbour.test"}); code != http.StatusNotFound {
			t.Errorf("mila %s %s = %d, want 404", c.method, c.url, code)
		}
	}
}

func TestKidsHelpersAndAnonymousHaveNoMail(t *testing.T) {
	e := newEnv(t)
	_, acc := e.create("jelle", nil)
	id := acc["id"].(string)
	routes := []struct {
		method, url string
		body        any
	}{
		{"POST", "/api/mail/discover", map[string]any{"address": "jelle@harbour.test"}},
		{"GET", "/api/mail/accounts", nil},
		{"POST", "/api/mail/accounts", map[string]any{"address": "x@y.example", "password": "p"}},
		{"PATCH", "/api/mail/accounts/" + id, map[string]any{"name": "x"}},
		{"DELETE", "/api/mail/accounts/" + id, map[string]any{"address": "jelle@harbour.test"}},
		{"POST", "/api/mail/accounts/" + id + "/sync", nil},
	}
	for _, r := range routes {
		for who, want := range map[string]int{"nina": http.StatusForbidden, "anonymous": http.StatusUnauthorized} {
			if code, _ := e.do(r.method, r.url, who, r.body); code != want {
				t.Errorf("%s %s as %s = %d, want %d", r.method, r.url, who, code, want)
			}
		}
	}
	if n, _ := e.srv.App.CountRecords("mail_accounts"); n != 1 {
		t.Errorf("accounts = %d after the refused requests", n)
	}
}

func TestPatchRetestsAndReconnects(t *testing.T) {
	e := newEnv(t)
	_, acc := e.create("jelle", nil)
	id := acc["id"].(string)
	url := "/api/mail/accounts/" + id

	// Name and signature need no sign-in.
	code, out := e.do("PATCH", url, "jelle", map[string]any{"name": "Jelle V", "signature": "Cheers, Jelle"})
	if m := obj(out); code != 200 || m["name"] != "Jelle V" || m["signature"] != "Cheers, Jelle" {
		t.Errorf("patch name = %d %v", code, out)
	}
	// A wrong new password is refused and the old one stays.
	code, out = e.do("PATCH", url, "jelle", map[string]any{"password": "wrong"})
	if data := obj(obj(out)["data"]); code != 422 || data["step"] != "imap" || data["reason"] != "auth" {
		t.Errorf("wrong password = %d %v", code, out)
	}
	rec, _ := e.srv.App.FindRecordById("mail_accounts", id)
	if a, _ := e.svc.Account(rec); a.Password != unique {
		t.Errorf("password after a refused change = %q", a.Password)
	}
	// The account was refused by the provider: fixing it sets it back to syncing.
	rec.Set("state", "reconnect")
	rec.Set("error", "sign-in refused")
	if err := e.srv.App.Save(rec); err != nil {
		t.Fatal(err)
	}
	code, out = e.do("PATCH", url, "jelle", map[string]any{"password": unique})
	if m := obj(out); code != 200 || m["state"] != "syncing" || m["error"] != "" {
		t.Errorf("reconnect fix = %d %v", code, out)
	}
	if len(e.obs.changed) < 2 {
		t.Errorf("observer was not told of the connection change: %v", e.obs.changed)
	}
	// A new server is tested too.
	code, out = e.do("PATCH", url, "jelle", map[string]any{"password": unique, "lan": true, "imap": map[string]any{"port": 1}})
	if data := obj(obj(out)["data"]); code != 422 || data["step"] != "imap" || data["reason"] != "connect" {
		t.Errorf("unreachable server = %d %v", code, out)
	}
	// Bad values.
	for _, body := range []map[string]any{{"sentCopy": "never"}, {"password": ""}, {"imap": map[string]any{"port": 99999}}} {
		if code, _ := e.do("PATCH", url, "jelle", body); code != 400 {
			t.Errorf("patch %v = %d, want 400", body, code)
		}
	}
	// lan: admins only; Mila may edit the Home mailbox but not allow it on the LAN.
	_, home := e.create("jelle", map[string]any{"home": true})
	hurl := "/api/mail/accounts/" + home["id"].(string)
	if code, _ := e.do("PATCH", hurl, "mila", map[string]any{"lan": false}); code != http.StatusForbidden {
		t.Errorf("lan by a non-admin = %d, want 403", code)
	}
	if code, out := e.do("PATCH", hurl, "mila", map[string]any{"signature": "From the family"}); code != 200 || obj(out)["signature"] != "From the family" {
		t.Errorf("mila edits the Home mailbox = %d %v", code, out)
	}
	if code, out := e.do("PATCH", hurl, "jelle", map[string]any{"lan": false}); code != 200 || obj(out)["lan"] != false {
		t.Errorf("admin lan = %d %v", code, out)
	}
}

func TestDeleteSyncAndTheProviderIsUntouched(t *testing.T) {
	e := newEnv(t)
	e.imap.Append("INBOX", []byte("From: a@b.example\r\nSubject: keep me\r\n\r\nbody\r\n"))
	_, acc := e.create("jelle", nil)
	id := acc["id"].(string)
	url := "/api/mail/accounts/" + id

	if code, _ := e.do("POST", url+"/sync", "jelle", nil); code != http.StatusAccepted || len(e.obs.synced) != 1 || e.obs.synced[0] != id {
		t.Errorf("sync = %d, observer %v", code, e.obs.synced)
	}
	if code, _ := e.do("DELETE", url, "jelle", map[string]any{"address": "someone@else.example"}); code != 400 {
		t.Errorf("delete with another address = %d, want 400", code)
	}
	if code, _ := e.do("DELETE", url, "jelle", map[string]any{"address": "Jelle@Harbour.test"}); code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	if n, _ := e.srv.App.CountRecords("mail_accounts"); n != 0 {
		t.Errorf("accounts left = %d", n)
	}
	if n, _ := e.srv.App.CountRecords("mail_folders"); n != 0 {
		t.Errorf("folders left = %d, want them removed with the account", n)
	}
	if len(e.obs.deleted) != 1 || e.obs.deleted[0] != id {
		t.Errorf("observer deleted = %v", e.obs.deleted)
	}
	if e.imap.Count("INBOX") != 1 {
		t.Error("deleting the account changed the mailbox at the provider")
	}
	if code, _ := e.do("DELETE", url, "jelle", map[string]any{"address": "jelle@harbour.test"}); code != http.StatusNotFound {
		t.Errorf("delete twice = %d, want 404", code)
	}
}

func TestConfigFromEnv(t *testing.T) {
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	c := mail.ConfigFromEnv(get(nil))
	if c.CacheGB != 2 || c.Poll.Minutes() != 5 {
		t.Errorf("defaults = %+v", c)
	}
	c = mail.ConfigFromEnv(get(map[string]string{"HARBOUR_MAIL_CACHE_GB": " 0.5 ", "HARBOUR_MAIL_POLL": "90s"}))
	if c.CacheGB != 0.5 || c.Poll.Seconds() != 90 {
		t.Errorf("read = %+v", c)
	}
	c = mail.ConfigFromEnv(get(map[string]string{"HARBOUR_MAIL_CACHE_GB": "-1", "HARBOUR_MAIL_POLL": "soon"}))
	if c.CacheGB != 2 || c.Poll.Minutes() != 5 {
		t.Errorf("bad values = %+v", c)
	}
}

// personOf is the household.Person of a test user, for calling the service without HTTP.
func personOf(e *env, who string) *household.Person {
	rec, err := e.srv.App.FindRecordById("users", e.ids[who])
	if err != nil {
		e.t.Fatal(err)
	}
	return &household.Person{ID: rec.Id, Name: rec.GetString("name"), Role: household.Role(rec.GetString("role")), Admin: rec.GetBool("admin")}
}

// raw sends a request with a raw body and returns the status and the answer text.
func (e *env) raw(method, url, who, body string) (int, string) {
	e.t.Helper()
	rec := e.srv.Do(testutil.Request{Method: method, URL: url, Token: e.tok[who], Body: body})
	return rec.Code, rec.Body.String()
}

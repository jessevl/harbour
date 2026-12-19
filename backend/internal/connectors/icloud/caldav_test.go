// @file caldav_test.go
// @description Tests the generic CalDAV provider and the app-password mail account: a server given by address, a server found by discover through SRV and through /.well-known, a refused password, an address with no server, and iCloud Mail created with the same app password, followed by Disconnect.
// Used by: go test.
package icloud_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"harbour/internal/connectors/fakes"
)

func caldavBody(email, extra string) string {
	return `{"email":"` + email + `","password":"s3cret-pass","calendar":true,"contacts":"keep"` + extra + `}`
}

func (e *env) connectCalDAV(who, body string) (int, map[string]any) {
	e.t.Helper()
	rec := e.do("POST", "/api/connect/caldav", who, body)
	if rec.Code != http.StatusCreated {
		return rec.Code, nil
	}
	return rec.Code, e.json(rec)
}

func TestCalDAVWithAServerAddress(t *testing.T) {
	e := newEnv(t)
	code, out := e.connectCalDAV("mila", caldavBody("mila@family.example", `,"server":"https://dav.fake.harbour.test/"`))
	if code != http.StatusCreated {
		t.Fatalf("connect = %d", code)
	}
	id := str(out["id"])
	if out["provider"] != "caldav" || out["label"] != "dav.fake.harbour.test" {
		t.Errorf("connector = %v", out)
	}
	home := e.collection(id, "Home")
	e.eventually(10*1e9, "the events", func() bool { return e.objects(home) == 2 })
	fk := e.set.CalDAV
	fk.Set(fk.Path("Home"), "e1.ics", fakes.DAVEvent("fake-e1@dav", "Dentist (generic)", "20261110T110000Z"))
	e.sync(id)
	if got := e.text(home, e.hrefOf(home, "e1.ics")); !strings.Contains(got, "Dentist (generic)") {
		t.Errorf("the edit did not show:\n%s", got)
	}
	// A relative home set (the generic server's) resolves against the server.
	if count(fk.Requests(), "PROPFIND", "dav.fake.harbour.test/12345678/calendars/") == 0 {
		t.Errorf("requests = %v", fk.Requests())
	}
}

func TestCalDAVFoundByDiscoverThroughSRVAndWellKnown(t *testing.T) {
	e := newEnv(t)
	// SRV: _caldavs._tcp.srv.example points at dav.fake.harbour.test.
	if code, out := e.connectCalDAV("mila", caldavBody("mila@srv.example", "")); code != http.StatusCreated || out["provider"] != "caldav" {
		t.Fatalf("through SRV = %d %v", code, out)
	}
	// The address itself: https://dav.fake.harbour.test/.well-known/caldav.
	if code, out := e.connectCalDAV("jelle", caldavBody("jelle@dav.fake.harbour.test", "")); code != http.StatusCreated || out["provider"] != "caldav" {
		t.Fatalf("through well-known = %d %v", code, out)
	}
}

func TestCalDAVRefusals(t *testing.T) {
	e := newEnv(t)
	if code, _ := e.connectCalDAV("mila", caldavBody("mila@nothing.example", "")); code != http.StatusUnprocessableEntity {
		t.Errorf("an address with no server = %d, want 422", code)
	}
	e.set.CalDAV.Password("right-pass")
	if code, _ := e.connectCalDAV("mila", caldavBody("mila@family.example", `,"server":"https://dav.fake.harbour.test/"`)); code != http.StatusUnprocessableEntity {
		t.Errorf("a wrong password = %d, want 422", code)
	}
	if code, _ := e.connectCalDAV("mila", caldavBody("mila@family.example", `,"server":"http://dav.fake.harbour.test/"`)); code != http.StatusBadRequest {
		t.Errorf("a server that is not https = %d, want 400", code)
	}
}

func TestICloudMailAccountWithTheAppPasswordAndDisconnect(t *testing.T) {
	e := newEnv(t)
	rec := e.do("POST", "/api/connect/icloud", "jelle", `{"email":"`+icloudMail+`","appPassword":"`+appPassword+`","calendar":true,"mail":true}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("connect = %d %s", rec.Code, rec.Body.String())
	}
	out := e.json(rec)
	if out["error"] != "" {
		t.Fatalf("flow error %v", out["error"])
	}
	id := str(out["id"])
	var acc, auth string
	if err := e.srv.App.DB().NewQuery("SELECT id, auth FROM mail_accounts WHERE connector = {:c}").Bind(map[string]any{"c": id}).Row(&acc, &auth); err != nil {
		t.Fatalf("no mail account follows the connector: %v", err)
	}
	if auth != "password" {
		t.Errorf("auth = %q", auth)
	}
	if got := e.json(e.do("GET", "/api/connectors/"+id, "jelle", "")); got["mailAccount"] != acc {
		t.Errorf("mailAccount = %v, want %s", got["mailAccount"], acc)
	}
	if strings.Contains(e.do("GET", "/api/connectors", "jelle", "").Body.String(), appPassword) {
		t.Error("the app password is in an answer")
	}
	// Let the account finish its first indexing, so its worker does not write its state after Disconnect has.
	e.eventually(15*time.Second, "the mail account to settle", func() bool {
		var st string
		_ = e.srv.App.DB().NewQuery("SELECT state FROM mail_accounts WHERE id = {:i}").Bind(map[string]any{"i": acc}).Row(&st)
		return st != "indexing" && st != ""
	})
	del := e.do("DELETE", "/api/connectors/"+id, "jelle", `{"keep":false}`)
	if del.Code != http.StatusOK || !strings.Contains(del.Body.String(), "forget-only") {
		t.Errorf("disconnect = %d %s", del.Code, del.Body.String())
	}
	var state string
	_ = e.srv.App.DB().NewQuery("SELECT state FROM mail_accounts WHERE id = {:i}").Bind(map[string]any{"i": acc}).Row(&state)
	if state != "disconnected" {
		t.Errorf("mail account state = %q after Disconnect", state)
	}
}

// "Also add my iCloud mail" unticked: the connector is made, the mail account is not.
func TestICloudWithoutTheMailBoxMakesNoMailAccount(t *testing.T) {
	e := newEnv(t)
	rec := e.do("POST", "/api/connect/icloud", "jelle", `{"email":"`+icloudMail+`","appPassword":"`+appPassword+`","calendar":true,"mail":false}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("connect = %d %s", rec.Code, rec.Body.String())
	}
	out := e.json(rec)
	if out["error"] != "" {
		t.Fatalf("flow error %v", out["error"])
	}
	var n int
	if err := e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_accounts").Row(&n); err != nil || n != 0 {
		t.Fatalf("%d mail accounts after connecting without mail (%v)", n, err)
	}
	if got := e.json(e.do("GET", "/api/connectors/"+str(out["id"]), "jelle", "")); got["mailAccount"] != "" {
		t.Errorf("mailAccount = %v", got["mailAccount"])
	}
	if perms, _ := out["permissions"].(map[string]any); perms["mail"] != false || perms["calendar"] == "none" {
		t.Errorf("permissions = %v", out["permissions"])
	}
}

// `lan` is the admin's: a non-admin who sends it is refused, an admin's sign-in is made (the fakes' network has no private-address rule to cross).
func TestCalDAVLANIsAnAdminAllowance(t *testing.T) {
	e := newEnv(t)
	if code, _ := e.connectCalDAV("mila", caldavBody("mila@family.example", `,"server":"https://dav.fake.harbour.test/","lan":true`)); code != http.StatusForbidden {
		t.Fatalf("a non-admin's lan = %d, want 403", code)
	}
	if code, _ := e.connectCalDAV("jelle", caldavBody("jelle@family.example", `,"server":"https://dav.fake.harbour.test/","lan":true`)); code != http.StatusCreated {
		t.Fatalf("an admin's lan = %d", code)
	}
}

// Reconnecting with a new app password gives the mail account the new password too.
func TestReconnectChangesTheMailAccountsPassword(t *testing.T) {
	e := newEnv(t)
	body := `{"email":"` + icloudMail + `","appPassword":"` + appPassword + `","calendar":true,"mail":true}`
	if rec := e.do("POST", "/api/connect/icloud", "jelle", body); rec.Code != http.StatusCreated {
		t.Fatalf("connect = %d %s", rec.Code, rec.Body.String())
	}
	var before string
	q := e.srv.App.DB().NewQuery("SELECT secret FROM mail_accounts LIMIT 1")
	if err := q.Row(&before); err != nil {
		t.Fatal(err)
	}
	// The fakes accept the same password again; the sealed secret is written anew (a fresh nonce), so it changes.
	rec := e.do("POST", "/api/connect/icloud", "jelle", body)
	if out := e.json(rec); out["error"] != "" {
		t.Fatalf("reconnect error %v", out["error"])
	}
	var after string
	if err := q.Row(&after); err != nil {
		t.Fatal(err)
	}
	if after == before {
		t.Error("the mail account's secret was not written again")
	}
}

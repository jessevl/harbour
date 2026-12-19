// @file lifecycle_test.go
// @description Tests of a Microsoft connector's life: a revoked token makes the connector `revoked` with its words and Reconnect in the buoy's list and the mail account `reconnect`; a new sign-in to the same account fixes both without a second connector; Disconnect says where to finish ("forget-only"), ends the mail account and removes the copies; and no token appears in the connector's JSON or the history.
// Used by: go test.
package msgraph_test

import (
	"bytes"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

const calendarAndMail = `{"calendar": true, "mail": true}`

func (e *env) mailAccount(connector string) string {
	e.t.Helper()
	var id string
	e.eventually(10*time.Second, "the mail account", func() bool {
		_ = e.srv.App.DB().NewQuery("SELECT id FROM mail_accounts WHERE connector = {:c}").Bind(map[string]any{"c": connector}).Row(&id)
		return id != ""
	})
	return id
}

func (e *env) mailState(id, want string) {
	e.t.Helper()
	e.eventually(20*time.Second, "mail account "+want, func() bool { return e.record("mail_accounts", id).GetString("state") == want })
}

func TestRevokedTokenNeedsASignInAndANewOneFixesBoth(t *testing.T) {
	e := newEnv(t)
	cid := e.signIn("mila", calendarAndMail)
	acc := e.mailAccount(cid)
	e.mailState(acc, "ok")
	e.eventually(20*time.Second, "the first check", func() bool { return e.record("connectors", cid).GetString("state") == "ok" })

	e.ms.Revoke()
	if _, err := e.reg.Sync(ctx, cid); err == nil {
		t.Fatal("a revoked token must fail the check")
	}
	rec := e.record("connectors", cid)
	if rec.GetString("state") != "revoked" || rec.GetString("stateWords") != "Outlook needs you to sign in again" {
		t.Fatalf("connector %s / %q", rec.GetString("state"), rec.GetString("stateWords"))
	}
	e.mailState(acc, "reconnect")

	// The buoy's list says what to do.
	var found bool
	for _, s := range e.json(e.do("GET", "/api/sources/status", "mila", ""))["sources"].([]any) {
		m := s.(map[string]any)
		if m["kind"] == "connector" && m["state"] == "revoked" && m["action"] == "reconnect" && m["words"] == "Outlook needs you to sign in again" {
			found = true
		}
	}
	if !found {
		t.Errorf("sources = %s", e.do("GET", "/api/sources/status", "mila", "").Body.String())
	}
	if _, err := e.reg.AccessToken(ctx, cid, "outlook"); err == nil {
		t.Error("a revoked connector must not hand out a token")
	}

	// Signing in again to the same account reuses the connector and brings mail back.
	again := e.signIn("mila", calendarAndMail)
	if again != cid {
		t.Fatalf("reconnect made connector %s, want %s", again, cid)
	}
	e.eventually(20*time.Second, "ok again", func() bool { return e.record("connectors", cid).GetString("state") == "ok" })
	e.mailState(acc, "ok")
	var n int
	_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM connectors").Row(&n)
	var accounts int
	_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_accounts").Row(&accounts)
	if n != 1 || accounts != 1 {
		t.Errorf("%d connectors and %d mail accounts after Reconnect", n, accounts)
	}
	if _, err := e.reg.Sync(ctx, cid); err != nil {
		t.Errorf("sync after Reconnect: %v", err)
	}
}

func TestDisconnectEndsMailAndForgetsTheGrant(t *testing.T) {
	e := newEnv(t)
	cid := e.signIn("mila", calendarAndMail)
	acc := e.mailAccount(cid)
	cal := e.collection(cid, "calendar")
	e.mailState(acc, "ok")
	e.eventually(20*time.Second, "the copy", func() bool { return e.objects(cal) > 0 })

	rec := e.do("DELETE", "/api/connectors/"+cid, "mila", `{"keep": false}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"revoke":"forget-only"`) {
		t.Fatalf("DELETE = %d %s", rec.Code, rec.Body.String())
	}
	e.mailState(acc, "disconnected")
	var n int
	_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM connectors WHERE id = {:c}").Bind(map[string]any{"c": cid}).Row(&n)
	if n != 0 || e.objects(cal) != 0 {
		t.Errorf("connector rows %d, copied objects %d", n, e.objects(cal))
	}
}

func TestNoTokenLeavesTheServer(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	e := newEnv(t)
	cid := e.signIn("mila", calendarAndMail)
	e.collection(cid, "calendar")
	e.eventually(20*time.Second, "ok", func() bool { return e.record("connectors", cid).GetString("state") == "ok" })
	for _, path := range []string{"/api/connectors", "/api/connectors/" + cid, "/api/connectors/" + cid + "/history", "/api/sources/status", "/api/connect/flows/" + e.start("mila", `{"calendar": true}`)} {
		body := e.do("GET", path, "mila", "").Body.String()
		if strings.Contains(body, "fakems") || strings.Contains(body, "refresh") {
			t.Errorf("%s leaked a token: %s", path, body)
		}
	}
	e.ms.Revoke()
	_, _ = e.reg.Sync(ctx, cid)
	var rows []struct {
		Payload string `db:"payload"`
		Err     string `db:"error"`
	}
	_ = e.srv.App.DB().NewQuery("SELECT COALESCE(payload, '') AS payload, COALESCE(error, '') AS error FROM jobs").All(&rows)
	for _, r := range rows {
		if strings.Contains(r.Payload+r.Err, "fakems") {
			t.Errorf("a job row holds a token: %+v", r)
		}
	}
	var hist string
	_ = e.srv.App.DB().NewQuery("SELECT group_concat(error || note, ' ') FROM connector_log").Row(&hist)
	if strings.Contains(hist+logs.String(), "fakems") {
		t.Errorf("a token reached the history or the logs: %s %s", hist, logs.String())
	}
}

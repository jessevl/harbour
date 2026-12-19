// @file signin_test.go
// @description Tests of the Microsoft sign-in against the fake: the three set-ups in one go (mail account with XOAUTH2, calendar copy, contacts move with the provider untouched), IMAP sign-in and SMTP send with a token the fake issued, the device code outcomes (pending twice, slow_down, declined, expired, expired by time, stopped), the refusals (no client ID, nothing chosen, bad fields, kids, helpers, anonymous) and that no secret reaches the flow or the logs.
// Used by: go test.
package msgraph_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"harbour/internal/mailsrc/smtp"
)

const everything = `{"calendar": true, "contacts": "move", "mail": true, "returnTo": "/onboarding"}`

func TestSignInSetsUpMailCalendarAndContacts(t *testing.T) {
	e := newEnv(t)
	id := e.start("mila", everything)
	f := e.flow("mila", id)
	if f["state"] != "pending" || str(f["userCode"]) == "" || str(f["verificationUri"]) != "https://microsoft.com/devicelogin" || f["connector"] != nil {
		t.Fatalf("started flow = %v", f)
	}
	flow := e.record("connect_flows", id)
	if s := flow.GetString("secret"); s == "" || strings.Contains(s, "fakems-device") {
		t.Errorf("the device code must be sealed, got %q", s)
	}
	f = e.waitFlow("mila", id, "done")
	if str(f["error"]) != "" {
		t.Fatalf("flow error = %v", f["error"])
	}
	if polls := e.ms.DevicePolls(); polls != 3 {
		t.Errorf("polls = %d, want 3 (pending twice, then approved)", polls)
	}
	cid := str(f["connector"])
	conn := e.record("connectors", cid)
	if conn.GetString("provider") != "microsoft" || conn.GetString("account") != "mila@outlook.com" || conn.GetString("user") != e.people["mila"].Id || conn.GetString("label") != "Outlook.com" {
		t.Fatalf("connector = %v", conn.FieldsData())
	}
	if raw := conn.GetString("tokens"); raw == "" || strings.Contains(raw, "fakems") {
		t.Errorf("tokens must be sealed, got %q", raw)
	}

	// Calendar: a copy of the account's events, the series with its exception as one object.
	cal := e.collection(cid, "calendar")
	events, _ := e.ms.Counts()
	e.eventually(20*time.Second, "the calendar copy", func() bool { return e.objects(cal) == events-1 })

	// Contacts: moved into Only mine, and the provider's copy never written to.
	book, err := e.store.CollectionBySlug(ctx, e.people["mila"].Id, "addressbook", "contacts")
	if err != nil {
		t.Fatal(err)
	}
	e.eventually(30*time.Second, "the contacts move", func() bool {
		return e.objects(book.ID) == 312 && strings.Contains(e.record("connectors", cid).GetString("permissions"), `"contacts":"none"`)
	})
	if w := e.ms.Writes(); len(w) != 0 {
		t.Fatalf("the move wrote %d times to Outlook: %v", len(w), w[0])
	}

	// Mail: an XOAUTH2 account of the connector that signed in with a token the fake issued.
	var accID string
	e.eventually(10*time.Second, "the mail account", func() bool {
		_ = e.srv.App.DB().NewQuery("SELECT id FROM mail_accounts WHERE connector = {:c}").Bind(map[string]any{"c": cid}).Row(&accID)
		return accID != ""
	})
	acc := e.record("mail_accounts", accID)
	if acc.GetString("auth") != "xoauth2" || acc.GetString("address") != "mila@outlook.com" || acc.GetString("secret") != "" || acc.GetString("sentCopy") != "auto" {
		t.Errorf("mail account = %v", acc.FieldsData())
	}
	e.eventually(20*time.Second, "the mail account to be ok", func() bool { return e.record("mail_accounts", accID).GetString("state") == "ok" })

	// Send through SMTP with the token, as the outbox would.
	account, err := e.mail.Account(e.record("mail_accounts", accID))
	if err != nil {
		t.Fatal(err)
	}
	snd, err := smtp.Open(ctx, account, smtp.Options{TLSConfig: e.smtp.TLSConfig})
	if err != nil {
		t.Fatalf("SMTP sign-in with a token: %v", err)
	}
	defer snd.Close()
	if err := snd.Send(ctx, "mila@outlook.com", []string{"jelle@example.org"}, []byte("From: mila@outlook.com\r\nTo: jelle@example.org\r\nSubject: Hi\r\n\r\nHello\r\n")); err != nil {
		t.Fatal(err)
	}
	if m := e.smtp.Messages(); len(m) != 1 || m[0].From != "mila@outlook.com" {
		t.Errorf("delivered = %v", m)
	}
	// A token the fake did not issue signs in nowhere.
	account.Token = func(_ context.Context) (string, error) { return "forged", nil }
	if _, err := smtp.Open(ctx, account, smtp.Options{TLSConfig: e.smtp.TLSConfig}); err == nil {
		t.Error("a forged token signed in")
	}
}

func TestDeviceCodeOutcomes(t *testing.T) {
	e := newEnv(t)
	cal := `{"calendar": true}`

	// slow_down makes the next poll interval five seconds longer.
	e.ms.PendingPolls = -1
	id := e.start("mila", cal)
	e.ms.SlowDown()
	e.eventually(10*time.Second, "slow_down", func() bool { return e.record("connect_flows", id).GetInt("interval") == 6 })
	e.ms.Approve()
	e.waitFlow("mila", id, "done")

	e.ms.PendingPolls = -1
	id = e.start("mila", cal)
	e.ms.Decline()
	if f := e.waitFlow("mila", id, "denied"); f["connector"] != nil {
		t.Errorf("a declined sign-in made a connector: %v", f)
	}
	id = e.start("mila", cal)
	e.ms.Expire()
	e.waitFlow("mila", id, "expired")
	if s := e.record("connect_flows", id).GetString("secret"); s != "" {
		t.Errorf("an ended flow keeps no device code, got %q", s)
	}

	// The 15 minutes pass without Microsoft saying so.
	id = e.start("mila", cal)
	flow := e.record("connect_flows", id)
	flow.Set("expiresAt", msNow().Add(-time.Minute).UTC().Format("2006-01-02 15:04:05.000Z"))
	if err := e.srv.App.Save(flow); err != nil {
		t.Fatal(err)
	}
	e.waitFlow("mila", id, "expired")

	// DELETE stops a pending flow, and nobody else can follow it.
	id = e.start("mila", cal)
	if rec := e.do("GET", "/api/connect/flows/"+id, "jelle", ""); rec.Code != http.StatusNotFound {
		t.Errorf("another person following the flow = %d", rec.Code)
	}
	if rec := e.do("DELETE", "/api/connect/flows/"+id, "mila", ""); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE flow = %d", rec.Code)
	}
	e.eventually(5*time.Second, "the stopped flow", func() bool { return e.flow("mila", id)["state"] == "failed" })
	e.ms.PendingPolls = 2
}

func TestStartRefusals(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct {
		who, body string
		want      int
	}{
		{"mila", `{}`, 400},
		{"mila", `{"contacts": "none"}`, 400},
		{"mila", `{"calendar": true, "contacts": "sync"}`, 400},
		{"mila", `{"calendar": true, "returnTo": "https://evil.example/"}`, 400},
		{"mila", `{"calendar": true, "returnTo": "//evil.example/"}`, 400},
		{"nina", `{"calendar": true}`, 403},
		{"", `{"calendar": true}`, 401},
	} {
		if rec := e.do("POST", "/api/connect/microsoft", c.who, c.body); rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d: %s", c.who, c.body, rec.Code, c.want, rec.Body.String())
		}
	}
	if err := e.reg.SetApp("microsoft", "", nil, ""); err != nil {
		t.Fatal(err)
	}
	rec := e.do("POST", "/api/connect/microsoft", "mila", `{"calendar": true}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Ask your admin to add Microsoft under Connectors") {
		t.Errorf("without a client ID = %d %s", rec.Code, rec.Body.String())
	}
}

func TestMicrosoftBeingDownIsAFlowStartError(t *testing.T) {
	e := newEnv(t)
	e.ms.Down(true)
	if rec := e.do("POST", "/api/connect/microsoft", "mila", `{"calendar": true}`); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("start while Microsoft is down = %d", rec.Code)
	}
}

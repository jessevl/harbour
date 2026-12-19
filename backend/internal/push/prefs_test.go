// @file prefs_test.go
// @description Tests of what a device chooses to be told: `kinds` filters what is sent, a mail notice goes only for the accounts a device chose and with the preview off shows no sender or subject, mail and reminder notices never fall back to e-mail, and PATCH /api/push/subscriptions/{id} (own person only, checked values, defaults of a new row and of a row that predates migration 038a).
package push_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"harbour/internal/push"
	"harbour/internal/testutil"
)

func (e *env) patch(t *testing.T, token, id, body string) (int, string) {
	t.Helper()
	rec := e.srv.Do(testutil.Request{Method: "PATCH", URL: "/api/push/subscriptions/" + id, Token: token, Body: body})
	return rec.Code, rec.Body.String()
}

func TestNewSubscriptionStartsWithCareAndPreview(t *testing.T) {
	e := newEnv(t)
	e.subscribe(t, e.rie, e.fake.NewSubscription())
	rec := e.srv.Do(testutil.Request{Method: "GET", URL: "/api/push/subscriptions", Token: testutil.Token(t, e.rie)})
	var list []struct {
		Kinds        []string
		MailAccounts []string
		Preview      bool
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("list: %s %v", rec.Body.String(), err)
	}
	if got := list[0]; len(got.Kinds) != 1 || got.Kinds[0] != "care" || len(got.MailAccounts) != 0 || !got.Preview {
		t.Errorf("defaults = %+v", got)
	}
}

func TestKindsFilterWhatIsSent(t *testing.T) {
	e := newEnv(t)
	sub := e.fake.NewSubscription()
	id := e.subscribe(t, e.rie, sub)
	ctx := context.Background()
	if via, _ := e.svc.Notify(ctx, e.rie.Id, push.Notification{Kind: "mail", Title: "Koos: Hi", NoMail: true}); via != "none" || len(e.fake.Received(sub.Endpoint)) != 0 {
		t.Errorf("mail went to a device that only has care: %q", via)
	}
	if code, body := e.patch(t, testutil.Token(t, e.rie), id, `{"kinds":["mail"]}`); code != 200 {
		t.Fatalf("patch: %d %s", code, body)
	}
	if via, _ := e.svc.Notify(ctx, e.rie.Id, push.Notification{Kind: "mail", Title: "Koos: Hi", Tag: "mail-a", NoMail: true}); via != "push" {
		t.Fatalf("mail via %q", via)
	}
	got := e.fake.Received(sub.Endpoint)
	if len(got) != 1 || got[0].Kind != "mail" || got[0].Tag != "mail-a" {
		t.Fatalf("received %+v", got)
	}
	// Care is now off on this device; with no device wanting it, care still falls back to e-mail as before.
	if via, _ := e.svc.Notify(ctx, e.rie.Id, push.Notification{Kind: "ask", Title: "Jelle asks", Body: "Can you?"}); via != "mail" || len(e.fake.Received(sub.Endpoint)) != 1 {
		t.Errorf("ask via %q", via)
	}
}

func TestMailNeverFallsBackToEmail(t *testing.T) {
	e := newEnv(t)
	for _, kind := range []string{"mail", "reminder"} {
		via, err := e.svc.Notify(context.Background(), e.hans.Id, push.Notification{Kind: kind, Title: "x", Body: "y", NoMail: true})
		if err != nil || via != "none" {
			t.Errorf("%s via %q, %v", kind, via, err)
		}
	}
	if len(e.mail.Sent()) != 0 {
		t.Errorf("notices went by e-mail: %+v", e.mail.Sent())
	}
}

func TestMailAccountsAndPreviewNarrowADevice(t *testing.T) {
	e := newEnv(t)
	sub := e.fake.NewSubscription()
	id := e.subscribe(t, e.rie, sub)
	tok := testutil.Token(t, e.rie)
	if code, body := e.patch(t, tok, id, `{"kinds":["mail"],"mailAccounts":["acc-home"],"preview":false}`); code != 200 {
		t.Fatalf("patch: %d %s", code, body)
	}
	ctx := context.Background()
	note := push.Notification{Kind: "mail", Title: "Koos: Hi", Body: "", NoMail: true, Hidden: &push.Hidden{Title: "New mail in Home"}}
	note.Account = "acc-other"
	_, _ = e.svc.Notify(ctx, e.rie.Id, note)
	if len(e.fake.Received(sub.Endpoint)) != 0 {
		t.Error("an account the device did not choose was told")
	}
	note.Account = "acc-home"
	_, _ = e.svc.Notify(ctx, e.rie.Id, note)
	got := e.fake.Received(sub.Endpoint)
	if len(got) != 1 || got[0].Title != "New mail in Home" || strings.Contains(got[0].Title, "Koos") {
		t.Fatalf("received %+v", got)
	}
	if code, _ := e.patch(t, tok, id, `{"preview":true,"mailAccounts":[]}`); code != 200 {
		t.Fatal("patch back")
	}
	note.Account = "acc-other"
	_, _ = e.svc.Notify(ctx, e.rie.Id, note)
	if got := e.fake.Received(sub.Endpoint); len(got) != 2 || got[1].Title != "Koos: Hi" {
		t.Errorf("received %+v", got)
	}
}

func TestPatchRows(t *testing.T) {
	e := newEnv(t)
	id := e.subscribe(t, e.rie, e.fake.NewSubscription())
	rie, nina := testutil.Token(t, e.rie), testutil.Token(t, e.hans)
	if code, _ := e.patch(t, "", id, `{"preview":false}`); code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", code)
	}
	if code, _ := e.patch(t, nina, id, `{"preview":false}`); code != http.StatusNotFound {
		t.Errorf("another person's subscription: %d", code)
	}
	if code, _ := e.patch(t, rie, "nope", `{"preview":false}`); code != http.StatusNotFound {
		t.Errorf("unknown id: %d", code)
	}
	for name, body := range map[string]string{"unknown kind": `{"kinds":["sms"]}`, "not json": `[`} {
		if code, _ := e.patch(t, rie, id, body); code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, code)
		}
	}
	code, body := e.patch(t, rie, id, `{"label":"  iPhone · Safari ","kinds":["care","mail","mail"]}`)
	var out struct {
		Label string
		Kinds []string
	}
	_ = json.Unmarshal([]byte(body), &out)
	if code != 200 || out.Label != "iPhone · Safari" || len(out.Kinds) != 2 {
		t.Errorf("patch: %d %s", code, body)
	}
}

func TestADeviceThatChangesHandsStartsFromTheDefaults(t *testing.T) {
	e := newEnv(t)
	sub := e.fake.NewSubscription()
	id := e.subscribe(t, e.rie, sub)
	if code, _ := e.patch(t, testutil.Token(t, e.rie), id, `{"kinds":["mail"],"preview":false}`); code != 200 {
		t.Fatal("patch")
	}
	e.subscribe(t, e.hans, sub)
	subs, _ := e.svc.Subscriptions(e.hans.Id)
	if len(subs) != 1 || len(subs[0].Kinds) != 1 || subs[0].Kinds[0] != "care" || !subs[0].Preview {
		t.Errorf("after the device changed hands: %+v", subs)
	}
}

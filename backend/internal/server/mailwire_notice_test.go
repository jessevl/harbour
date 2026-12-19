// @file mailwire_notice_test.go
// @description Tests the seams mail fills: a notice to someone without a push subscription is e-mailed at once from the Home mailbox through the outbox (push.Mailer over mail's SendNotice), the asker's own account stands in only when there is no Home mailbox, no account at all is "none", and care's prepared mail becomes a real draft that GET /api/mail/drafts lists.
// Used by: go test.
package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"harbour/internal/care"
	"harbour/internal/config"
	"harbour/internal/mail"
	"harbour/internal/mailsrc/memsrc"
	"harbour/internal/push"
	"harbour/internal/seed"
	"harbour/internal/testutil"
)

func TestNoticeWithoutPushIsMailedThroughTheOutbox(t *testing.T) {
	const pw = "harbour-dev-only"
	s := newTestServer(t, config.Config{Fake: true, FakePassword: pw})
	boxes := seed.MailBoxes(pw)
	svc := mail.New(s.App, mail.Deps{Dial: memsrc.Dialers(boxes...), Config: mail.Config{}})
	jelle, err := s.App.FindAuthRecordByEmail("users", seed.JelleMail)
	if err != nil {
		t.Fatal(err)
	}
	mila, err := s.App.FindAuthRecordByEmail("users", seed.MilaMail)
	if err != nil {
		t.Fatal(err)
	}
	ps := push.New(s.App, push.Options{Mailer: noticeMailer{svc}})
	ctx := context.Background()

	how, err := ps.Notify(ctx, mila.Id, push.Notification{Kind: "ask", Title: "Can you take Pip on Thursday?", Body: "Jelle asks.", From: jelle.Id})
	if err != nil || how != "mail" {
		t.Fatalf("notify = %q %v", how, err)
	}
	// The Home mailbox sends it, not the asker's own account.
	if n := len(boxes[0].Outgoing()); n != 0 {
		t.Errorf("%d notices left Jelle's own account", n)
	}
	out := boxes[2].Outgoing()
	if len(out) != 1 || out[0].From != seed.HomeMail || len(out[0].Rcpt) != 1 || !strings.EqualFold(out[0].Rcpt[0], mila.GetString("email")) {
		t.Fatalf("outgoing = %+v", out)
	}
	if !strings.Contains(string(out[0].Raw), "Can you take Pip on Thursday?") {
		t.Error("the notice lacks its title")
	}
	if n, _ := s.App.CountRecords("outbox"); n != 0 {
		t.Errorf("%d rows stay in the outbox after the send", n)
	}

	// With no Home mailbox the notice goes from the asker's account.
	if _, err := s.App.DB().NewQuery("DELETE FROM mail_accounts WHERE owner = ''").Execute(); err != nil {
		t.Fatal(err)
	}
	how, err = ps.Notify(ctx, mila.Id, push.Notification{Kind: "ask", Title: "Without a Home mailbox", Body: "Jelle asks.", From: jelle.Id})
	if err != nil || how != "mail" {
		t.Fatalf("notify without a Home mailbox = %q %v", how, err)
	}
	if out := boxes[0].Outgoing(); len(out) != 1 || out[0].From != seed.JelleMail {
		t.Errorf("Jelle's outgoing = %+v", out)
	}

	// No account anywhere: the notice is not sent.
	for _, id := range []string{"mail_accounts"} {
		if _, err := s.App.DB().NewQuery("DELETE FROM " + id).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	if how, err := ps.Notify(ctx, mila.Id, push.Notification{Kind: "ask", Title: "Again", From: jelle.Id}); how != "none" || err != nil {
		t.Errorf("without accounts = %q %v", how, err)
	}
}

func TestCarePreparedMailBecomesADraftOfTheAsker(t *testing.T) {
	const pw = "harbour-dev-only"
	s := newTestServer(t, config.Config{Fake: true, FakePassword: pw})
	svc := mail.New(s.App, mail.Deps{Dial: memsrc.Dialers(seed.MailBoxes(pw)...), Config: mail.Config{}})
	jelle, _ := s.App.FindAuthRecordByEmail("users", seed.JelleMail)
	d := careDrafts{svc}
	ctx := context.Background()
	if !d.HasAccount(ctx, jelle.Id) {
		t.Fatal("Jelle has an account")
	}
	id, err := d.CreateDraft(ctx, jelle.Id, care.DraftSpec{To: []string{"info@berkhof.example"}, Subject: "Pip is ill today", Body: "Hello De Berkhof,\n\nPip is ill."})
	if err != nil || id == "" {
		t.Fatalf("draft = %q %v", id, err)
	}
	token := signIn(t, s, seed.JelleMail, pw)
	rec := s.Do(testutilRequest("GET", "/api/mail/drafts", token))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), id) || !strings.Contains(rec.Body.String(), "Pip is ill today") {
		t.Errorf("drafts = %d %s", rec.Code, rec.Body)
	}
}

func testutilRequest(method, url, token string) testutil.Request {
	return testutil.Request{Method: method, URL: url, Token: token}
}

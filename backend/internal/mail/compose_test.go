// @file compose_test.go
// @description Tests of drafts and the outbox against the in-memory provider and a fake clock: a save is sealed at once and appended to Drafts once after 5 seconds of quiet, a stale version is a 409, Undo at 9 seconds leaves the provider empty and the draft back, a message goes out after 10 seconds with a copy in Sent, Send later survives a restart of the service, homes expand to their members, no read receipt is ever asked for, a refusal is kept as a failed row and retried.
// Used by: go test.
package mail

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/jobs"
	"harbour/internal/mailsrc"
)

// fakeClock is the clock of the job manager and so of the service.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// startJobs runs a job manager on a fake clock for the service; it stops with the test.
func (h *harness) startJobs(clock *fakeClock) *jobs.Manager {
	h.t.Helper()
	return h.startJobsFor(h.svc, clock)
}

func (h *harness) startJobsFor(svc *Service, clock *fakeClock) *jobs.Manager {
	h.t.Helper()
	m := jobs.New(h.app, 2)
	m.Now, m.PollInterval, m.BackoffBase = clock.Now, 20*time.Millisecond, 50*time.Millisecond
	RegisterJobs(m, svc)
	if err := m.Start(context.Background()); err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(m.Stop)
	return m
}

func newClock() *fakeClock { return &fakeClock{t: time.Date(2026, 11, 9, 7, 20, 0, 0, time.UTC)} }

func (h *harness) draftWith(subject, text string, to ...Recipient) Draft {
	h.t.Helper()
	p := h.person(h.jelle)
	d, err := h.svc.CreateDraft(context.Background(), p, NewDraftInput{Account: h.acc.Id, Kind: "new"})
	if err != nil {
		h.t.Fatal(err)
	}
	d, err = h.svc.SaveDraft(p, d.ID, DraftInput{To: to, Subject: subject, Body: DraftBody{Text: text}, Version: d.Version})
	if err != nil {
		h.t.Fatal(err)
	}
	return d
}

var (
	wil = Recipient{Name: "Wil", Address: "wil@example.org"}
)

func TestDraftIsSealedAndAppendedOnceAfterFiveSecondsOfQuiet(t *testing.T) {
	h := newHarness(t, Config{})
	clock := newClock()
	m := h.startJobs(clock)
	p := h.person(h.jelle)
	d := h.draftWith("SUBJ-seal-77", "BODY-seal-88 typed", wil)
	for i := 0; i < 2; i++ { // three saves in all
		var err error
		if d, err = h.svc.SaveDraft(p, d.ID, DraftInput{To: d.To, Subject: d.Subject, Body: DraftBody{Text: d.Body.Text + " more"}, Version: d.Version}); err != nil {
			t.Fatal(err)
		}
	}
	if d.Version != 4 { // the create, then three saves
		t.Errorf("version = %d", d.Version)
	}
	rec, _ := h.app.FindRecordById("mail_drafts", d.ID)
	if sealed := rec.GetString("sealed"); strings.Contains(sealed, "BODY-seal") || strings.Contains(sealed, "SUBJ-seal") || strings.Contains(sealed, "wil@") {
		t.Error("the draft is readable in the database")
	}
	clock.Advance(3 * time.Second)
	m.Poke()
	time.Sleep(150 * time.Millisecond)
	if n := h.box.Count("Drafts"); n != 0 {
		t.Fatalf("Drafts holds %d copies before the quiet time", n)
	}
	clock.Advance(3 * time.Second)
	m.Poke()
	h.eventually(5*time.Second, "the provider copy", func() bool { return h.box.Count("Drafts") == 1 })
	h.eventually(5*time.Second, "providerSavedAt", func() bool {
		r, _ := h.app.FindRecordById("mail_drafts", d.ID)
		return r != nil && !r.GetDateTime("providerSavedAt").IsZero()
	})
	// Another save and its quiet time replace the copy: still one.
	d, err := h.svc.SaveDraft(p, d.ID, DraftInput{To: d.To, Subject: d.Subject, Body: DraftBody{Text: "changed"}, Version: d.Version})
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(6 * time.Second)
	m.Poke()
	h.eventually(5*time.Second, "the replaced copy", func() bool {
		r, _ := h.app.FindRecordById("mail_drafts", d.ID)
		return r != nil && r.GetDateTime("providerSavedAt").Time().Equal(r.GetDateTime("savedAt").Time())
	})
	if n := h.box.Count("Drafts"); n != 1 {
		t.Errorf("Drafts holds %d copies after a second sync", n)
	}
	if got := h.emits("mail/" + h.acc.Id); len(got) == 0 {
		t.Error("no realtime message for the drafts")
	}

	// A stale version is a 409 with the current draft; a discard removes both copies.
	_, err = h.svc.SaveDraft(p, d.ID, DraftInput{Subject: "stale", Version: 1})
	var stale *StaleError
	if !errors.As(err, &stale) || stale.Draft.ID != d.ID {
		t.Fatalf("stale save: %v", err)
	}
	if err := h.svc.DeleteDraft(p, d.ID); err != nil {
		t.Fatal(err)
	}
	if h.box.Count("Drafts") != 0 || h.count("mail_drafts") != 0 {
		t.Error("a discarded draft is still there")
	}
	if _, err := h.svc.GetDraft(h.person(h.mila), d.ID); err == nil {
		t.Error("another person read a draft")
	}
}

func TestUndoStopsASendAndWithoutItTheMessageGoesAfterTenSeconds(t *testing.T) {
	h := newHarness(t, Config{})
	h.acc.Set("sentCopy", "append")
	if err := h.app.Save(h.acc); err != nil {
		t.Fatal(err)
	}
	clock := newClock()
	m := h.startJobs(clock)
	p := h.person(h.jelle)
	home := Recipient{Home: "urn:uuid:de-vries", Name: "The de Vries home", Members: []Member{{Name: "Wil", Address: "wil@example.org"}, {Name: "Silke", Address: "silke@example.org"}}}
	d := h.draftWith("Play date", "Saturday works!", home, Recipient{Name: "Koos", Address: "koos@example.org"})
	d, _ = h.svc.SaveDraft(p, d.ID, DraftInput{To: d.To, Bcc: []Recipient{{Address: "secret@example.org"}}, Subject: d.Subject, Body: d.Body, Version: d.Version})

	ctx := context.Background()
	res, err := h.svc.SendDraft(ctx, p, d.ID, d.Version, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outbox == "" || res.SendAt != nil {
		t.Errorf("%+v", res)
	}
	clock.Advance(9 * time.Second)
	m.Poke()
	time.Sleep(200 * time.Millisecond)
	if rows, _ := h.svc.ListOutbox(p); len(rows) != 1 || rows[0].State != "waiting" || strings.Contains(rows[0].Subject, "works") {
		t.Fatalf("outbox = %+v", rows)
	}
	back, err := h.svc.Undo(ctx, p, res.Outbox)
	if err != nil || back != d.ID {
		t.Fatalf("undo = %q %v", back, err)
	}
	clock.Advance(5 * time.Second)
	m.Poke()
	time.Sleep(300 * time.Millisecond)
	if n := len(h.box.Outgoing()); n != 0 {
		t.Fatalf("%d messages reached the server after Undo", n)
	}
	if _, err := h.svc.GetDraft(p, d.ID); err != nil {
		t.Errorf("the draft did not come back: %v", err)
	}
	if _, err := h.svc.Undo(ctx, p, res.Outbox); err == nil {
		t.Error("a second Undo worked")
	}

	// Without Undo the message goes after 10 seconds, once; a copy lands in Sent; the draft and the row are gone.
	d, _ = h.svc.GetDraft(p, d.ID)
	res, err = h.svc.SendDraft(ctx, p, d.ID, d.Version, nil)
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(11 * time.Second)
	m.Poke()
	h.eventually(10*time.Second, "the message at the server", func() bool { return len(h.box.Outgoing()) == 1 })
	h.eventually(5*time.Second, "the outbox to empty", func() bool { return h.count("outbox") == 0 && h.count("mail_drafts") == 0 })
	time.Sleep(200 * time.Millisecond)
	out := h.box.Outgoing()
	if len(out) != 1 {
		t.Fatalf("%d messages sent", len(out))
	}
	raw := string(out[0].Raw)
	if strings.Contains(strings.ToLower(raw), "disposition-notification-to") {
		t.Error("a read receipt was requested")
	}
	if strings.Contains(strings.ToLower(raw), "bcc:") || strings.Contains(raw, "secret@example.org") {
		t.Error("Bcc is in the headers")
	}
	for _, want := range []string{"wil@example.org", "silke@example.org", "koos@example.org", "text/plain", "text/html", "Message-Id:"} {
		if !strings.Contains(raw, want) {
			t.Errorf("message lacks %q", want)
		}
	}
	if strings.Join(out[0].Rcpt, ",") != "wil@example.org,silke@example.org,koos@example.org,secret@example.org" {
		t.Errorf("envelope = %v", out[0].Rcpt)
	}
	if h.box.Count("Sent") != 1 || h.box.Count("Drafts") != 0 {
		t.Errorf("Sent holds %d, Drafts %d", h.box.Count("Sent"), h.box.Count("Drafts"))
	}
	if _, err := h.svc.Undo(ctx, p, res.Outbox); err == nil {
		t.Error("Undo after the send worked")
	}
}

func TestSendLaterSurvivesARestart(t *testing.T) {
	h := newHarness(t, Config{})
	clock := newClock()
	h.startJobs(clock)
	p := h.person(h.jelle)
	d := h.draftWith("Monday", "See you", wil)
	at := clock.Now().Add(90 * time.Second)
	if _, err := h.svc.SendDraft(context.Background(), p, d.ID, d.Version, ptr(clock.Now().Add(10*time.Second))); err == nil {
		t.Fatal("a send less than a minute ahead was accepted")
	}
	res, err := h.svc.SendDraft(context.Background(), p, d.ID, d.Version, &at)
	if err != nil || res.SendAt == nil {
		t.Fatalf("%+v %v", res, err)
	}

	// The app stops and a new one starts on the same data: a new service and a new job manager.
	jobs.Get(h.app).Stop()
	svc2 := New(h.app, Deps{Dial: h.svc.deps.Dial, Config: Config{}, Cards: h.cards})
	t.Cleanup(svc2.pub.stop)
	svc2.SetEmitter(func(string, any, func(*core.Record) bool) {})
	m2 := h.startJobsFor(svc2, clock)
	clock.Advance(80 * time.Second)
	m2.Poke()
	time.Sleep(300 * time.Millisecond)
	if n := len(h.box.Outgoing()); n != 0 {
		t.Fatalf("sent %d messages before its time", n)
	}
	rows, _ := svc2.ListOutbox(p)
	if len(rows) != 1 || rows[0].SendAt == nil {
		t.Fatalf("scheduled = %+v", rows)
	}
	clock.Advance(11 * time.Second)
	m2.Poke()
	h.eventually(2*time.Second, "the scheduled message", func() bool { return len(h.box.Outgoing()) == 1 })
	time.Sleep(300 * time.Millisecond)
	if n := len(h.box.Outgoing()); n != 1 {
		t.Errorf("%d messages sent, want exactly one", n)
	}
}

func TestRefusedMessageIsKeptAsFailedAndRetried(t *testing.T) {
	h := newHarness(t, Config{})
	clock := newClock()
	m := h.startJobs(clock)
	p := h.person(h.jelle)
	h.box.RefuseRecipient("wil@example.org")
	d := h.draftWith("Refused", "Hello", wil)
	res, err := h.svc.SendDraft(context.Background(), p, d.ID, d.Version, nil)
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(11 * time.Second)
	m.Poke()
	h.eventually(5*time.Second, "a failed row", func() bool {
		rows, _ := h.svc.ListOutbox(p)
		return len(rows) == 1 && rows[0].State == "failed" && rows[0].Error != ""
	})
	if h.count("mail_drafts") != 1 {
		t.Error("the draft of an unsent message was removed")
	}
	if rows, _ := h.svc.ListOutbox(p); rows[0].Draft != d.ID {
		t.Errorf("a failed row names its draft: %q, want %q", rows[0].Draft, d.ID)
	}
	if _, err := h.svc.RetryOutbox(context.Background(), p, res.Outbox); err != nil {
		t.Fatal(err)
	}
	h.eventually(5*time.Second, "a failed row again", func() bool {
		rows, _ := h.svc.ListOutbox(p)
		return len(rows) == 1 && rows[0].State == "failed"
	})
	// Open draft leaves the failed row; sending the draft again replaces it instead of keeping two copies.
	if _, err := h.svc.SendDraft(context.Background(), p, d.ID, d.Version, nil); err != nil {
		t.Fatal(err)
	}
	rows, _ := h.svc.ListOutbox(p)
	if len(rows) != 1 || rows[0].ID == res.Outbox {
		t.Errorf("outbox after sending the draft again = %+v, want only the new row", rows)
	}
	h.box.SetFailing(nil)
	if n := len(h.box.Outgoing()); n != 0 {
		t.Errorf("%d messages sent although every recipient was refused", n)
	}
}

func TestRefusedPasswordSetsTheAccountToReconnect(t *testing.T) {
	h := newHarness(t, Config{})
	clock := newClock()
	m := h.startJobs(clock)
	p := h.person(h.jelle)
	d := h.draftWith("Auth", "Hello", wil)
	if _, err := h.svc.SendDraft(context.Background(), p, d.ID, d.Version, nil); err != nil {
		t.Fatal(err)
	}
	h.box.SetFailing(mailsrc.ErrAuth)
	clock.Advance(11 * time.Second)
	m.Poke()
	h.eventually(5*time.Second, "reconnect", func() bool {
		r, _ := h.app.FindRecordById("mail_accounts", h.acc.Id)
		return r != nil && r.GetString("state") == "reconnect"
	})
	if _, err := h.svc.SendDraft(context.Background(), p, d.ID, d.Version, nil); err == nil {
		t.Error("a send from an account in reconnect was accepted")
	}
}

func TestRecipientsByHomeExpandToAdultMembers(t *testing.T) {
	got, err := expandRecipients("to", []Recipient{
		{Home: "h", Name: "The de Vries home", Members: []Member{{Name: "Wil", Address: "wil@example.org"}, {Name: "Linde"}, {Name: "Silke", Address: "silke@example.org"}}},
		{Name: "Wil again", Address: "WIL@example.org"},
	})
	if err != nil || len(got) != 2 || got[0].Address != "wil@example.org" || got[1].Address != "silke@example.org" {
		t.Errorf("%v %v", got, err)
	}
	if _, err := expandRecipients("to", []Recipient{{Home: "h", Name: "Empty home", Members: []Member{{Name: "Linde"}}}}); err == nil {
		t.Error("a home with nobody to write to was accepted")
	}
	if _, err := expandRecipients("to", []Recipient{{Address: "not an address"}}); err == nil {
		t.Error("a bad address was accepted")
	}
	if _, err := expandRecipients("to", []Recipient{{Address: "a@example.org\r\nBcc: x@example.org"}}); err == nil {
		t.Error("a header injection was accepted")
	}
}

func TestNewDraftAndSendNow(t *testing.T) {
	h := newHarness(t, Config{})
	clock := newClock()
	h.startJobs(clock)
	ctx := context.Background()
	id, err := h.svc.NewDraft(ctx, h.jelle.Id, "", DraftSpec{To: []string{"place@example.org"}, Subject: "Pip is ill today", Body: "Pip is ill."})
	if err != nil {
		t.Fatal(err)
	}
	list, err := h.svc.ListDrafts(h.person(h.jelle))
	if err != nil || len(list) != 1 || list[0].ID != id || list[0].Subject != "Pip is ill today" || !strings.Contains(list[0].Body.Text, "Pip is ill.") {
		t.Fatalf("drafts = %+v %v", list, err)
	}
	if _, err := h.svc.NewDraft(ctx, h.jelle.Id, "", DraftSpec{To: []string{"nonsense"}, Subject: "x"}); err == nil {
		t.Error("a draft for a bad address was made")
	}
	clock.Advance(6 * time.Second)
	jobs.Get(h.app).Poke()
	h.eventually(5*time.Second, "the draft at the provider", func() bool { return h.box.Count("Drafts") == 1 })

	if err := h.svc.SendNow(ctx, h.acc.Id, OutgoingSpec{To: []string{"wil@example.org"}, Subject: "Notice", Text: "Hello"}); err != nil {
		t.Fatal(err)
	}
	out := h.box.Outgoing()
	if len(out) != 1 || !strings.Contains(string(out[0].Raw), "Auto-Submitted: auto-generated") || h.count("outbox") != 0 {
		t.Errorf("outgoing = %d", len(out))
	}
}

func TestReplyDraftQuotesAndAddressesTheOriginal(t *testing.T) {
	h := newHarness(t, Config{})
	h.start()
	h.deliver(mailSpec{from: "wil@example.org", fromName: "Wil", subject: "Play date Saturday?", body: "Can Nina come on Saturday?", id: "orig1@example.org"})
	h.waitIndexed(1)
	msg := h.message("Play date Saturday?")
	d, err := h.svc.CreateDraft(context.Background(), h.person(h.jelle), NewDraftInput{Kind: "reply", ReplyTo: msg.Id})
	if err != nil {
		t.Fatal(err)
	}
	if d.Subject != "Re: Play date Saturday?" || len(d.To) != 1 || d.To[0].Address != "wil@example.org" || d.InReplyTo != "orig1@example.org" ||
		!strings.Contains(d.Body.Text, "> Can Nina come on Saturday?") || d.Account != h.acc.Id || d.Thread == "" {
		t.Errorf("%+v", d)
	}
	fwd, err := h.svc.CreateDraft(context.Background(), h.person(h.jelle), NewDraftInput{Kind: "forward", Forward: msg.Id})
	if err != nil || fwd.Subject != "Fwd: Play date Saturday?" || !strings.Contains(fwd.Body.Text, "Forwarded message") {
		t.Errorf("%+v %v", fwd, err)
	}
	// The forwarded block is one paragraph of "label: value" lines with bold labels, and no run of empty lines.
	if !strings.Contains(fwd.Body.HTML, "<p>---------- Forwarded message ----------<br><strong>From:</strong> ") || !strings.Contains(fwd.Body.HTML, "<strong>Subject:</strong> Play date Saturday?") || !strings.Contains(fwd.Body.HTML, "<strong>Date:</strong> ") {
		t.Errorf("forward header html = %q", fwd.Body.HTML)
	}
	if strings.Contains(fwd.Body.HTML, "<p><br></p><p><br></p><p><br></p>") {
		t.Errorf("forward has a run of blank lines: %q", fwd.Body.HTML)
	}
	if !strings.Contains(fwd.Body.Text, "\nFrom: ") || !strings.Contains(fwd.Body.Text, "\nSubject: Play date Saturday?") {
		t.Errorf("forward text = %q", fwd.Body.Text)
	}
	if _, err := h.svc.CreateDraft(context.Background(), h.person(h.nina), NewDraftInput{Kind: "reply", ReplyTo: msg.Id}); err == nil {
		t.Error("a kid replied to Jelle's mail")
	}
}

func TestAttachmentsAreSealedAndCapped(t *testing.T) {
	h := newHarness(t, Config{})
	p := h.person(h.jelle)
	d := h.draftWith("With file", "See attached", wil)
	ref, err := h.svc.AddAttachment(p, d.ID, "map.pdf", "application/pdf", []byte("ATTACH-marker-99 pdf"), false)
	if err != nil || ref.Size != 20 {
		t.Fatalf("%+v %v", ref, err)
	}
	got, err := h.svc.readAttachment(d.ID, ref)
	if err != nil || string(got) != "ATTACH-marker-99 pdf" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := h.svc.AddAttachment(p, d.ID, "big.bin", "", make([]byte, maxAttachBytes), false); err == nil {
		t.Error("an attachment over the cap was accepted")
	}
	built, err := h.svc.buildMessage(mustDraft(t, h, d.ID), h.acc, true)
	if err != nil || !strings.Contains(string(built.Raw), "map.pdf") || strings.Contains(string(built.Raw), "ATTACH-marker-99") {
		t.Errorf("message: %v", err) // the body is base64, never the marker in plain
	}
	if err := h.svc.RemoveAttachment(p, d.ID, ref.ID); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.RemoveAttachment(p, d.ID, ref.ID); err == nil {
		t.Error("a removed attachment was removed twice")
	}
}

func mustDraft(t *testing.T, h *harness, id string) Draft {
	t.Helper()
	d, err := h.svc.GetDraft(h.person(h.jelle), id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

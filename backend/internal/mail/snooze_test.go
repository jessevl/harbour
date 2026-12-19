// @file snooze_test.go
// @description Tests snooze against the in-memory provider: the thread moves into a "Snoozed" folder the provider is made to create, the Snoozed box lists it, the job wakes a due thread back into the Inbox ("Back from snooze" leads the first page), a thread moved elsewhere only loses its time, a new message wakes it at once, snooze needs no cache, the time is bounded, and only the account's people may snooze. Also the query plans of the due, woken and Inbox queries.
package mail

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/testutil"
)

// makeDue puts a thread's wake time in the past, as the clock moving on would.
func (h *harness) makeDue(threadID string) {
	h.t.Helper()
	_, err := h.app.DB().NewQuery("UPDATE mail_threads SET snoozedUntil = {:u} WHERE id = {:id}").Bind(dbx.Params{"u": ledgerTime(time.Now().Add(-time.Minute)), "id": threadID}).Execute()
	if err != nil {
		h.t.Fatal(err)
	}
}

func TestSnoozeMovesTheThreadToTheSnoozeFolder(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans", "Other")
	if err := h.svc.cache.Empty(); err != nil { // snooze never needs the cache
		t.Fatal(err)
	}
	th, p := h.threadBySubject("Plans"), h.adminP()
	until := time.Now().Add(3 * time.Hour)
	v, err := h.svc.Snooze(context.Background(), p, th.Id, &until)
	if err != nil {
		t.Fatal(err)
	}
	if v.Inbox || v.SnoozedUntil == "" || h.box.Count("INBOX") != 1 || h.box.Count("Snoozed") != 1 {
		t.Errorf("inbox %v until %q, provider inbox %d snoozed %d", v.Inbox, v.SnoozedUntil, h.box.Count("INBOX"), h.box.Count("Snoozed"))
	}
	if got, err := time.Parse(time.RFC3339, v.SnoozedUntil); err != nil || got.Sub(until).Abs() > time.Second {
		t.Errorf("until = %q (%v), want %v", v.SnoozedUntil, err, until)
	}
	if f, _ := h.svc.roleFolder(h.acc.Id, "snoozed"); f == nil || !f.GetBool("indexed") || f.GetString("path") != "Snoozed" {
		t.Errorf("snooze folder row = %v", f)
	}
	rec, _ := h.app.FindRecordById("mail_threads", th.Id)
	if rec.GetString("snoozedBy") != h.jelle.Id || rec.GetString("snoozedFrom") == "" {
		t.Errorf("snoozedBy %q from %q", rec.GetString("snoozedBy"), rec.GetString("snoozedFrom"))
	}
	box, err := h.svc.ListBox(p, "snoozed", listOpts{chip: ChipAll, limit: 50})
	if err != nil || len(box.Threads) != 1 || box.Threads[0].ID != th.Id || box.Threads[0].SnoozedUntil == "" {
		t.Fatalf("snoozed box = %+v %v", box.Threads, err)
	}
	if in, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipAll, limit: 50}); len(in.Threads) != 1 {
		t.Errorf("the Inbox lists %d threads", len(in.Threads))
	}
	// Snoozing again changes the time, not the folder it came from.
	later := time.Now().Add(5 * time.Hour)
	if _, err := h.svc.Snooze(context.Background(), p, th.Id, &later); err != nil || h.box.Count("Snoozed") != 1 {
		t.Fatalf("resnooze: %v, snoozed %d", err, h.box.Count("Snoozed"))
	}
	if rec2, _ := h.app.FindRecordById("mail_threads", th.Id); rec2.GetString("snoozedFrom") != rec.GetString("snoozedFrom") {
		t.Error("the folder it came from changed")
	}
	// null wakes it by hand, without "Back from snooze".
	v, err = h.svc.Snooze(context.Background(), p, th.Id, nil)
	if err != nil || !v.Inbox || v.SnoozedUntil != "" || v.Woke || h.box.Count("INBOX") != 2 {
		t.Errorf("unsnooze: %+v %v inbox %d", v, err, h.box.Count("INBOX"))
	}
}

func TestSnoozeTimeIsBounded(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th := h.threadBySubject("Plans")
	for _, d := range []time.Duration{-time.Hour, 30 * time.Second, 367 * 24 * time.Hour} {
		at := time.Now().Add(d)
		if _, err := h.svc.Snooze(context.Background(), h.adminP(), th.Id, &at); err == nil {
			t.Errorf("a time %v from now was accepted", d)
		}
	}
	if h.box.Count("INBOX") != 1 {
		t.Error("a refused snooze moved the thread")
	}
}

func TestWakeJobMovesTheThreadBackAndLeadsTheInbox(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans", "Other")
	th, p := h.threadBySubject("Plans"), h.adminP()
	until := time.Now().Add(time.Hour)
	if _, err := h.svc.Snooze(context.Background(), p, th.Id, &until); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.WakeDue(context.Background()); err != nil || h.box.Count("Snoozed") != 1 {
		t.Fatalf("an early wake: %v, snoozed %d", err, h.box.Count("Snoozed"))
	}
	h.makeDue(th.Id)
	if err := h.svc.WakeDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.box.Count("INBOX") != 2 || h.box.Count("Snoozed") != 0 {
		t.Errorf("provider inbox %d snoozed %d", h.box.Count("INBOX"), h.box.Count("Snoozed"))
	}
	rec, _ := h.app.FindRecordById("mail_threads", th.Id)
	if !rec.GetBool("inbox") || !rec.GetDateTime("snoozedUntil").IsZero() || rec.GetDateTime("wokeAt").IsZero() {
		t.Errorf("thread after wake: inbox %v until %v woke %v", rec.GetBool("inbox"), rec.GetDateTime("snoozedUntil"), rec.GetDateTime("wokeAt"))
	}
	in, err := h.svc.ListBox(p, "inbox", listOpts{chip: ChipAll, limit: 50})
	if err != nil || len(in.BackFromSnooze) != 1 || in.BackFromSnooze[0].ID != th.Id || !in.BackFromSnooze[0].Woke {
		t.Fatalf("back from snooze = %+v %v", in.BackFromSnooze, err)
	}
	if len(in.Threads) != 1 || in.Threads[0].Subject != "Other" {
		t.Errorf("the pages list %v, want only the thread that did not snooze", subjects(in))
	}
	if page2, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipAll, limit: 50, before: "2999-01-01T00:00:00.000Z~zzz"}); len(page2.BackFromSnooze) != 0 {
		t.Error("a later page leads with Back from snooze")
	}
	if sn, _ := h.svc.ListBox(p, "snoozed", listOpts{chip: ChipAll, limit: 50}); len(sn.Threads) != 0 {
		t.Errorf("the Snoozed box lists %d", len(sn.Threads))
	}
}

func TestWakeOfAThreadMovedElsewhereOnlyClearsTheTime(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th, p := h.threadBySubject("Plans"), h.adminP()
	until := time.Now().Add(time.Hour)
	if _, err := h.svc.Snooze(context.Background(), p, th.Id, &until); err != nil {
		t.Fatal(err)
	}
	trash, _ := h.svc.roleFolder(h.acc.Id, "trash")
	if _, err := h.svc.MoveThread(context.Background(), p, th.Id, trash.Id, ""); err != nil {
		t.Fatal(err)
	}
	h.makeDue(th.Id)
	if err := h.svc.WakeDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec, _ := h.app.FindRecordById("mail_threads", th.Id)
	if h.box.Count("INBOX") != 0 || h.box.Count("Trash") != 1 || !rec.GetDateTime("snoozedUntil").IsZero() || !rec.GetDateTime("wokeAt").IsZero() {
		t.Errorf("inbox %d trash %d until %v woke %v", h.box.Count("INBOX"), h.box.Count("Trash"), rec.GetDateTime("snoozedUntil"), rec.GetDateTime("wokeAt"))
	}
}

func TestANewMessageWakesTheThreadAtOnce(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th, p := h.threadBySubject("Plans"), h.adminP()
	until := time.Now().Add(6 * time.Hour)
	if _, err := h.svc.Snooze(context.Background(), p, th.Id, &until); err != nil {
		t.Fatal(err)
	}
	h.box.Deliver("INBOX", rawMail(mailSpec{from: "plans@x.test", subject: "Re: Plans", id: "re@x.test", inReplyTo: "Plans@x.test", refs: "Plans@x.test"}), mailsrcFlagsSeen())
	h.svc.SyncNow(h.acc.Id)
	h.eventually(5*time.Second, "the thread to wake", func() bool {
		rec, err := h.app.FindRecordById("mail_threads", th.Id)
		return err == nil && !rec.GetDateTime("wokeAt").IsZero() && rec.GetInt("count") == 2
	})
	v, err := h.svc.Snooze(context.Background(), p, th.Id, nil) // the same state the job would reach: nothing waits any more
	if err != nil || v.SnoozedUntil != "" {
		t.Fatalf("after arrival: %+v %v", v, err)
	}
	if err := h.svc.WakeDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.box.Count("Snoozed") != 0 || h.box.Count("INBOX") != 2 {
		t.Errorf("snoozed %d inbox %d: the old message did not follow", h.box.Count("Snoozed"), h.box.Count("INBOX"))
	}
	if in, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipAll, limit: 50}); len(in.BackFromSnooze) != 1 {
		t.Errorf("back from snooze = %d", len(in.BackFromSnooze))
	}
}

func TestOnlyTheAccountsPeopleSnooze(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th := h.threadBySubject("Plans")
	until := time.Now().Add(time.Hour)
	_, err := h.svc.Snooze(context.Background(), h.person(h.mila), th.Id, &until)
	var apiErr *router.ApiError
	if !errors.As(err, &apiErr) || (apiErr.Status != http.StatusNotFound && apiErr.Status != http.StatusForbidden) {
		t.Errorf("Mila snoozed Jelle's thread: %v", err)
	}
	if h.box.Count("INBOX") != 1 {
		t.Error("the refused snooze moved mail")
	}
	// The Home mailbox is shared: any adult passes the access check (the provider here is not the Home one, so it fails later).
	home := h.addAccount("", "home@mail.test", testPassword)
	col, _ := h.app.FindCollectionByNameOrId("mail_threads")
	ht := core.NewRecord(col)
	ht.Set("account", home.Id)
	if err := h.app.Save(ht); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.svc.loadThreadOfAccount(h.person(h.mila), ht.Id); err != nil {
		t.Errorf("Mila cannot act on a Home mailbox thread: %v", err)
	}
}

func TestSnoozeQueryPlansUseTheirIndexes(t *testing.T) {
	h := newHarness(t, Config{})
	p := dbx.Params{"a": h.acc.Id, "now": ledgerTime(time.Now())}
	if plan := testutil.ExplainPlan(t, h.app, dueQuery, p); !strings.Contains(plan, "idx_mail_threads_snoozed") {
		t.Errorf("due plan:\n%s", plan)
	}
	p = dbx.Params{"acc": h.acc.Id, "since": ledgerTime(time.Now())}
	if plan := testutil.ExplainPlan(t, h.app, wokeQuery, p); !strings.Contains(plan, "idx_mail_threads_woke") {
		t.Errorf("woke plan:\n%s", plan)
	}
	p = dbx.Params{"acc": h.acc.Id, "limit": 51}
	q := inboxQuery(listOpts{chip: ChipAll, limit: 50, wokeSince: ledgerTime(time.Now())}, p)
	if plan := testutil.ExplainPlan(t, h.app, q, p); !strings.Contains(plan, "idx_mail_threads_inbox") || strings.Contains(plan, "TEMP B-TREE") {
		t.Errorf("Inbox plan with woken threads left out:\n%s", plan)
	}
	p = dbx.Params{"folder": "x", "limit": snoozedCap}
	if plan := testutil.ExplainPlan(t, h.app, snoozedQuery, p); !strings.Contains(plan, "idx_mail_messages_folder") {
		t.Errorf("snoozed box plan:\n%s", plan)
	}
}

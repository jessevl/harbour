// @file reminders_test.go
// @description Tests "remind me if nobody replies": a reminder is bounded and replaced rather than doubled, listed with its thread, fires into the Inbox's "No reply yet" when nobody replied, is dropped when someone did (before or after the time), is found for a mail just sent by its Message-ID, can be cancelled, and only the account's people use it. Also the query plan of the due list.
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
)

func at(d time.Duration) *string {
	s := time.Now().Add(d).Format(time.RFC3339)
	return &s
}

func (h *harness) makeReminderDue(thread string) {
	h.t.Helper()
	_, err := h.app.DB().NewQuery("UPDATE mail_reminders SET due = {:d} WHERE thread = {:t}").
		Bind(dbx.Params{"d": ledgerTime(time.Now().Add(-time.Minute)), "t": thread}).Execute()
	if err != nil {
		h.t.Fatal(err)
	}
}

func TestReminderIsBoundedListedAndReplaced(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th, p := h.threadBySubject("Plans"), h.adminP()
	for _, d := range []time.Duration{-time.Hour, 30 * time.Second, 367 * 24 * time.Hour} {
		if _, err := h.svc.SetReminder(p, ReminderInput{Thread: th.Id, Due: at(d)}); err == nil {
			t.Errorf("a time %v from now was accepted", d)
		}
	}
	if _, err := h.svc.SetReminder(p, ReminderInput{Due: at(time.Hour)}); err == nil {
		t.Error("a reminder with no thread was accepted")
	}
	if _, err := h.svc.SetReminder(p, ReminderInput{Thread: th.Id, Due: at(24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.SetReminder(p, ReminderInput{Thread: th.Id, Due: at(72 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	list, err := h.svc.ListReminders(p)
	if err != nil || len(list) != 1 || list[0].Thread.ID != th.Id {
		t.Fatalf("reminders = %+v %v", list, err)
	}
	if got, _ := time.Parse(time.RFC3339, list[0].Due); time.Until(got) < 48*time.Hour {
		t.Errorf("the second time did not replace the first: %s", list[0].Due)
	}
	if v, err := h.svc.SetReminder(p, ReminderInput{Thread: th.Id}); err != nil || v != nil {
		t.Fatalf("cancel: %v %v", v, err)
	}
	if list, _ := h.svc.ListReminders(p); len(list) != 0 {
		t.Errorf("a cancelled reminder is listed: %+v", list)
	}
}

func TestReminderFiresIntoNoReplyYet(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans", "Other")
	th, p := h.threadBySubject("Plans"), h.adminP()
	if _, err := h.svc.SetReminder(p, ReminderInput{Thread: th.Id, Due: at(24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.RemindDue(context.Background()); err != nil || h.count("mail_reminders") != 1 {
		t.Fatalf("an early run: %v, reminders %d", err, h.count("mail_reminders"))
	}
	h.makeReminderDue(th.Id)
	if err := h.svc.RemindDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.count("mail_reminders") != 0 {
		t.Error("the fired reminder is still there")
	}
	in, err := h.svc.ListBox(p, "inbox", listOpts{chip: ChipAll, limit: 50})
	if err != nil || len(in.NoReply) != 1 || in.NoReply[0].ID != th.Id || !in.NoReply[0].NoReply {
		t.Fatalf("no reply = %+v %v", in.NoReply, err)
	}
	for _, r := range in.Threads {
		if r.ID == th.Id {
			t.Error("the thread is in the pages as well as at the top")
		}
	}
	// It leaves the top after seven days.
	_, _ = h.app.DB().NewQuery("UPDATE mail_threads SET remindedAt = {:r} WHERE id = {:t}").Bind(dbx.Params{"r": ledgerTime(time.Now().Add(-8 * 24 * time.Hour)), "t": th.Id}).Execute()
	if in, _ = h.svc.ListBox(p, "inbox", listOpts{chip: ChipAll, limit: 50}); len(in.NoReply) != 0 {
		t.Errorf("a week old mark is still at the top: %d", len(in.NoReply))
	}
}

func TestAReplyBeforeTheTimeCancelsTheReminder(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th, p := h.threadBySubject("Plans"), h.adminP()
	if _, err := h.svc.SetReminder(p, ReminderInput{Thread: th.Id, Due: at(24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	h.box.Deliver("INBOX", rawMail(mailSpec{from: "plans@x.test", subject: "Re: Plans", id: "re@x.test", inReplyTo: "Plans@x.test", refs: "Plans@x.test"}), mailsrcFlagsSeen())
	h.svc.SyncNow(h.acc.Id)
	h.eventually(5*time.Second, "the reply to be indexed", func() bool {
		rec, err := h.app.FindRecordById("mail_threads", th.Id)
		return err == nil && rec.GetInt("count") == 2
	})
	if h.count("mail_reminders") != 0 {
		t.Error("a reply left the reminder behind")
	}
	h.makeReminderDue(th.Id) // no row: nothing fires
	if err := h.svc.RemindDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if in, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipAll, limit: 50}); len(in.NoReply) != 0 {
		t.Errorf("no reply yet = %d after a reply", len(in.NoReply))
	}
}

func TestAReplyBetweenTheTimeAndTheJobDropsTheReminder(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th, p := h.threadBySubject("Plans"), h.adminP()
	if _, err := h.svc.SetReminder(p, ReminderInput{Thread: th.Id, Due: at(24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	// The reply is in the index, but the arrival hook did not see it (it came in a sync that read old mail).
	_, err := h.app.DB().NewQuery("UPDATE mail_messages SET own = FALSE, date = {:d} WHERE thread = {:t}").Bind(dbx.Params{"d": ledgerTime(time.Now().Add(-time.Hour)), "t": th.Id}).Execute()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = h.app.DB().NewQuery("UPDATE mail_reminders SET since = {:s} WHERE thread = {:t}").Bind(dbx.Params{"s": ledgerTime(time.Now().Add(-48 * time.Hour)), "t": th.Id}).Execute()
	h.makeReminderDue(th.Id)
	if err := h.svc.RemindDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec, _ := h.app.FindRecordById("mail_threads", th.Id)
	if h.count("mail_reminders") != 0 || !rec.GetDateTime("remindedAt").IsZero() {
		t.Errorf("reminders %d, marked %v", h.count("mail_reminders"), rec.GetDateTime("remindedAt"))
	}
}

func TestAReminderFromTheSendIsFoundByMessageID(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th, p := h.threadBySubject("Plans"), h.adminP()
	msg := h.message("Plans")
	col, err := h.app.FindCollectionByNameOrId("outbox")
	if err != nil {
		t.Fatal(err)
	}
	out := core.NewRecord(col)
	out.Set("account", h.acc.Id)
	out.Set("user", h.jelle.Id)
	out.Set("messageId", msg.GetString("messageId"))
	out.Set("subject", "Plans")
	out.Set("state", "waiting")
	out.Set("undoUntil", time.Now().Add(time.Minute).UTC())
	if err := h.app.Save(out); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.SetReminder(p, ReminderInput{Outbox: out.Id, Due: at(24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	list, err := h.svc.ListReminders(p)
	if err != nil || len(list) != 1 || list[0].Thread.ID != th.Id {
		t.Fatalf("reminders = %+v %v", list, err)
	}
	if _, err := h.svc.SetReminder(h.person(h.mila), ReminderInput{Outbox: out.Id, Due: at(time.Hour)}); err == nil {
		t.Error("another person set a reminder on Jelle's sent mail")
	}
}

func TestOnlyTheAccountsPeopleRemind(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th := h.threadBySubject("Plans")
	_, err := h.svc.SetReminder(h.person(h.mila), ReminderInput{Thread: th.Id, Due: at(time.Hour)})
	var apiErr *router.ApiError
	if !errors.As(err, &apiErr) || (apiErr.Status != http.StatusNotFound && apiErr.Status != http.StatusForbidden) {
		t.Errorf("Mila set a reminder on Jelle's thread: %v", err)
	}
}

func TestDueRemindersUseTheIndex(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	var plan []struct {
		Detail string `db:"detail"`
	}
	if err := h.app.DB().NewQuery("EXPLAIN QUERY PLAN SELECT * FROM mail_reminders WHERE due <= '2026-11-30' ORDER BY due LIMIT 200").All(&plan); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range plan {
		if strings.Contains(r.Detail, "idx_mail_reminders_due") {
			found = true
		}
	}
	if !found {
		t.Errorf("the due list does not use its index: %+v", plan)
	}
}

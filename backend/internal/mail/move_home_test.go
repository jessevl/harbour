// @file move_home_test.go
// @description Tests "Move to Home mailbox" against two in-memory providers (Jelle's own box and the Home mailbox): the thread's messages arrive in the Home Inbox with their flags and original dates, the originals go to Trash and both indexes follow; a retry makes no duplicates (by the ledger and, once the Home index holds the copies, by Message-ID); a failing Home provider leaves the originals where they are; another adult, a kid, a Home thread and a household without a Home mailbox are refused; Undo puts everything back once; the bulk `home` action moves several threads.
package mail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
)

// homeHarness is a harness whose service reaches both Jelle's box and a Home mailbox's.
type homeHarness struct {
	*harness
	homeBox *memsrc.Box
	home    *core.Record
}

func newHomeHarness(t *testing.T) *homeHarness {
	t.Helper()
	h := newHarness(t, Config{Poll: time.Hour})
	hb := memsrc.New("home@mail.test", testPassword)
	h.svc = New(h.app, Deps{Dial: memsrc.Dialers(h.box, hb), Config: Config{Poll: time.Hour}, Cards: h.cards})
	t.Cleanup(h.svc.pub.stop)
	h.svc.SetEmitter(func(string, any, func(*core.Record) bool) {})
	return &homeHarness{harness: h, homeBox: hb}
}

// startBoth adds the Home mailbox, runs the workers and waits until both accounts hold n threads in their Inbox.
func (h *homeHarness) startBoth(personal int) {
	h.t.Helper()
	h.home = h.addAccount("", "home@mail.test", testPassword)
	h.start()
	h.waitState("ok")
	h.waitIndexed(personal)
	h.eventually(10*time.Second, "the Home mailbox to be indexed", func() bool {
		r, err := h.app.FindRecordById("mail_accounts", h.home.Id)
		return err == nil && r.GetString("state") == "ok"
	})
}

func (h *homeHarness) homeThreads() int {
	n := 0
	_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_threads WHERE account = {:a} AND inbox = TRUE").Bind(map[string]any{"a": h.home.Id}).Row(&n)
	return n
}

func (h *homeHarness) homeMessages() int {
	n := 0
	_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_messages WHERE account = {:a}").Bind(map[string]any{"a": h.home.Id}).Row(&n)
	return n
}

// twoMessageThread delivers a question (read and starred) and its answer.
func (h *homeHarness) twoMessageThread() {
	d1 := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	h.box.Deliver("INBOX", rawMail(mailSpec{from: "koos@x.test", subject: "Plans", id: "p1@x.test", date: d1}), mailsrc.Flags{Seen: true, Flagged: true})
	h.box.Deliver("INBOX", rawMail(mailSpec{from: "koos@x.test", subject: "Re: Plans", id: "p2@x.test", inReplyTo: "p1@x.test", refs: "p1@x.test", date: d1.Add(time.Hour)}), mailsrc.Flags{})
}

func TestMoveToHomeCopiesThenTrashes(t *testing.T) {
	h := newHomeHarness(t)
	h.twoMessageThread()
	h.startBoth(2)
	ctx, p := context.Background(), h.adminP()
	th := h.threadBySubject("Plans")
	res, err := h.svc.MoveToHome(ctx, p, th.Id)
	if err != nil {
		t.Fatal(err)
	}
	if res.Moved != 2 || res.Undo == "" {
		t.Fatalf("result = %+v", res)
	}
	if h.homeBox.Count("INBOX") != 2 || h.box.Count("INBOX") != 0 || h.box.Count("Trash") != 2 {
		t.Errorf("home inbox %d, own inbox %d, own trash %d", h.homeBox.Count("INBOX"), h.box.Count("INBOX"), h.box.Count("Trash"))
	}
	// The own index follows: nothing of the thread is in the Inbox any more.
	if cur, err := h.app.FindRecordById("mail_threads", th.Id); err == nil && cur.GetBool("inbox") {
		t.Error("the thread is still in Jelle's Inbox")
	}
	// The Home index follows the next sync: Mila reads it in the Inbox, with the original dates.
	h.eventually(10*time.Second, "the thread in the Home Inbox", func() bool { return h.homeThreads() == 1 && h.homeMessages() == 2 })
	var seen, starred int
	_ = h.app.DB().NewQuery("SELECT COALESCE(SUM(seen), 0), COALESCE(SUM(flagged), 0) FROM mail_messages WHERE account = {:a}").Bind(map[string]any{"a": h.home.Id}).Row(&seen, &starred)
	if seen != 1 || starred != 1 {
		t.Errorf("flags kept: seen %d, flagged %d, want one each", seen, starred)
	}
	l, err := h.svc.ListBox(h.person(h.mila), "inbox", listOpts{chip: ChipAll, limit: 50})
	if err != nil || len(l.Threads) != 1 || l.Threads[0].Subject != "Plans" || l.Threads[0].Count != 2 {
		t.Fatalf("Mila's Inbox = %+v %v", l.Threads, err)
	}
	m, err := h.app.FindFirstRecordByFilter("mail_messages", "account = {:a} && subject = 'Plans'", map[string]any{"a": h.home.Id})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.GetDateTime("date").Time().UTC(); !got.Equal(time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("the copy's date = %s, want the original", got)
	}
}

func TestMoveToHomeRetryMakesNoDuplicates(t *testing.T) {
	h := newHomeHarness(t)
	h.twoMessageThread()
	h.startBoth(2)
	ctx, p := context.Background(), h.adminP()
	th := h.threadBySubject("Plans")
	if _, err := h.svc.MoveToHome(ctx, p, th.Id); err != nil {
		t.Fatal(err)
	}
	h.eventually(10*time.Second, "the copies to be indexed", func() bool { return h.homeMessages() == 2 })
	putBack := func() {
		t.Helper()
		inbox, _ := h.svc.roleFolder(h.acc.Id, mailsrc.RoleInbox)
		trash, _ := h.svc.roleFolder(h.acc.Id, mailsrc.RoleTrash)
		msgs, err := h.app.FindRecordsByFilter("mail_messages", "folder = {:f}", "", 0, 0, map[string]any{"f": trash.Id})
		if err != nil || len(msgs) != 2 {
			t.Fatalf("trash rows = %d %v", len(msgs), err)
		}
		if err := h.svc.moveMessagesTo(ctx, h.acc, msgs, inbox); err != nil {
			t.Fatal(err)
		}
	}
	// An interrupted move: the originals are back in the Inbox, the copies are at Home. The ledger knows them.
	putBack()
	res, err := h.svc.MoveToHome(ctx, p, th.Id)
	if err != nil || res.Already != 2 {
		t.Fatalf("retry by ledger: %+v %v", res, err)
	}
	if h.homeBox.Count("INBOX") != 2 || h.box.Count("Trash") != 2 {
		t.Errorf("after the retry: home inbox %d, trash %d", h.homeBox.Count("INBOX"), h.box.Count("Trash"))
	}
	// The same after a restart (no ledger): the Home index holds the Message-IDs.
	putBack()
	h.svc.homeMoves = homeMoves{}
	res, err = h.svc.MoveToHome(ctx, p, th.Id)
	if err != nil || res.Already != 2 {
		t.Fatalf("retry by Message-ID: %+v %v", res, err)
	}
	if h.homeBox.Count("INBOX") != 2 || h.box.Count("Trash") != 2 {
		t.Errorf("after the second retry: home inbox %d, trash %d", h.homeBox.Count("INBOX"), h.box.Count("Trash"))
	}
}

func TestMoveToHomeFailureAtHomeLeavesTheOriginals(t *testing.T) {
	h := newHomeHarness(t)
	h.twoMessageThread()
	h.startBoth(2)
	h.homeBox.SetFailing(errors.New("quota exceeded"))
	_, err := h.svc.MoveToHome(context.Background(), h.adminP(), h.threadBySubject("Plans").Id)
	h.homeBox.SetFailing(nil)
	if !isProviderErr(err) {
		t.Fatalf("err = %v, want a ProviderError", err)
	}
	if h.box.Count("INBOX") != 2 || h.box.Count("Trash") != 0 || h.homeBox.Count("INBOX") != 0 {
		t.Errorf("own inbox %d, own trash %d, home inbox %d: nothing may have moved", h.box.Count("INBOX"), h.box.Count("Trash"), h.homeBox.Count("INBOX"))
	}
	if !h.threadBySubject("Plans").GetBool("inbox") {
		t.Error("the thread left the Inbox")
	}
}

func TestMoveToHomeWhoMay(t *testing.T) {
	h := newHomeHarness(t)
	h.twoMessageThread()
	h.startBoth(2)
	ctx := context.Background()
	th := h.threadBySubject("Plans")
	for name, who := range map[string]*core.Record{"another adult": h.mila, "a kid": h.nina} {
		if _, err := h.svc.MoveToHome(ctx, h.person(who), th.Id); err == nil {
			t.Errorf("%s moved Jelle's thread", name)
		}
	}
	if h.box.Count("INBOX") != 2 || h.homeBox.Count("INBOX") != 0 {
		t.Error("a refused move changed a mailbox")
	}
	// A Home mailbox thread is already there.
	h.homeBox.Deliver("INBOX", rawMail(mailSpec{from: "bank@x.test", to: "home@mail.test", subject: "Statement", id: "s1@x.test"}), mailsrc.Flags{})
	h.svc.SyncNow(h.home.Id)
	h.eventually(10*time.Second, "the Home thread", func() bool { return h.homeThreads() == 1 })
	ht := h.threadBySubject("Statement")
	if _, err := h.svc.MoveToHome(ctx, h.person(h.mila), ht.Id); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("a Home thread: %v", err)
	}
}

func TestMoveToHomeNeedsAHomeMailbox(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	if _, err := h.svc.MoveToHome(context.Background(), h.adminP(), h.threadBySubject("Plans").Id); err == nil || !strings.Contains(err.Error(), "no Home mailbox") {
		t.Errorf("err = %v, want the missing Home mailbox", err)
	}
	if h.box.Count("INBOX") != 1 {
		t.Error("the message left the Inbox")
	}
}

func TestMoveToHomeLeavesSentAndTrash(t *testing.T) {
	h := newHomeHarness(t)
	h.box.Deliver("Sent", rawMail(mailSpec{from: "jelle@mail.test", to: "koos@x.test", subject: "Re: Plans", id: "p3@x.test", inReplyTo: "p1@x.test", refs: "p1@x.test"}), mailsrc.Flags{Seen: true})
	h.twoMessageThread()
	h.startBoth(3)
	if _, err := h.svc.MoveToHome(context.Background(), h.adminP(), h.threadBySubject("Plans").Id); err != nil {
		t.Fatal(err)
	}
	if h.homeBox.Count("INBOX") != 2 || h.box.Count("Sent") != 1 {
		t.Errorf("home inbox %d, sent %d: the Sent reply stays, the two received messages go", h.homeBox.Count("INBOX"), h.box.Count("Sent"))
	}
	// What is left (only the Sent reply) cannot be moved again.
	if _, err := h.svc.MoveToHome(context.Background(), h.adminP(), h.threadBySubject("Plans").Id); err == nil {
		t.Error("a thread with nothing but Sent and Trash was moved")
	}
}

func TestMoveToHomeUndo(t *testing.T) {
	h := newHomeHarness(t)
	h.twoMessageThread()
	h.startBoth(2)
	ctx, p := context.Background(), h.adminP()
	th := h.threadBySubject("Plans")
	res, err := h.svc.MoveToHome(ctx, p, th.Id)
	if err != nil {
		t.Fatal(err)
	}
	h.eventually(10*time.Second, "the copies to be indexed", func() bool { return h.homeMessages() == 2 })
	if _, err := h.svc.HomeUndo(ctx, h.person(h.mila), th.Id, res.Undo); err == nil {
		t.Error("Mila undid Jelle's move")
	}
	if _, err := h.svc.HomeUndo(ctx, p, th.Id, "not-a-token"); err == nil {
		t.Error("an unknown token undid something")
	}
	if _, err := h.svc.HomeUndo(ctx, p, th.Id, res.Undo); err != nil {
		t.Fatal(err)
	}
	if h.box.Count("INBOX") != 2 || h.box.Count("Trash") != 0 || h.homeBox.Count("INBOX") != 0 {
		t.Errorf("after Undo: own inbox %d, own trash %d, home inbox %d", h.box.Count("INBOX"), h.box.Count("Trash"), h.homeBox.Count("INBOX"))
	}
	if !h.threadBySubject("Plans").GetBool("inbox") {
		t.Error("the thread is not back in the Inbox")
	}
	if h.homeMessages() != 0 {
		t.Errorf("the Home index still holds %d messages", h.homeMessages())
	}
	if _, err := h.svc.HomeUndo(ctx, p, th.Id, res.Undo); err == nil {
		t.Error("a move was undone twice")
	}
	// Moved again after the Undo, it copies again (the ledger forgot the copies).
	if _, err := h.svc.MoveToHome(ctx, p, th.Id); err != nil || h.homeBox.Count("INBOX") != 2 {
		t.Errorf("move after undo: %v, home inbox %d", err, h.homeBox.Count("INBOX"))
	}
}

func TestBulkHome(t *testing.T) {
	h := newHomeHarness(t)
	h.deliver(mailSpec{from: "a@x.test", subject: "One", id: "one@x.test"})
	h.deliver(mailSpec{from: "b@x.test", subject: "Two", id: "two@x.test"})
	h.startBoth(2)
	ids := []string{h.threadBySubject("One").Id, h.threadBySubject("Two").Id}
	res, err := h.svc.BulkThreads(context.Background(), h.adminP(), bulkInput{IDs: ids, Action: "home"})
	if err != nil || len(res.Failed) != 0 || len(res.Home) != 2 {
		t.Fatalf("bulk: %+v %v", res, err)
	}
	if h.homeBox.Count("INBOX") != 2 || h.box.Count("Trash") != 2 || h.box.Count("INBOX") != 0 {
		t.Errorf("home inbox %d, own trash %d, own inbox %d", h.homeBox.Count("INBOX"), h.box.Count("Trash"), h.box.Count("INBOX"))
	}
}

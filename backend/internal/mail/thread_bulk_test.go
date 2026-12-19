// @file thread_bulk_test.go
// @description Tests the bulk thread action against in-memory providers: threads of the personal account, the Home mailbox and another person's account in one request (access is checked per id), one provider call per account and folder for Archive, Snooze and the star, a provider that refuses failing only its own account's threads, and the bounds of the request.
package mail

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
)

// countingSource counts the calls that the bulk action must batch.
type countingSource struct {
	mailsrc.Source
	moves, flags *atomic.Int32
}

func (c countingSource) Move(ctx context.Context, from mailsrc.Folder, ids []string, to mailsrc.Folder) (map[string]string, error) {
	c.moves.Add(1)
	return c.Source.Move(ctx, from, ids, to)
}

func (c countingSource) SetFlags(ctx context.Context, f mailsrc.Folder, ids []string, set, clr mailsrc.Flags) error {
	c.flags.Add(1)
	return c.Source.SetFlags(ctx, f, ids, set, clr)
}

type bulkWorld struct {
	*harness
	home, other  *memsrc.Box
	moves, flags *atomic.Int32
	personal     []string // thread ids of Jelle's account
	homeIDs      []string // thread ids of the Home mailbox
	milaID       string   // a thread of Mila's own account
}

// newBulkWorld has three threads in Jelle's account, two in the Home mailbox and one in Mila's own account.
func newBulkWorld(t *testing.T) *bulkWorld {
	t.Helper()
	h := newHarness(t, Config{Poll: time.Hour})
	w := &bulkWorld{harness: h, home: memsrc.New("home@mail.test", testPassword), other: memsrc.New("mila@mail.test", testPassword), moves: new(atomic.Int32), flags: new(atomic.Int32)}
	h.addAccount("", "home@mail.test", testPassword)
	h.addAccount(h.mila.Id, "mila@mail.test", testPassword)
	inner := memsrc.Dialers(h.box, w.home, w.other)
	h.svc.deps.Dial.IMAP = func(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
		src, err := inner.IMAP(ctx, a)
		if err != nil {
			return nil, err
		}
		return countingSource{src, w.moves, w.flags}, nil
	}
	for _, s := range []string{"Alpha", "Bravo", "Charlie"} {
		h.deliver(mailSpec{from: strings.ToLower(s) + "@x.test", subject: s, id: s + "@x.test"})
	}
	for _, s := range []string{"Hotel", "India"} {
		w.home.Deliver("INBOX", rawMail(mailSpec{from: strings.ToLower(s) + "@x.test", to: "home@mail.test", subject: s, id: s + "@x.test"}), mailsrc.Flags{})
	}
	w.other.Deliver("INBOX", rawMail(mailSpec{from: "juliet@x.test", to: "mila@mail.test", subject: "Juliet", id: "Juliet@x.test"}), mailsrc.Flags{})
	h.start()
	h.waitIndexed(6)
	h.eventually(10*time.Second, "every thread in an Inbox", func() bool {
		n := 0
		_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_threads WHERE inbox = TRUE").Row(&n)
		return n == 6
	})
	for _, s := range []string{"Alpha", "Bravo", "Charlie"} {
		w.personal = append(w.personal, h.threadBySubject(s).Id)
	}
	for _, s := range []string{"Hotel", "India"} {
		w.homeIDs = append(w.homeIDs, h.threadBySubject(s).Id)
	}
	w.milaID = h.threadBySubject("Juliet").Id
	return w
}

func TestBulkArchiveCallsTheProviderOncePerAccountAndFolder(t *testing.T) {
	w := newBulkWorld(t)
	ids := append(append([]string{}, w.personal...), w.homeIDs...)
	ids = append(ids, w.milaID, "nosuchthread0000")
	res, err := w.svc.BulkThreads(context.Background(), w.adminP(), bulkInput{IDs: ids, Action: "archive"})
	if err != nil {
		t.Fatal(err)
	}
	if got := w.moves.Load(); got != 2 {
		t.Errorf("%d provider moves for two accounts with one Inbox each, want 2", got)
	}
	if len(res.Threads) != 5 || len(res.Failed) != 2 {
		t.Fatalf("threads %d, failed %+v", len(res.Threads), res.Failed)
	}
	for _, f := range res.Failed {
		if f.ID != w.milaID && f.ID != "nosuchthread0000" {
			t.Errorf("failed: %+v", f)
		}
		if f.Error == "" || strings.Contains(f.Error, "mila@mail.test") {
			t.Errorf("failure words: %q", f.Error)
		}
	}
	if w.box.Count("INBOX") != 0 || w.box.Count("Archive") != 3 || w.home.Count("Archive") != 2 || w.other.Count("INBOX") != 1 {
		t.Errorf("personal inbox %d archive %d, home archive %d, Mila's inbox %d", w.box.Count("INBOX"), w.box.Count("Archive"), w.home.Count("Archive"), w.other.Count("INBOX"))
	}
	for _, v := range res.Threads {
		if v.Inbox {
			t.Errorf("thread %s is still in the Inbox", v.ID)
		}
	}
	// Archive of what is not in the Inbox moves nothing and asks the provider for nothing.
	w.moves.Store(0)
	if res, err = w.svc.BulkThreads(context.Background(), w.adminP(), bulkInput{IDs: w.personal, Action: "archive"}); err != nil || len(res.Failed) != 0 || w.moves.Load() != 0 {
		t.Errorf("archiving archived mail: %+v %v, %d moves", res.Failed, err, w.moves.Load())
	}
	// Back to the Inbox is one call as well.
	if res, err = w.svc.BulkThreads(context.Background(), w.adminP(), bulkInput{IDs: w.personal, Action: "unarchive"}); err != nil || len(res.Failed) != 0 || w.moves.Load() != 1 || w.box.Count("INBOX") != 3 {
		t.Errorf("unarchive: %+v %v, %d moves, inbox %d", res.Failed, err, w.moves.Load(), w.box.Count("INBOX"))
	}
}

func TestBulkProviderRefusalFailsOnlyThatAccount(t *testing.T) {
	w := newBulkWorld(t)
	w.home.SetFailing(errors.New("mailbox is read-only"))
	ids := append(append([]string{}, w.personal...), w.homeIDs...)
	res, err := w.svc.BulkThreads(context.Background(), w.adminP(), bulkInput{IDs: ids, Action: "trash"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Threads) != 3 || len(res.Failed) != 2 {
		t.Fatalf("threads %d, failed %+v", len(res.Threads), res.Failed)
	}
	for _, f := range res.Failed {
		if f.ID != w.homeIDs[0] && f.ID != w.homeIDs[1] || !strings.Contains(f.Error, "provider") || strings.Contains(f.Error, "read-only") {
			t.Errorf("failed: %+v", f)
		}
	}
	if w.box.Count("Trash") != 3 || w.box.Count("INBOX") != 0 {
		t.Errorf("personal trash %d inbox %d", w.box.Count("Trash"), w.box.Count("INBOX"))
	}
}

func TestBulkFlagsSnoozeAndChip(t *testing.T) {
	w := newBulkWorld(t)
	ctx, p := context.Background(), w.adminP()
	yes := true
	res, err := w.svc.BulkThreads(ctx, p, bulkInput{IDs: w.personal, Action: "flags", Flagged: &yes})
	if err != nil || len(res.Failed) != 0 || len(res.Threads) != 3 {
		t.Fatalf("star: %+v %v", res, err)
	}
	if got := w.flags.Load(); got != 1 {
		t.Errorf("%d provider flag calls for three threads in one folder, want 1", got)
	}
	for _, v := range res.Threads {
		if !v.Flagged {
			t.Errorf("thread %s is not starred", v.ID)
		}
	}
	no := false
	if res, err = w.svc.BulkThreads(ctx, p, bulkInput{IDs: w.personal, Action: "flags", Seen: &no}); err != nil || len(res.Failed) != 0 {
		t.Fatalf("unread: %+v %v", res, err)
	}
	if _, err := w.svc.BulkThreads(ctx, p, bulkInput{IDs: w.personal, Action: "flags"}); err == nil {
		t.Error("flags without seen or flagged was accepted")
	}

	w.moves.Store(0)
	at := time.Now().Add(3 * time.Hour).Format(time.RFC3339)
	res, err = w.svc.BulkThreads(ctx, p, bulkInput{IDs: w.personal, Action: "snooze", Until: &at})
	if err != nil || len(res.Failed) != 0 || len(res.Threads) != 3 {
		t.Fatalf("snooze: %+v %v", res, err)
	}
	if w.moves.Load() != 1 || w.box.Count("Snoozed") != 3 || w.box.Count("INBOX") != 0 {
		t.Errorf("%d moves, snoozed %d, inbox %d", w.moves.Load(), w.box.Count("Snoozed"), w.box.Count("INBOX"))
	}
	for _, v := range res.Threads {
		if v.SnoozedUntil == "" || v.Inbox {
			t.Errorf("thread %s: until %q inbox %v", v.ID, v.SnoozedUntil, v.Inbox)
		}
	}
	rec, _ := w.app.FindRecordById("mail_threads", w.personal[0])
	if rec.GetString("snoozedBy") != w.jelle.Id || rec.GetString("snoozedFrom") == "" {
		t.Errorf("snoozedBy %q from %q", rec.GetString("snoozedBy"), rec.GetString("snoozedFrom"))
	}
	// A null time wakes them again.
	if res, err = w.svc.BulkThreads(ctx, p, bulkInput{IDs: w.personal, Action: "snooze"}); err != nil || len(res.Failed) != 0 || w.box.Count("INBOX") != 3 {
		t.Errorf("wake: %+v %v, inbox %d", res.Failed, err, w.box.Count("INBOX"))
	}

	res, err = w.svc.BulkThreads(ctx, p, bulkInput{IDs: w.homeIDs, Action: "chip", Chip: ChipUpdates})
	if err != nil || len(res.Failed) != 0 {
		t.Fatalf("chip: %+v %v", res.Failed, err)
	}
	for _, v := range res.Threads {
		if v.Chip != ChipUpdates {
			t.Errorf("thread %s is under %q", v.ID, v.Chip)
		}
	}
}

func TestBulkMoveToAFolderAndTheBounds(t *testing.T) {
	w := newBulkWorld(t)
	ctx, p := context.Background(), w.adminP()
	folder := w.makeFolder("Plans")
	res, err := w.svc.BulkThreads(ctx, p, bulkInput{IDs: append(append([]string{}, w.personal...), w.homeIDs[0]), Action: "move", Folder: folder.Id})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Threads) != 3 || len(res.Failed) != 1 || res.Failed[0].ID != w.homeIDs[0] || w.box.Count("Plans") != 3 {
		t.Errorf("move: threads %d failed %+v plans %d", len(res.Threads), res.Failed, w.box.Count("Plans"))
	}
	many := make([]string, 101)
	for i := range many {
		many[i] = "x"
	}
	past := time.Now().Add(-time.Hour).Format(time.RFC3339)
	for name, in := range map[string]bulkInput{
		"none":            {Action: "archive"},
		"101":             {IDs: many, Action: "archive"},
		"unknown action":  {IDs: w.personal, Action: "delete"},
		"move to nowhere": {IDs: w.personal, Action: "move"},
		"snooze past":     {IDs: w.personal, Action: "snooze", Until: &past},
		"bad chip":        {IDs: w.personal, Action: "chip", Chip: "needs-you"},
	} {
		if _, err := w.svc.BulkThreads(ctx, p, in); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

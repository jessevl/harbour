// @file worker_recover_test.go
// @description Tests that sync recovers by itself, against the in-memory provider: a worker that panics leaves the supervisor's map and is started again with its account saying what happened; a folder that always fails is skipped with a backoff while the others and IDLE go on (the account stays `ok` and names it), unless it is the Inbox; a closed IDLE connection reopens quietly and syncs only the Inbox; a watch that cannot be reopened fails the account; fetch-ahead leaves big messages alone; opening a message shares one fetch between callers.
package mail

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// faults are what a test breaks in its faultySources: Sync panics while panicking is set, and Fetch waits for gate to
// close while one is set.
type faults struct {
	panicking atomic.Bool
	gate      atomic.Pointer[chan struct{}]
}

// faultySource wraps a Source with faults.
type faultySource struct {
	mailsrc.Source
	f *faults
}

func (s *faultySource) Sync(ctx context.Context, fo mailsrc.Folder, since mailsrc.SyncState, window time.Time, limit int) (mailsrc.Changes, error) {
	if s.f.panicking.Load() {
		panic("a bug in the sync")
	}
	return s.Source.Sync(ctx, fo, since, window, limit)
}

func (s *faultySource) Fetch(ctx context.Context, fo mailsrc.Folder, id string) ([]byte, error) {
	if g := s.f.gate.Load(); g != nil {
		<-*g
	}
	return s.Source.Fetch(ctx, fo, id)
}

// faulty makes the harness dial faultySources; call it before start.
func (h *harness) faulty() *faults {
	f := &faults{}
	dial := h.svc.deps.Dial.IMAP
	h.svc.deps.Dial.IMAP = func(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
		src, err := dial(ctx, a)
		if err != nil {
			return nil, err
		}
		return &faultySource{Source: src, f: f}, nil
	}
	return f
}

// recordStates records every state the account's row is saved with from now on.
func (h *harness) recordStates() func() []string {
	var mu sync.Mutex
	var states []string
	h.app.OnRecordAfterUpdateSuccess("mail_accounts").BindFunc(func(e *core.RecordEvent) error {
		mu.Lock()
		states = append(states, e.Record.GetString("state"))
		mu.Unlock()
		return e.Next()
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), states...)
	}
}

func (h *harness) accountError() string {
	r, err := h.app.FindRecordById("mail_accounts", h.acc.Id)
	if err != nil {
		h.t.Fatal(err)
	}
	return r.GetString("error")
}

func (h *harness) workers() int {
	h.sup.mu.Lock()
	defer h.sup.mu.Unlock()
	return len(h.sup.workers)
}

func TestAPanickingWorkerIsStartedAgain(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	f := h.faulty()
	h.start()
	h.waitState("ok")
	f.panicking.Store(true)
	h.sup.SyncNow(h.acc.Id)
	h.eventually(5*time.Second, "the account to say its worker stopped", func() bool { return h.accountError() == panicWords })
	h.waitState("failing")
	f.panicking.Store(false)
	h.waitState("ok")
	if e := h.accountError(); e != "" {
		t.Errorf("error after the restart: %q", e)
	}
	if n := h.workers(); n != 1 {
		t.Errorf("%d workers after the restart, want 1", n)
	}
	// The new worker syncs and watches: new mail arrives.
	h.deliver(mailSpec{from: "wil@x.test", subject: "After the panic", id: "ap@x.test"})
	h.waitIndexed(1)
}

func TestAWorkerOfADeletedAccountIsNotStartedAgain(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	f := h.faulty()
	h.start()
	h.waitState("ok")
	f.panicking.Store(true)
	if err := h.app.Delete(h.acc); err != nil {
		t.Fatal(err)
	}
	h.sup.SyncNow(h.acc.Id) // the worker panics on its next sync, then finds the account gone
	time.Sleep(200 * time.Millisecond)
	if n := h.workers(); n != 0 {
		t.Errorf("%d workers for a deleted account", n)
	}
}

func TestAFolderThatAlwaysFailsIsSkipped(t *testing.T) {
	h := newHarness(t, Config{Poll: 20 * time.Millisecond})
	prev := folderBackoffStart
	folderBackoffStart = 300 * time.Millisecond
	t.Cleanup(func() { folderBackoffStart = prev })
	h.box.Deliver("Trash", rawMail(mailSpec{from: "a@x.test", subject: "In the trash", id: "t@x.test"}), mailsrc.Flags{Seen: true})
	h.box.Deliver("Archive", rawMail(mailSpec{from: "a@x.test", subject: "Archived", id: "ar@x.test"}), mailsrc.Flags{Seen: true})
	h.box.FailFolder("Archive", errors.New("mailsrc: unexpected answer: this folder is virtual"))
	h.start()
	h.eventually(5*time.Second, "the account to name the folder", func() bool {
		return strings.Contains(h.accountError(), "“Archive” could not be read")
	})
	h.waitState("ok")
	if e := h.accountError(); !strings.Contains(e, "this folder is virtual") || !strings.Contains(e, "The other folders are up to date") {
		t.Errorf("error %q", e)
	}
	// The folders after it were read, and IDLE runs.
	h.waitIndexed(1)
	h.message("In the trash")
	h.deliver(mailSpec{from: "wil@x.test", subject: "Still arriving", id: "sa@x.test"})
	h.waitIndexed(2)
	// The failed folder rests while the others are polled.
	trash, archive := h.box.Syncs("Trash"), h.box.Syncs("Archive")
	h.eventually(5*time.Second, "more polls", func() bool { return h.box.Syncs("Trash") >= trash+5 })
	if got := h.box.Syncs("Archive"); got > archive+1 {
		t.Errorf("Archive was tried %d times in 5 polls; it should rest", got-archive)
	}
	// Once the folder can be read again, it is, and the account no longer names it.
	h.box.FailFolder("Archive", nil)
	h.eventually(5*time.Second, "the error to clear", func() bool { return h.accountError() == "" })
	h.waitIndexed(3)
	h.message("Archived")
}

func TestAFailingInboxFailsTheAccount(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.box.FailFolder("INBOX", errors.New("mailsrc: unexpected answer: no such mailbox"))
	h.start()
	h.waitState("failing")
	if e := h.accountError(); !strings.Contains(e, "no such mailbox") {
		t.Errorf("error %q", e)
	}
	h.box.FailFolder("INBOX", nil)
	h.waitState("ok")
}

func TestAClosedIdleReconnectsQuietly(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.start()
	h.waitState("ok")
	h.eventually(2*time.Second, "the watch", func() bool { return h.box.Watching() == 1 })
	states := h.recordStates()
	archive, inbox := h.box.Syncs("Archive"), h.box.Syncs("INBOX")
	h.box.DropWatches(mailsrc.ErrConnect)
	h.deliver(mailSpec{from: "wil@x.test", subject: "While reconnecting", id: "wr@x.test"})
	h.waitIndexed(1)
	h.eventually(2*time.Second, "the watch again", func() bool { return h.box.Watching() == 1 })
	h.deliver(mailSpec{from: "wil@x.test", subject: "After reconnecting", id: "ar@x.test"})
	h.waitIndexed(2)
	if s := states(); len(s) != 0 {
		t.Errorf("the account went through %v; a closed IDLE is quiet", s)
	}
	if got := h.box.Syncs("Archive"); got != archive {
		t.Errorf("Archive synced %d more times; only the Inbox is synced after a reconnect", got-archive)
	}
	if h.box.Syncs("INBOX") <= inbox {
		t.Error("the Inbox was not synced after the reconnect")
	}
}

func TestAWatchThatCannotBeReopenedFailsTheAccount(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.start()
	h.waitState("ok")
	h.eventually(2*time.Second, "the watch", func() bool { return h.box.Watching() == 1 })
	h.box.FailWatch(mailsrc.ErrConnect)
	h.box.DropWatches(mailsrc.ErrConnect)
	h.waitState("failing")
	if e := h.accountError(); !strings.Contains(e, errWatchGaveUp.Error()) {
		t.Errorf("error %q", e)
	}
	h.box.FailWatch(nil)
	h.waitState("ok")
}

func TestFetchAheadLeavesBigMessagesAlone(t *testing.T) {
	h := newHarness(t, Config{Poll: 20 * time.Millisecond})
	body := "Can you bring the costume on Friday? " + strings.Repeat("x", fetchAheadMax)
	big := h.deliver(mailSpec{from: "school@x.test", subject: "Big", body: body, id: "big@x.test"})
	h.deliver(mailSpec{from: "school@x.test", subject: "Small", body: "See you then.", id: "small@x.test"})
	h.start()
	h.waitIndexed(2)
	h.eventually(3*time.Second, "the small one fetched ahead", func() bool { return h.svc.cache.Has(h.message("Small").Id) })
	syncs := h.box.Syncs("INBOX")
	h.eventually(5*time.Second, "more polls", func() bool { return h.box.Syncs("INBOX") >= syncs+5 })
	if n := h.box.Fetches(big); n != 0 {
		t.Errorf("the big message was fetched ahead %d times", n)
	}
	m := h.message("Big")
	if h.svc.cache.Has(m.Id) || m.GetString("extractedAt") != "" {
		t.Errorf("cached %v extractedAt %q", h.svc.cache.Has(m.Id), m.GetString("extractedAt"))
	}
	// Opening it still works.
	raw, err := h.svc.MessageRaw(context.Background(), m)
	if err != nil || len(raw) < fetchAheadMax {
		t.Fatalf("open: %d bytes, %v", len(raw), err)
	}
	if !h.svc.cache.Has(m.Id) {
		t.Error("an opened message is cached")
	}
}

func TestOpeningShareOneFetch(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	id := h.deliver(mailSpec{from: "school@x.test", subject: "Letter", id: "l@x.test"})
	f := h.faulty()
	h.start()
	h.waitIndexed(1)
	h.eventually(3*time.Second, "the fetch-ahead", func() bool { return h.box.Fetches(id) > 0 })
	h.waitFirstSync() // the fetched body is in the cache by then, not on its way
	m := h.message("Letter")
	h.svc.cache.Delete(m.Id)
	before := h.box.Fetches(id)

	gate := make(chan struct{})
	f.gate.Store(&gate)
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := h.svc.MessageRaw(context.Background(), m)
			errs <- err
		}()
	}
	time.Sleep(50 * time.Millisecond) // let them all ask
	close(gate)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := h.box.Fetches(id) - before; n != 1 {
		t.Errorf("%d fetches for five callers at once, want 1", n)
	}
}

// A person's request (Check now, a folder indexed again) tries a folder that rests after a failure at once, instead of
// leaving it until its backoff ends.
func TestSyncNowTriesARestingFolderAgain(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.box.FailFolder("Archive", errors.New("mailsrc: unexpected answer: try later"))
	h.start()
	h.eventually(5*time.Second, "the account to name the folder", func() bool {
		return strings.Contains(h.accountError(), "“Archive” could not be read")
	})
	h.box.FailFolder("Archive", nil)
	archive := h.box.Syncs("Archive")
	h.sup.SyncNow(h.acc.Id)
	h.eventually(2*time.Second, "Archive to be tried again", func() bool { return h.box.Syncs("Archive") > archive })
	h.eventually(2*time.Second, "the error to clear", func() bool { return h.accountError() == "" })
}

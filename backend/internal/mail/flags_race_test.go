// @file flags_race_test.go
// @description Tests that a sync which read a message's flags before the person starred the thread cannot write the old flags back over the star: the sync's Sync is held open while SetThreadFlags runs.
package mail

import (
	"context"
	"testing"
	"time"

	"harbour/internal/mailsrc"
)

// heldSync is a Source whose Sync answers from the provider at once and then waits for release before returning, so
// the caller acts on what it read after the provider has moved on.
type heldSync struct {
	mailsrc.Source
	read    chan struct{}
	release chan struct{}
}

func (h *heldSync) Sync(ctx context.Context, f mailsrc.Folder, since mailsrc.SyncState, window time.Time, limit int) (mailsrc.Changes, error) {
	ch, err := h.Source.Sync(ctx, f, since, window, limit)
	close(h.read)
	<-h.release
	return ch, err
}

func TestStaleFlagSyncDoesNotUndoTheStar(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	h.sup.cancel() // no worker of its own: the test runs the one sync
	h.sup.wg.Wait()
	ctx, p := context.Background(), h.adminP()
	th, m := h.threadBySubject("Plans"), h.message("Plans")

	// The person opens the thread elsewhere: the provider marks it read, which the next sync reports as a flag change.
	h.box.SetFlags("INBOX", m.GetString("providerId"), mailsrc.Flags{Seen: true})

	src, err := h.svc.openSource(ctx, h.acc)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	held := &heldSync{Source: src, read: make(chan struct{}), release: make(chan struct{})}
	cenv, err := h.svc.loadClassifyEnv(h.app, h.acc)
	if err != nil {
		t.Fatal(err)
	}
	inbox, err := h.svc.inboxFolder(h.acc.Id)
	if err != nil {
		t.Fatal(err)
	}
	synced := make(chan error, 1)
	go func() {
		_, err := newWorker(h.svc, h.acc.Id).syncFolder(ctx, held, h.acc, inbox, cenv)
		synced <- err
	}()
	<-held.read // the sync holds {seen, not flagged}

	starred := make(chan error, 1)
	go func() {
		yes := true
		_, err := h.svc.SetThreadFlags(ctx, p, th.Id, nil, &yes)
		starred <- err
	}()
	// Unordered, the star is written meanwhile; ordered, it waits for the sync. Either way the sync then goes on.
	select {
	case err := <-starred:
		starred <- err
	case <-time.After(300 * time.Millisecond):
	}
	close(held.release)
	if err := <-synced; err != nil {
		t.Fatalf("sync: %v", err)
	}
	if err := <-starred; err != nil {
		t.Fatalf("star: %v", err)
	}

	if f, _ := h.box.Flags("INBOX", m.GetString("providerId")); !f.Flagged || !f.Seen {
		t.Fatalf("provider flags = %+v", f)
	}
	if got := h.message("Plans"); !got.GetBool("flagged") {
		t.Error("the sync wrote the old flags over the star: the message is not flagged in the index")
	}
	v, err := h.svc.threadViewFor(p, h.threadBySubject("Plans"))
	if err != nil {
		t.Fatal(err)
	}
	if !v.Flagged {
		t.Error("the thread is not starred after the sync")
	}
}

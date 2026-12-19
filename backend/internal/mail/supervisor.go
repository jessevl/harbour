// @file supervisor.go
// @description The sync supervisor: one goroutine per account that keeps the index (worker.go), started on serve, restarted when the account changes and stopped when it is deleted. It implements Observer, so account routes wake and restart workers.
// Used by: internal/server (Start on serve, Stop on terminate), accounts routes (through Observer).
//
// A worker that fails is retried by itself with backoff from 5 seconds to 5 minutes (worker.go). A worker that ends
// while the supervisor runs (it panicked) leaves the map and is started again after a pause with the same backoff; its
// account says so in `error`. A worker whose account was deleted is not started again. With no Dialers (a build without
// mail) Start does nothing.
package mail

import (
	"context"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Supervisor keeps one worker per account.
type Supervisor struct {
	s *Service

	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	workers map[string]*runningWorker
	pauses  map[string]time.Duration // account id -> the pause before its worker is started again after ending
	wg      sync.WaitGroup
}

// panicWords is the account's `error` after its worker stopped unexpectedly.
const panicWords = "Harbour's sync of this account stopped unexpectedly. It starts again by itself."

// workerSteady is how long a worker must have run for its ending to start the pauses from backoffStart again.
const workerSteady = 5 * time.Minute

type runningWorker struct {
	w      *worker
	cancel context.CancelFunc
}

// Start begins the sync workers of every account and registers the supervisor as the Service's Observer. Call Stop to end them.
func (s *Service) Start(parent context.Context) (*Supervisor, error) {
	ctx, cancel := context.WithCancel(parent)
	sup := &Supervisor{s: s, ctx: ctx, cancel: cancel, workers: map[string]*runningWorker{}, pauses: map[string]time.Duration{}}
	s.SetObserver(sup)
	s.pub.reopen()
	// Draft attachments an older server kept in the mail cache move out of it first (draft_files.go).
	if err := s.moveLegacyDraftFiles(); err != nil {
		s.app.Logger().Error("mail: draft attachments are still in mailcache/drafts", "error", err)
	}
	// A restored backup has no mailcache/ but its ledger still lists files: drop those rows (and their word hashes).
	_ = s.cache.Sweep()
	recs, err := s.app.FindAllRecords("mail_accounts")
	if err != nil {
		cancel()
		return nil, err
	}
	for _, r := range recs {
		sup.start(r.Id)
	}
	if s.aiw != nil {
		sup.wg.Add(1)
		go func() {
			defer sup.wg.Done()
			s.aiw.run(ctx)
		}()
	}
	return sup, nil
}

// Stop ends every worker and waits for them.
func (sup *Supervisor) Stop() {
	sup.mu.Lock() // start adds to wg under the lock: after this no worker can begin
	sup.cancel()
	sup.mu.Unlock()
	sup.wg.Wait()
	sup.s.pub.stop()
}

func (sup *Supervisor) start(id string) {
	sup.mu.Lock()
	defer sup.mu.Unlock()
	if sup.ctx.Err() != nil || sup.workers[id] != nil {
		return
	}
	ctx, cancel := context.WithCancel(sup.ctx)
	rw := &runningWorker{w: newWorker(sup.s, id), cancel: cancel}
	sup.workers[id] = rw
	sup.wg.Add(1)
	go func() {
		defer sup.wg.Done()
		started := time.Now()
		panicked := rw.w.run(ctx)
		sup.ended(ctx, id, rw, panicked, time.Since(started))
	}()
}

// ended takes a worker that stopped out of the map. Unless it was stopped (the supervisor or its account's deletion
// cancelled it) or its account is gone, the account's worker is started again after a pause: backoffStart, doubling to
// 5 minutes while workers keep ending within workerSteady. SyncNow or an account change meanwhile starts it at once.
func (sup *Supervisor) ended(ctx context.Context, id string, rw *runningWorker, panicked bool, ran time.Duration) {
	sup.mu.Lock()
	if sup.workers[id] == rw {
		delete(sup.workers, id)
	}
	pause := backoffStart
	if prev, ok := sup.pauses[id]; ok && ran < workerSteady {
		pause = min(prev*2, 5*time.Minute)
	}
	sup.pauses[id] = pause
	sup.mu.Unlock()
	stopped := ctx.Err() != nil
	rw.cancel()
	if stopped {
		return
	}
	if _, err := sup.s.app.FindRecordById("mail_accounts", id); err != nil {
		return // deleted
	}
	if panicked {
		rw.w.setState("failing", panicWords)
	}
	select {
	case <-sup.ctx.Done():
		return
	case <-time.After(pause):
	}
	sup.start(id)
}

// AccountChanged starts the account's worker, or restarts its session so that new credentials and settings apply.
func (sup *Supervisor) AccountChanged(id string) {
	sup.s.pub.forget(id)
	sup.mu.Lock()
	rw := sup.workers[id]
	sup.mu.Unlock()
	if rw == nil {
		sup.start(id)
		return
	}
	poke(rw.w.restart)
}

// AccountDeleted stops the account's worker and removes what the database cascade left on disk.
func (sup *Supervisor) AccountDeleted(id string) {
	sup.s.pub.forget(id)
	sup.mu.Lock()
	rw := sup.workers[id]
	delete(sup.workers, id)
	delete(sup.pauses, id)
	sup.mu.Unlock()
	if rw != nil {
		rw.cancel()
	}
	_ = sup.s.cache.Sweep()
}

// SyncNow wakes the account's worker.
func (sup *Supervisor) SyncNow(id string) {
	sup.mu.Lock()
	rw := sup.workers[id]
	sup.mu.Unlock()
	if rw == nil {
		sup.start(id)
		return
	}
	rw.w.retryAll.Store(true) // a person asked: folders resting after a failure are tried again too
	poke(rw.w.nudge)
}

var _ Observer = (*Supervisor)(nil)

// StartOnServe ties the supervisor to the app: workers start when the server serves and stop when it terminates.
func (s *Service) StartOnServe(app core.App) {
	var sup *Supervisor
	app.OnServe().BindFunc(func(e *core.ServeEvent) error {
		if sup != nil {
			sup.Stop() // a restart serves again: one supervisor at a time
		}
		var err error
		if sup, err = s.Start(context.Background()); err != nil {
			return err
		}
		return e.Next()
	})
	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		if sup != nil {
			sup.Stop()
		}
		s.pub.stop()
		return e.Next()
	})
}

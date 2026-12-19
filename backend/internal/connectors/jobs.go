// @file jobs.go
// @description Job registration: connector-sync (one check, concurrency 2 in total, background work that never takes the last worker, 15 minutes at most), connector-move and connector-mode, and the notifier that queues a push two seconds after a person writes to a connected collection.
// Used by: internal/server (wiring).
//
// A check is one job per connector (Target is the connector id; a pending job collapses a second request). Provider
// failures are the connector's state, not the job's: the handler returns nil for them so the job queue does not retry on
// top of the connector's own backoff.
package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/jobs"
)

// SyncTimeout is the deadline of one check: a first import of a big account fits in it; what a check stored before it
// stays, and the next check goes on from there.
const SyncTimeout = 15 * time.Minute

// PushDelay is how long after a write in Harbour the push is queued, so a burst of edits is one check.
const PushDelay = 2 * time.Second

// RegisterJobs registers the job types of the connectors.
func RegisterJobs(m *jobs.Manager, r *Registry) {
	// Priority -1: background work, which never takes the last free worker (jobs.Options.Priority), so mail-send does not
	// wait behind a first import or a slow server. The timeouts bound a run; Sync reschedules after one like any failure.
	m.Register(JobSync, r.runSync, jobs.Options{Concurrency: 2, MaxAttempts: 1, Priority: -1, Timeout: SyncTimeout})
	m.Register(JobMove, r.runMove, jobs.Options{Concurrency: 1, MaxAttempts: 3, Priority: -1, Timeout: 30 * time.Minute})
	m.Register(JobMode, r.runMode, jobs.Options{Concurrency: 1, MaxAttempts: 2, Priority: -1, Timeout: 15 * time.Minute})
}

func (r *Registry) runSync(ctx context.Context, job jobs.Job) (err error) {
	// MaxAttempts is 1: the connector schedules its own next check. Whatever ends this run early (a database error, a
	// panic) must therefore queue one, or the polling stops until a restart.
	defer func() {
		if p := recover(); p != nil {
			r.app.Logger().Error("connector job panicked", "connector", job.Target, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			r.retryLater(ctx, job.Target)
			err = fmt.Errorf("connector %s: the check stopped unexpectedly: %v", job.Target, p)
		}
	}()
	var pl struct {
		Manual bool `json:"manual"`
	}
	if job.Payload != "" {
		_ = json.Unmarshal([]byte(job.Payload), &pl)
	}
	rec, err := r.load(job.Target)
	if errors.Is(err, ErrNoConnector) {
		return nil
	}
	if err != nil {
		r.retryLater(ctx, job.Target)
		return err
	}
	if rec.GetString("state") == "revoked" && rec.GetString("provider") != "ics" {
		return nil // stops until reconnected; a feed has no sign-in and is always checked (Sync)
	}
	if !pl.Manual && !withinSchedule(r.Now(), scheduleOf(rec), r.zone()) {
		r.reschedule(ctx, rec, 0) // outside the work-day window: the next check is the window's start
		return nil
	}
	if _, err := r.Sync(ctx, job.Target); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			return err
		}
		return nil // recorded as the connector's state
	}
	return nil
}

// Notifier wraps the store's notifier: a write by a person to a collection of a connector queues a check after PushDelay.
// The connector's own writes are skipped (it is pulling into the collection).
type Notifier struct {
	next calstore.Notifier
	r    *Registry
}

// WrapNotifier returns a notifier that passes everything to next and queues pushes for connected collections.
func (r *Registry) WrapNotifier(next calstore.Notifier) calstore.Notifier {
	return &Notifier{next: next, r: r}
}

// Changed implements calstore.Notifier.
func (n *Notifier) Changed(collectionID string, modseq int64, changed, removed []string) {
	n.next.Changed(collectionID, modseq, changed, removed)
	if n.r.isPulling(collectionID) {
		return
	}
	var connector, source, computed string
	row := struct {
		Connector string `db:"connector"`
		Source    string `db:"source"`
		Computed  string `db:"computed"`
	}{}
	if err := n.r.app.DB().NewQuery("SELECT connector, source, computed FROM dav_collections WHERE id = {:id}").Bind(map[string]any{"id": collectionID}).One(&row); err != nil {
		return
	}
	connector, source, computed = row.Connector, row.Source, row.Computed
	if connector == "" || source == "ics" || computed != "" {
		return
	}
	n.r.enqueueAt(context.Background(), connector, n.r.Now().Add(PushDelay), true)
}

// Rules implements calstore.Notifier.
func (n *Notifier) Rules(collectionID string, ruleEpoch int64) { n.next.Rules(collectionID, ruleEpoch) }

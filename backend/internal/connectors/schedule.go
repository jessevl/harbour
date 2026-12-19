// @file schedule.go
// @description When a connector is checked next: its interval, the work-day window (Monday to Friday, 07:00 to 19:00 in the household's zone), and the job that does the check.
// Used by: sync.go, jobs.go, routes.go.
//
// "Only during work days" skips Saturday, Sunday and the hours outside the window; the first check of a work day runs
// at 07:00. A manual check ("Check now") and a push after a local write ignore the window.
package connectors

import (
	"context"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/jobs"
)

// JobSync is the job type of a check.
const JobSync = "connector-sync"

const (
	workStart = 7
	workEnd   = 19
)

func isWorkday(t time.Time) bool { return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday }

// inWindow reports whether t is inside the work-day window.
func inWindow(t time.Time) bool { return isWorkday(t) && t.Hour() >= workStart && t.Hour() < workEnd }

// intoWindow returns t, or the first moment of the window after it.
func intoWindow(t time.Time) time.Time {
	for i := 0; i < 9; i++ { // a week and a bit: the loop always ends, the cap only guards against a bad zone
		switch {
		case inWindow(t):
			return t
		case isWorkday(t) && t.Hour() < workStart:
			return time.Date(t.Year(), t.Month(), t.Day(), workStart, 0, 0, 0, t.Location())
		default:
			next := t.AddDate(0, 0, 1)
			t = time.Date(next.Year(), next.Month(), next.Day(), workStart, 0, 0, 0, t.Location())
		}
	}
	return t
}

// nextRun is when a connector with this schedule is checked after waiting delay from now.
func nextRun(now time.Time, s Schedule, loc *time.Location, delay time.Duration) time.Time {
	t := now.Add(delay)
	if s.During != "workdays" {
		return t
	}
	return intoWindow(t.In(loc))
}

// withinSchedule reports whether a scheduled check may run now.
func withinSchedule(now time.Time, s Schedule, loc *time.Location) bool {
	return s.During != "workdays" || inWindow(now.In(loc))
}

// reschedule stores nextSyncAt and queues the next check. A revoked connector stops (a feed is revoked only when it
// had a password the feed refused). The check is queued even when the
// row cannot be saved: nextSyncAt is only what the page shows, the job is what keeps the polling going.
func (r *Registry) reschedule(ctx context.Context, rec *core.Record, delay time.Duration) {
	if rec.GetString("state") == "revoked" {
		return
	}
	at := nextRun(r.Now(), scheduleOf(rec), r.zone(), delay)
	r.setTime(rec, "nextSyncAt", at)
	if err := r.app.Save(rec); err != nil {
		r.app.Logger().Warn("connector: could not store the next check", "connector", rec.Id, "error", err.Error())
	}
	r.enqueueAt(ctx, rec.Id, at, false)
}

// retryAfterError is how long a check waits when the connector could not even be read (a database error).
const retryAfterError = 5 * time.Minute

// retryLater queues a check of a connector that could not be loaded, so a passing database error does not end its
// polling. A pending check collapses into it, taking the earlier time.
func (r *Registry) retryLater(ctx context.Context, id string) {
	r.enqueueAt(context.WithoutCancel(ctx), id, r.Now().Add(retryAfterError), false)
}

// enqueueAt queues a check for a connector. A pending check collapses into it, taking the earlier time.
func (r *Registry) enqueueAt(ctx context.Context, id string, at time.Time, manual bool) {
	m := jobs.Get(r.app)
	if m == nil {
		return
	}
	payload := ""
	if manual {
		payload = `{"manual":true}`
	}
	created, err := m.EnqueueSpec(ctx, jobs.Spec{Type: JobSync, Target: id, RunAfter: at, Payload: payload})
	if err != nil || created {
		return
	}
	stamp := at.UTC().Format("2006-01-02 15:04:05.000Z")
	q := "UPDATE jobs SET runAfter = {:at} WHERE type = {:t} AND target = {:id} AND state = 'pending' AND runAfter > {:at}"
	if manual {
		q = "UPDATE jobs SET runAfter = {:at}, payload = '{\"manual\":true}' WHERE type = {:t} AND target = {:id} AND state = 'pending'"
	}
	if _, err := r.app.DB().NewQuery(q).Bind(dbx.Params{"at": stamp, "t": JobSync, "id": id}).Execute(); err != nil {
		return
	}
	m.Poke()
}

// Kick queues a check now ("Check now") that ignores the work-day window.
func (r *Registry) Kick(ctx context.Context, id string) error {
	if _, err := r.load(id); err != nil {
		return err
	}
	if jobs.Get(r.app) == nil {
		return fmt.Errorf("the job queue is not running")
	}
	r.enqueueAt(ctx, id, r.Now(), true)
	return nil
}

// Resume queues a check for every connector that has none pending: at start, so a restart does not stop the polling.
func (r *Registry) Resume(ctx context.Context) error {
	var rows []struct {
		ID string `db:"id"`
	}
	if err := r.app.DB().NewQuery("SELECT id FROM connectors WHERE state != 'revoked' OR provider = 'ics'").All(&rows); err != nil {
		return fmt.Errorf("list connectors: %w", err)
	}
	for _, c := range rows {
		rec, err := r.load(c.ID)
		if err != nil {
			continue
		}
		at := r.timeOf(rec, "nextSyncAt")
		if at.IsZero() || at.Before(r.Now()) {
			at = r.Now()
		}
		r.enqueueAt(ctx, c.ID, at, false)
	}
	return nil
}

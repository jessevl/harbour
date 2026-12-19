// @file zonechange.go
// @description The household-zone job: after PATCH /api/household changed the household's time zone, it rebuilds what was derived from the old zone, with progress for the admin who changed it.
// Used by: internal/server (routes.go wires Start as household.Options.ZoneChanged and registers the job).
//
// What follows the household's zone and how each part catches up:
//   - the care plan's drop-off and pick-up events move to the new zone at the same wall-clock times, and the plan is
//     written again (care.RezonePlanEvents);
//   - the EXDATE;X-HARBOUR-AUTO=TERM lines of term-only events are written again with the closed days of the new zone
//     (calendar.RewriteTermEvents);
//   - the index of every calendar object is rebuilt from its text (calstore.ReindexTimes), so floating events and
//     all-day events are found on their days in the new zone, and the collections where a row changed raise their
//     rule epoch, which tells open screens and phones to read them again.
//
// Events with a time zone of their own keep it (the data rule "times keep their TZID"). Dinners, the Care calendar,
// birthdays, reminders, the work-day window of connectors and every answer that shows days are read with the zone
// as it is on each request, so they need nothing here. The job reads the zone when it runs, never the one asked for,
// so two changes in a row end in the last one, and it can run again at any time with the same result.
package zonechange

import (
	"context"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/care"
	"harbour/internal/jobs"
)

// Job is the type of the job in the jobs table.
const Job = "household-zone"

// Deps are the services the job rebuilds through.
type Deps struct {
	Store *calstore.Store
	Cal   *calendar.Service
	Care  *care.Service
}

// Register adds the job. One runs at a time.
func Register(m *jobs.Manager, d Deps) {
	m.Register(Job, func(ctx context.Context, job jobs.Job) error {
		return Run(ctx, d, func(done, total int) { m.SetProgress(job.ID, done, total) })
	}, jobs.Options{MaxAttempts: 5, Timeout: time.Hour})
}

// Start queues the job through app (the transaction that saves the zone) and returns its id; a job already waiting
// does the work, and its id is returned.
func Start(ctx context.Context, app core.App) (string, error) {
	id := core.GenerateDefaultRandomId()
	var poke func()
	if m := jobs.Get(app); m != nil {
		poke = m.Poke
	}
	created, err := jobs.Enqueue(ctx, app, time.Now(), jobs.Spec{ID: id, Type: Job}, poke)
	if err != nil {
		return "", err
	}
	if created {
		return id, nil
	}
	var waiting string
	err = app.DB().NewQuery("SELECT id FROM jobs WHERE type = {:t} AND target = '' AND state = 'pending' LIMIT 1").Bind(dbx.Params{"t": Job}).Row(&waiting)
	if err != nil {
		return "", fmt.Errorf("find the waiting %s job: %w", Job, err)
	}
	return waiting, nil
}

// Run does the rebuild. progress is told how many calendar objects of the total were read.
func Run(ctx context.Context, d Deps, progress func(done, total int)) error {
	if d.Care != nil {
		if _, err := d.Care.RezonePlanEvents(ctx); err != nil {
			return fmt.Errorf("move the plan's events: %w", err)
		}
	}
	if d.Cal != nil {
		if _, err := d.Cal.RewriteTermEvents(ctx); err != nil {
			return fmt.Errorf("rewrite term days: %w", err)
		}
	}
	changed, err := d.Store.ReindexTimes(ctx, progress)
	if err != nil {
		return err
	}
	return d.Store.BumpRuleEpoch(ctx, changed...)
}

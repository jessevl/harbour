// @file 036a_care_plan_events.go
// @description Migration 036a: drop-offs and pick-ups become ordinary events on the Family calendar.
// A household that already has a care plan (rules or stored handoffs) gets one `care-plan-events` job, which writes
// those events through the care package once the server runs; from then on every care write and a nightly run keep them.
// Used by: the migration runner; the job is handled by internal/care (RegisterJobs). Idempotent; there is no down migration.
//
// The events are written by the job and not here because writing them needs the care engine, and a merged migration
// must not change when the package it would call does (see 016). The job is queued once: a second run finds it, in
// whatever state, and adds nothing.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// carePlanEventsJob is care.JobPlanEvents, copied so this file does not follow the package.
const carePlanEventsJob = "care-plan-events"

func init() {
	m.Register(RunCarePlanEvents, nil)
}

// RunCarePlanEvents applies migration 036a; it is idempotent (the test runs it twice).
func RunCarePlanEvents(app core.App) error {
	jobs, err := app.FindCollectionByNameOrId("jobs")
	if err != nil {
		return fmt.Errorf("find jobs: %w", err)
	}
	has := func(table, where string, params dbx.Params) (bool, error) {
		if _, err := app.FindCollectionByNameOrId(table); err != nil {
			return false, nil // no such table: nothing of it to carry over
		}
		var n int
		if err := app.DB().NewQuery("SELECT COUNT(*) FROM `" + table + "` WHERE " + where).Bind(params).Row(&n); err != nil {
			return false, fmt.Errorf("count %s: %w", table, err)
		}
		return n > 0, nil
	}
	queued, err := has("jobs", "`type` = {:type}", dbx.Params{"type": carePlanEventsJob})
	if err != nil || queued {
		return err
	}
	rules, err := has("care_rules", "1 = 1", nil)
	if err != nil {
		return err
	}
	stored, err := has("handoffs", "1 = 1", nil)
	if err != nil || (!rules && !stored) {
		return err
	}
	rec := core.NewRecord(jobs)
	rec.Set("type", carePlanEventsJob)
	rec.Set("target", "household")
	rec.Set("state", "pending")
	rec.Set("attempts", 0)
	rec.Set("runAfter", "2000-01-01 00:00:00.000Z")
	if err := app.Save(rec); err != nil {
		return fmt.Errorf("queue the care plan events: %w", err)
	}
	return nil
}

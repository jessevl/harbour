// @file 036c_care_plan_siblings.go
// @description Migration 036c: siblings share one drop-off or pick-up event ("Pick up Nina and
// Tim"), and a rule's drop-off and pick-up have their own length. A household whose plan events were written one per
// child gets one more `care-plan-events` job, which regroups them through the care package once the server runs:
// one-off changes stay on dates that still exist (a change to one child alone becomes that day's split event).
// Used by: the migration runner; the job is handled by internal/care (RegisterJobs). Idempotent; there is no down migration.
//
// As in 036a, the events are written by the job and not here, so this file does not follow the care package. The job is
// queued once: a second run finds it (marked by its target) and adds nothing, and a household whose 036a job has not
// run yet needs no second one.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// carePlanSiblingsTarget marks the job this migration queues.
const carePlanSiblingsTarget = "household:siblings"

func init() {
	m.Register(RunCarePlanSiblings, nil)
}

// RunCarePlanSiblings applies migration 036c; it is idempotent (the test runs it twice).
func RunCarePlanSiblings(app core.App) error {
	jobs, err := app.FindCollectionByNameOrId("jobs")
	if err != nil {
		return fmt.Errorf("find jobs: %w", err)
	}
	count := func(table, where string, params dbx.Params) (bool, error) {
		if _, err := app.FindCollectionByNameOrId(table); err != nil {
			return false, nil // no such table: nothing of it to regroup
		}
		var n int
		if err := app.DB().NewQuery("SELECT COUNT(*) FROM `" + table + "` WHERE " + where).Bind(params).Row(&n); err != nil {
			return false, fmt.Errorf("count %s: %w", table, err)
		}
		return n > 0, nil
	}
	queued, err := count("jobs", "`type` = {:type} AND (`target` = {:target} OR `state` = 'pending')", dbx.Params{"type": carePlanEventsJob, "target": carePlanSiblingsTarget})
	if err != nil || queued {
		return err
	}
	rules, err := count("care_rules", "1 = 1", nil)
	if err != nil {
		return err
	}
	stored, err := count("handoffs", "1 = 1", nil)
	if err != nil || (!rules && !stored) {
		return err
	}
	rec := core.NewRecord(jobs)
	rec.Set("type", carePlanEventsJob)
	rec.Set("target", carePlanSiblingsTarget)
	rec.Set("state", "pending")
	rec.Set("attempts", 0)
	rec.Set("runAfter", "2000-01-01 00:00:00.000Z")
	if err := app.Save(rec); err != nil {
		return fmt.Errorf("queue the regrouping of the care plan events: %w", err)
	}
	return nil
}

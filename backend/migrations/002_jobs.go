// @file 002_jobs.go
// @description Migration 002: the `jobs` collection behind internal/jobs.
// Used by: the migration runner, internal/jobs. Idempotent; there is no down migration.
//
// `owner` is the person a job runs for. `type` is free text so a package
// registers its job types without a schema change. No client rules: GET /api/jobs/{id} is how a person follows a job.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunJobs, nil)
}

// RunJobs applies migration 002; it is idempotent (the test runs it twice).
func RunJobs(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("jobs"); err == nil {
		return nil
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	c := core.NewBaseCollection("jobs")
	c.Fields.Add(
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		&core.RelationField{Name: "owner", CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true},
		&core.TextField{Name: "type", Required: true, Max: 100},
		// What the job works on (a message id, a connector id, ...). Together with type it deduplicates pending jobs.
		&core.TextField{Name: "target", Max: 200},
		&core.JSONField{Name: "payload", MaxSize: 100_000},
		&core.SelectField{Name: "state", Required: true, MaxSelect: 1, Values: []string{"pending", "running", "done", "failed"}},
		&core.NumberField{Name: "attempts", OnlyInt: true},
		&core.DateField{Name: "runAfter"},
		&core.TextField{Name: "error", Max: 2_000},
	)
	c.AddIndex("idx_jobs_claim", false, "state, runAfter", "")
	c.AddIndex("idx_jobs_pending_unique", true, "type, target", "state = 'pending'")
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create jobs: %w", err)
	}
	return nil
}

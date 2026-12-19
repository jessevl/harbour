// @file 038b_push_reminders.go
// @description Migration 038b (event reminders by push): `push_reminders` holds one row for each reminder sent to a person (`user`, `object`, `instance`, `at` the alarm time in UTC, `sentAt`), so a reminder rings once however often the job runs. Unique on (user, object, instance, at); indexed on sentAt for the purge.
// Used by: the migration runner; internal/calendar (reminders.go) writes and purges it. Idempotent; there is no down migration.
//
// No API rules: only the reminders job reads and writes it. An event that moved has a new `at`, so it rings again at its new time.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunPushReminders, nil)
}

// RunPushReminders applies migration 038b; it is idempotent (the test runs it twice).
func RunPushReminders(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	_, _, err = careCollection(app, "push_reminders", func(c *core.Collection) error {
		c.Fields.Add(
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "object", Required: true, Max: 200},
			&core.TextField{Name: "instance", Max: 400},
			&core.TextField{Name: "at", Required: true, Max: 40},
			&core.TextField{Name: "sentAt", Required: true, Max: 40},
		)
		c.AddIndex("idx_push_reminders_once", true, "`user`, `object`, `instance`, `at`", "")
		c.AddIndex("idx_push_reminders_sent", false, "`sentAt`", "")
		return nil
	})
	return err
}

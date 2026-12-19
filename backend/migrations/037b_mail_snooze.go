// @file 037b_mail_snooze.go
// @description Migration 037b: `mail_threads` gains `snoozedUntil` (when Harbour wakes the thread), `snoozedBy` (the person who snoozed it), `snoozedFrom` (the id of the folder it came from) and `wokeAt` (when it last woke, for "Back from snooze"), with a partial index on (account, snoozedUntil) over the threads that wait. `mail_folders.role` accepts `snoozed`, and a folder already named Snoozed gets that role and is indexed.
// Used by: the migration runner; mail/snooze.go reads and writes the columns. Idempotent; there is no down migration.
//
// The thread itself lives at the provider, in the account's snooze folder; these columns only remember the time.
package migrations

import (
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailSnooze, nil)
}

// RunMailSnooze applies migration 037b; it is idempotent (the test runs it twice).
func RunMailSnooze(app core.App) error {
	threads, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		return fmt.Errorf("037b needs mail_threads (019): %w", err)
	}
	changed := addFields(threads,
		&core.DateField{Name: "snoozedUntil"},
		&core.TextField{Name: "snoozedBy", Max: 40},
		&core.TextField{Name: "snoozedFrom", Max: 40},
		&core.DateField{Name: "wokeAt"},
	)
	changed = addIndex(threads, "idx_mail_threads_snoozed", "`account`, `snoozedUntil`", "`snoozedUntil` != ''") || changed
	changed = addIndex(threads, "idx_mail_threads_woke", "`account`, `wokeAt`", "`wokeAt` != ''") || changed
	if changed {
		if err := app.Save(threads); err != nil {
			return fmt.Errorf("037b: save mail_threads: %w", err)
		}
	}
	folders, err := app.FindCollectionByNameOrId("mail_folders")
	if err != nil {
		return fmt.Errorf("037b needs mail_folders (018): %w", err)
	}
	if role, ok := folders.Fields.GetByName("role").(*core.SelectField); ok && !slices.Contains(role.Values, "snoozed") {
		role.Values = append(role.Values, "snoozed")
		if err := app.Save(folders); err != nil {
			return fmt.Errorf("037b: save mail_folders: %w", err)
		}
	}
	// A folder already listed as "Snoozed" is the snooze folder from now on, and is indexed.
	if _, err := app.DB().NewQuery("UPDATE mail_folders SET role = 'snoozed', indexed = TRUE WHERE role = '' AND lower(name) = 'snoozed'").Execute(); err != nil {
		return fmt.Errorf("037b: mark snooze folders: %w", err)
	}
	return nil
}

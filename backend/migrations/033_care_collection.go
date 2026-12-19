// @file 033_care_collection.go
// @description Migration 033: the family space's computed `care` calendar (the Care calendar of phones and the week view), made only when missing.
// Used by: the migration runner. Idempotent; there is no down migration.
//
// calstore.EnsureFamilySpace makes the same collection for households created later; this file keeps its own copy
// (see 016) because a merged migration must not change when the package it mirrors does.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunCareCollection, nil)
}

// RunCareCollection applies migration 033; it is idempotent (the test runs it twice).
func RunCareCollection(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("dav_collections"); err != nil {
		return fmt.Errorf("find dav_collections: %w", err)
	}
	_, _, err := ensureCollection(app, "", "calendar", "VEVENT", "care", "Care", "yellow", "computed", "care", 4)
	return err
}

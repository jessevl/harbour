// @file 043h_public_holidays.go
// @description Migration 043h: the family space's computed `holidays` calendar (Public holidays, read-only, the household's country's public holidays), made only when missing.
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
	m.Register(RunPublicHolidays, nil)
}

// RunPublicHolidays applies migration 043h; it is idempotent (the test runs it twice).
func RunPublicHolidays(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("dav_collections"); err != nil {
		return fmt.Errorf("find dav_collections: %w", err)
	}
	_, _, err := ensureCollection(app, "", "calendar", "VEVENT", "public-holidays", "Public holidays", "green", "computed", "holidays", 5)
	return err
}

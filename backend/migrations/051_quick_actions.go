// @file 051_quick_actions.go
// @description Migration 051: `users.quickActions`, the actions a person puts on a mail row (up to four in the desktop row's hover tray, one for each swipe on a phone), kept on the person so every device they sign in on has the same row. Hidden: it is read and changed only through the household endpoints (docs/api/household.md), never the record API.
// Used by: the migration runner; internal/household reads and writes the field. Idempotent; there is no down migration.
//
// Nothing is backfilled: an empty value means the person has not chosen, and the app shows the defaults (frontend
// lib/quickActions.ts), so a later change of the defaults reaches everyone who never chose.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunQuickActions, nil)
}

// RunQuickActions applies migration 051; it is idempotent (the test runs it twice).
func RunQuickActions(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("051: find users: %w", err)
	}
	if !addFields(users, &core.JSONField{Name: "quickActions", Hidden: true, MaxSize: 1000}) {
		return nil
	}
	if err := app.Save(users); err != nil {
		return fmt.Errorf("051: save users: %w", err)
	}
	return nil
}

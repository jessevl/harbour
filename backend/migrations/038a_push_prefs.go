// @file 038a_push_prefs.go
// @description Migration 038a (push in the app): `push_subscriptions` gains `kinds` (JSON list of what the device is told: care, mail, reminder; existing rows keep `["care"]`), `mailAccounts` (JSON list of account ids; empty means every account the person reads) and `preview` (show sender and subject in a mail notice; true for existing rows).
// Used by: the migration runner; internal/push reads and writes the columns. Idempotent; there is no down migration.
//
// The backfill runs only when the columns are added, so a second run never resets what a person chose.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunPushPrefs, nil)
}

// RunPushPrefs applies migration 038a; it is idempotent (the test runs it twice).
func RunPushPrefs(app core.App) error {
	subs, err := app.FindCollectionByNameOrId("push_subscriptions")
	if err != nil {
		return fmt.Errorf("038a needs push_subscriptions (032): %w", err)
	}
	if !addFields(subs,
		&core.JSONField{Name: "kinds", MaxSize: 1000},
		&core.JSONField{Name: "mailAccounts", MaxSize: 20_000},
		&core.BoolField{Name: "preview"},
	) {
		return nil
	}
	if err := app.Save(subs); err != nil {
		return fmt.Errorf("038a: save push_subscriptions: %w", err)
	}
	if _, err := app.DB().NewQuery("UPDATE push_subscriptions SET kinds = '[\"care\"]', mailAccounts = '[]', preview = TRUE").Execute(); err != nil {
		return fmt.Errorf("038a: backfill push_subscriptions: %w", err)
	}
	return nil
}

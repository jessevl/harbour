// @file 050_suite_accounts.go
// @description Migration 050: the account fields Yard-managed Harbour needs. `users.yardSub` (Yard's person id, unique when set) and `users.disabled` (no access: sessions end, device passwords stop, data stays), both Hidden so nobody can set or read them through the record API.
// Used by: internal/suite (people push, sign-in), internal/devices (disabled). Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunSuiteAccounts, nil)
}

// RunSuiteAccounts applies migration 050; it is idempotent (the test runs it twice).
func RunSuiteAccounts(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("050: find users: %w", err)
	}
	changed := false
	if users.Fields.GetByName("yardSub") == nil {
		users.Fields.Add(&core.TextField{Name: "yardSub", Hidden: true, Max: 64})
		changed = true
	}
	if users.Fields.GetByName("disabled") == nil {
		users.Fields.Add(&core.BoolField{Name: "disabled", Hidden: true})
		changed = true
	}
	// Written exactly as the lookup repeats it, so the partial index serves the find by sub.
	users.AddIndex("idx_users_yard_sub", true, "yardSub", "yardSub != ''")
	if changed {
		if err := app.Save(users); err != nil {
			return fmt.Errorf("050: save users: %w", err)
		}
	}
	return nil
}

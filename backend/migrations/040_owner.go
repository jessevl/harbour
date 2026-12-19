// @file 040_owner.go
// @description Migration 040 (accounts contract, Yard's docs/api/suite.md): `users.owner`, a hidden bool that marks the household's owner, the first admin, who is also the PocketBase superuser; a unique partial index keeps it to one person.
// Used by: the migration runner, internal/household (the create hook marks the first admin, the mirror hook keeps the owner's superuser in step). Idempotent: the field and the index are added only when missing, and the backfill runs only while nobody is owner; there is no down migration.
//
// The field is hidden so it never leaves the server, and `users` has no update rule, so only server code and
// superusers write it. Backfill: the first admin by rowid, which is the person the setup claim and the first run made.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunOwner, nil)
}

// RunOwner applies migration 040; it is idempotent (the test runs it twice).
func RunOwner(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	changed := false
	if users.Fields.GetByName("owner") == nil {
		users.Fields.Add(&core.BoolField{Name: "owner", Hidden: true})
		changed = true
	}
	if !hasIndex(users, "idx_users_owner") {
		users.AddIndex("idx_users_owner", true, "`owner`", "`owner` = 1")
		changed = true
	}
	if changed {
		if err := app.Save(users); err != nil {
			return fmt.Errorf("save users: %w", err)
		}
	}
	// The first admin becomes the owner, once.
	if _, err := app.DB().NewQuery(
		"UPDATE users SET owner = 1 WHERE id = (SELECT id FROM users WHERE admin = 1 ORDER BY rowid ASC LIMIT 1) " +
			"AND NOT EXISTS (SELECT 1 FROM users WHERE owner = 1)").Execute(); err != nil {
		return fmt.Errorf("backfill owner: %w", err)
	}
	return nil
}

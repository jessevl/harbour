// @file 031_shares.go
// @description Migration 031: the `shares` collection, one row per sitter link (docs/api/sharing.md). Only the SHA-256 of the token is stored, so a copy of the database holds no working link.
// Used by: the migration runner, internal/share. Idempotent (an existing collection is kept); there is no down migration.
//
// The collection has no API rules: internal/share writes it with its own handlers and checks every request against the
// server's clock. `calendars` and `people` hold ids as JSON; `passwordHash` is bcrypt; `opens` and `lastOpenedAt` are
// bumped with SQL by the public handler.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunShares, nil)
}

// RunShares applies migration 031; it is idempotent (the test runs it twice).
func RunShares(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("shares"); err == nil {
		return nil
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	c := core.NewBaseCollection("shares")
	c.Fields.Add(
		&core.TextField{Name: "name", Required: true, Max: 80},
		&core.TextField{Name: "tokenHash", Required: true, Max: 64},
		&core.DateField{Name: "fromAt", Required: true},
		&core.DateField{Name: "until", Required: true},
		&core.JSONField{Name: "calendars", MaxSize: 20_000},
		&core.BoolField{Name: "care"},
		&core.BoolField{Name: "dinner"},
		&core.TextField{Name: "dinnerNote", Max: 200},
		&core.JSONField{Name: "people", MaxSize: 5_000},
		&core.BoolField{Name: "nearby"},
		&core.TextField{Name: "notes", Max: 2000},
		&core.TextField{Name: "passwordHash", Max: 100},
		&core.RelationField{Name: "createdBy", CollectionId: users.Id, MaxSelect: 1},
		&core.DateField{Name: "revokedAt"},
		&core.NumberField{Name: "opens", OnlyInt: true},
		&core.DateField{Name: "lastOpenedAt"},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	c.AddIndex("idx_shares_token", true, "`tokenHash`", "")
	c.AddIndex("idx_shares_until", false, "`until`", "")
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create shares: %w", err)
	}
	return nil
}

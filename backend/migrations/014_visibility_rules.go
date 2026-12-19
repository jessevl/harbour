// @file 014_visibility_rules.go
// @description Migration 014: `visibility_rules`, the level each viewer gets for a collection, or for all of an owner's collections.
// Used by: the migration runner, internal/visibility, calstore.DeleteCollection (which clears a deleted collection's rules). Idempotent; there is no down migration.
//
// A rule has either a `collection` or an `owner` (an owner's default for all their collections); internal/visibility
// checks that exactly one is set. `viewer` is `user:<id>`, `role:<role>` or one of the later viewer kinds, which resolve to
// hidden until their code exists. No API rules: the visibility endpoints are the only way in.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunVisibilityRules, nil)
}

// RunVisibilityRules applies migration 014; it is idempotent (the test runs it twice).
func RunVisibilityRules(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("visibility_rules"); err == nil {
		return nil
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	cols, err := app.FindCollectionByNameOrId("dav_collections")
	if err != nil {
		return fmt.Errorf("find dav_collections: %w", err)
	}
	c := core.NewBaseCollection("visibility_rules")
	c.Fields.Add(
		&core.RelationField{Name: "collection", CollectionId: cols.Id, MaxSelect: 1, CascadeDelete: true},
		&core.RelationField{Name: "owner", CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true},
		&core.TextField{Name: "viewer", Required: true, Pattern: `^(user:[a-z0-9]{15}|role:(adult|kid|guest|helper)|family-page|sitter)$`},
		&core.SelectField{Name: "level", Required: true, MaxSelect: 1, Values: []string{"hidden", "busy", "busy-place", "titles", "everything"}},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	c.AddIndex("idx_visibility_rules", true, "`collection`, `owner`, `viewer`", "")
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create visibility_rules: %w", err)
	}
	return nil
}

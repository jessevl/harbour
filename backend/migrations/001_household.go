// @file 001_household.go
// @description Migration 001: people on `users`, the `household` collection (one row) and `invitations`.
// Used by: the migration runner, internal/household. Idempotent (existing fields and collections are kept); there is no down migration.
//
// A kid or helper may have no e-mail, so the e-mail field of `users` stops being required. PocketBase's unique index
// on it already ignores empty values (WHERE email != ”). Every collection is locked to clients (no record rules except
// "read yourself" on users): the app reaches households, people and invitations through internal/household's endpoints,
// which decide who sees what.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/dbutils"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// Hues are the ten person colors, in the order the palette lists them. Coral is not a person's color.
var Hues = []string{"gray", "brown", "orange", "yellow", "green", "teal", "blue", "purple", "pink", "red"}

// Roles are what a person is in the household.
var Roles = []string{"adult", "kid", "guest", "helper"}

func init() {
	m.Register(RunHousehold, nil)
}

// RunHousehold applies migration 001; it is idempotent (the test runs it twice).
func RunHousehold(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}

	if email, ok := users.Fields.GetByName(core.FieldNameEmail).(*core.EmailField); ok {
		email.Required = false
	}
	if name, ok := users.Fields.GetByName("name").(*core.TextField); ok {
		name.Required, name.Min, name.Max = true, 1, 100
	}
	for _, f := range []core.Field{
		&core.TextField{Name: "initial", Max: 4},
		&core.SelectField{Name: "hue", Required: true, MaxSelect: 1, Values: Hues},
		&core.SelectField{Name: "role", Required: true, MaxSelect: 1, Values: Roles},
		&core.BoolField{Name: "admin"},
		&core.TextField{Name: "birthDate", Max: 10},
		&core.TextField{Name: "schoolGroup", Max: 100},
		&core.SelectField{Name: "theme", MaxSelect: 1, Values: []string{"light", "dark", "system"}},
		&core.JSONField{Name: "preferences", MaxSize: 100_000},
		&core.TextField{Name: "timezone", Max: 50},
	} {
		if users.Fields.GetByName(f.GetName()) == nil {
			users.Fields.Add(f)
		}
	}
	// E-mail addresses are unique ignoring case, so "Jelle@x.org" and "jelle@x.org" are one person and sign-in finds both.
	if idx, ok := dbutils.FindSingleColumnUniqueIndex(users.Indexes, core.FieldNameEmail); ok {
		users.RemoveIndex(idx.IndexName)
	}
	users.AddIndex("idx_users_email", true, "`email` COLLATE NOCASE", "`email` != ''")
	// A signed-in person may read their own record; everything else goes through the household endpoints.
	self := types.Pointer("id = @request.auth.id")
	users.ListRule, users.ViewRule = self, self
	users.CreateRule, users.UpdateRule, users.DeleteRule = nil, nil, nil
	if err := app.Save(users); err != nil {
		return fmt.Errorf("save users: %w", err)
	}

	if _, err := app.FindCollectionByNameOrId("household"); err != nil {
		c := core.NewBaseCollection("household")
		c.Fields.Add(
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
			&core.TextField{Name: "name", Required: true, Min: 1, Max: 100},
			&core.TextField{Name: "timeZone", Required: true, Max: 64},
			&core.TextField{Name: "publicUrl", Max: 300},
			&core.JSONField{Name: "careHours", MaxSize: 100_000},
			&core.TextField{Name: "dinnerTime", Max: 5},
			&core.JSONField{Name: "settings", MaxSize: 100_000},
		)
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create household: %w", err)
		}
	}

	if _, err := app.FindCollectionByNameOrId("invitations"); err != nil {
		c := core.NewBaseCollection("invitations")
		c.Fields.Add(
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
			&core.RelationField{Name: "person", CollectionId: users.Id, Required: true, MaxSelect: 1, CascadeDelete: true},
			// Only the SHA-256 of the token is stored; the link carries the token itself.
			&core.TextField{Name: "tokenHash", Required: true, Min: 64, Max: 64},
			&core.DateField{Name: "expiresAt", Required: true},
			&core.DateField{Name: "usedAt"},
			&core.RelationField{Name: "invitedBy", CollectionId: users.Id, MaxSelect: 1},
		)
		c.AddIndex("idx_invitations_token", true, "tokenHash", "")
		c.AddIndex("idx_invitations_person", false, "person", "")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create invitations: %w", err)
		}
	}
	return nil
}

// @file 027_connectors.go
// @description Migration 027: `connectors`, one row per provider account a person connected (Microsoft, Google, iCloud, a CalDAV server or an ICS link), with its sealed tokens, sync state, permissions and schedule.
// Used by: the migration runner, internal/connectors. Idempotent (an existing collection is kept); there is no down migration.
//
// The collection has no API rules: the sealed tokens and feed links never leave the server and every read goes through
// internal/connectors (docs/api/connectors.md). `tokens` is base64 of a secrets.Box value with context `connectors/<id>/tokens`.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunConnectors, nil)
}

// RunConnectors applies migration 027; it is idempotent (the test runs it twice).
func RunConnectors(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("connectors"); err == nil {
		return nil
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	c := core.NewBaseCollection("connectors")
	c.Fields.Add(
		&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.SelectField{Name: "provider", Required: true, MaxSelect: 1, Values: []string{"microsoft", "google", "icloud", "caldav", "ics"}},
		&core.TextField{Name: "account", Required: true, Max: 255},
		&core.TextField{Name: "label", Max: 100},
		&core.TextField{Name: "tokens", Max: 20000},
		&core.SelectField{Name: "state", MaxSelect: 1, Values: []string{"connecting", "ok", "syncing", "failing", "revoked"}},
		&core.TextField{Name: "stateWords", Max: 200},
		&core.NumberField{Name: "failCount", OnlyInt: true},
		&core.DateField{Name: "firstFailAt"},
		&core.DateField{Name: "since"},
		&core.DateField{Name: "lastSyncAt"},
		&core.DateField{Name: "lastChangeAt"},
		&core.DateField{Name: "nextSyncAt"},
		&core.JSONField{Name: "permissions", MaxSize: 2000},
		&core.SelectField{Name: "copyMode", MaxSelect: 1, Values: []string{"copy", "live"}},
		&core.SelectField{Name: "newEventsTo", MaxSelect: 1, Values: []string{"family", "account"}},
		&core.JSONField{Name: "schedule", MaxSize: 2000},
		&core.JSONField{Name: "feed", MaxSize: 20000},
		&core.JSONField{Name: "scopes", MaxSize: 2000},
		&core.JSONField{Name: "remotes", MaxSize: 200000},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	c.AddIndex("idx_connectors_account", true, "`user`, `provider`, `account`", "")
	c.AddIndex("idx_connectors_due", false, "`state`, `nextSyncAt`", "")
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create connectors: %w", err)
	}
	return nil
}

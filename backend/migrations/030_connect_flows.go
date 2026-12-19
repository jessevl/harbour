// @file 030_connect_flows.go
// @description Migration 030: `connect_flows` (a sign-in in progress, 15 minutes, its device code or PKCE verifier sealed) and `connector_apps` (the admin's client ID and sealed client secret per provider).
// Used by: the migration runner, internal/connectors. Idempotent (existing collections are kept); there is no down migration.
//
// Neither collection has API rules. `connect_flows.secret` is sealed with context `flows/<id>` and
// `connector_apps.clientSecret` with `apps/<provider>`.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunConnectFlows, nil)
}

// RunConnectFlows applies migration 030; it is idempotent (the test runs it twice).
func RunConnectFlows(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	if _, err := app.FindCollectionByNameOrId("connect_flows"); err != nil {
		c := core.NewBaseCollection("connect_flows")
		c.Fields.Add(
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.SelectField{Name: "provider", Required: true, MaxSelect: 1, Values: []string{"microsoft", "google"}},
			&core.SelectField{Name: "state", MaxSelect: 1, Values: []string{"pending", "done", "expired", "denied", "failed"}},
			&core.TextField{Name: "secret", Max: 4000},
			&core.JSONField{Name: "purpose", MaxSize: 2000},
			&core.TextField{Name: "returnTo", Max: 500},
			&core.TextField{Name: "userCode", Max: 40},
			&core.TextField{Name: "verificationUri", Max: 500},
			&core.NumberField{Name: "interval", OnlyInt: true},
			&core.DateField{Name: "expiresAt"},
			&core.TextField{Name: "connector", Max: 100},
			&core.TextField{Name: "error", Max: 300},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_connect_flows_expires", false, "`expiresAt`", "")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create connect_flows: %w", err)
		}
	}
	if _, err := app.FindCollectionByNameOrId("connector_apps"); err != nil {
		c := core.NewBaseCollection("connector_apps")
		c.Fields.Add(
			&core.SelectField{Name: "provider", Required: true, MaxSelect: 1, Values: []string{"microsoft", "google"}},
			&core.TextField{Name: "clientId", Max: 300},
			&core.TextField{Name: "clientSecret", Max: 4000},
			&core.TextField{Name: "updatedBy", Max: 100},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_connector_apps_provider", true, "`provider`", "")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create connector_apps: %w", err)
		}
	}
	return nil
}

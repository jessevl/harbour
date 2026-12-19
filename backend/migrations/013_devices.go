// @file 013_devices.go
// @description Migration 013: `devices`, the device passwords that phones, Macs and Thunderbird sign in to CalDAV and CardDAV with.
// Used by: the migration runner, internal/devices. Idempotent (an existing collection is kept); there is no down migration.
//
// The collection has no API rules: a hash never leaves the server, and every read and write goes through
// internal/devices (docs/api/devices.md, Data). The `companion` relation points at the device an Only mine row belongs to.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunDevices, nil)
}

// RunDevices applies migration 013; it is idempotent (the test runs it twice).
func RunDevices(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("devices"); err == nil {
		return nil
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	c := core.NewBaseCollection("devices")
	c.Fields.Add(
		&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 100},
		&core.SelectField{Name: "kind", Required: true, MaxSelect: 1, Values: []string{"dav"}},
		&core.SelectField{Name: "platform", Required: true, MaxSelect: 1, Values: []string{"ios", "macos", "android", "thunderbird", "other"}},
		&core.SelectField{Name: "books", Required: true, MaxSelect: 1, Values: []string{"all", "family", "mine"}},
		&core.TextField{Name: "hash"},
		&core.DateField{Name: "lastSeenAt"},
		&core.TextField{Name: "lastClient", Max: 20},
		&core.DateField{Name: "revokedAt"},
		&core.TextField{Name: "setupHash", Max: 64},
		&core.TextField{Name: "setupSealed", Max: 2000},
		&core.DateField{Name: "setupExpiresAt"},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	c.AddIndex("idx_devices_user", false, "`user`, `revokedAt`", "")
	c.AddIndex("idx_devices_setup", false, "`setupHash`", "`setupHash` != ''")
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create devices: %w", err)
	}
	// A relation to the collection itself needs the collection's id, so it is added once the collection exists.
	c, err = app.FindCollectionByNameOrId("devices")
	if err != nil {
		return fmt.Errorf("find devices: %w", err)
	}
	c.Fields.Add(&core.RelationField{Name: "companion", CollectionId: c.Id, MaxSelect: 1, CascadeDelete: true})
	if err := app.Save(c); err != nil {
		return fmt.Errorf("add devices.companion: %w", err)
	}
	return nil
}

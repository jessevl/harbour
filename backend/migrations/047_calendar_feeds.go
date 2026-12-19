// @file 047_calendar_feeds.go
// @description Migration 047: the `calendar_feeds` collection, one row per published calendar link (docs/api/calendars.md, Publish a calendar as a link): the calendar, the level it shows (busy only or full details), the SHA-256 of the secret token, the token sealed so its owner can copy the link again, and when it was revoked. Only the hash is looked up; a copy of the database holds no working link without the server's secret key.
// Used by: the migration runner, internal/share. Idempotent (an existing collection is kept); there is no down migration.
//
// The collection has no API rules: internal/share writes it with its own handlers. The public lookup is by the unique token hash.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunCalendarFeeds, nil)
}

// RunCalendarFeeds applies migration 047; it is idempotent (the test runs it twice).
func RunCalendarFeeds(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("calendar_feeds"); err == nil {
		return nil
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	c := core.NewBaseCollection("calendar_feeds")
	c.Fields.Add(
		&core.TextField{Name: "calendar", Required: true, Max: 40},
		&core.SelectField{Name: "level", Required: true, MaxSelect: 1, Values: []string{"busy", "everything"}},
		&core.TextField{Name: "tokenHash", Required: true, Max: 64},
		&core.TextField{Name: "tokenSealed", Max: 400},
		&core.RelationField{Name: "createdBy", CollectionId: users.Id, MaxSelect: 1},
		&core.DateField{Name: "revokedAt"},
		&core.NumberField{Name: "fetches", OnlyInt: true},
		&core.DateField{Name: "lastFetchedAt"},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	c.AddIndex("idx_calendar_feeds_token", true, "`tokenHash`", "")
	c.AddIndex("idx_calendar_feeds_calendar", false, "`calendar`", "")
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create calendar_feeds: %w", err)
	}
	return nil
}

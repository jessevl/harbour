// @file 010_dav_collections.go
// @description Migration 010: `dav_collections` (calendars, address books and task lists, per person and for the family space) and `dav_collection_prefs`.
// Used by: the migration runner, internal/calstore. Idempotent (an existing collection or table is kept); there is no down migration.
//
// Both tables are locked to clients (no record rules): calstore writes them with SQL and the calendar, contacts and
// dav packages are the only way in. An empty `owner` is the family space. `modseq` is the collection's change counter
// (every write to an object bumps it); `purgedModseq` is the highest modseq whose tombstones were purged; `ruleEpoch`
// rises when a visibility change alters what viewers see without any write.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunDavCollections, nil)
}

// RunDavCollections applies migration 010; it is idempotent (the test runs it twice).
func RunDavCollections(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("dav_collections"); err != nil {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return fmt.Errorf("find users collection: %w", err)
		}
		zero := types.Pointer(0.0)
		c := core.NewBaseCollection("dav_collections")
		c.Fields.Add(
			&core.RelationField{Name: "owner", CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true},
			&core.SelectField{Name: "kind", Required: true, MaxSelect: 1, Values: []string{"calendar", "addressbook", "tasks"}},
			&core.SelectField{Name: "component", Required: true, MaxSelect: 1, Values: []string{"VEVENT", "VTODO", "VCARD"}},
			&core.TextField{Name: "slug", Required: true, Pattern: `^[a-z][a-z0-9-]{0,39}$`},
			&core.TextField{Name: "name", Required: true, Min: 1, Max: 100},
			&core.SelectField{Name: "hue", MaxSelect: 1, Values: Hues},
			&core.TextField{Name: "description", Max: 1000},
			&core.SelectField{Name: "source", Required: true, MaxSelect: 1, Values: []string{"local", "computed", "ics", "graph", "google", "icloud"}},
			&core.TextField{Name: "computed", Max: 20},
			&core.BoolField{Name: "work"},
			&core.BoolField{Name: "leaveOut"},
			&core.NumberField{Name: "order", OnlyInt: true, Min: zero},
			&core.NumberField{Name: "modseq", OnlyInt: true, Min: zero},
			&core.NumberField{Name: "purgedModseq", OnlyInt: true, Min: zero},
			&core.NumberField{Name: "ruleEpoch", OnlyInt: true, Min: zero},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_dav_collections_slug", true, "`owner`, `kind`, `slug`", "")
		c.AddIndex("idx_dav_collections_owner", false, "`owner`, `order`", "")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create dav_collections: %w", err)
		}
	}
	// Per person and collection, the dead properties a phone set with PROPPATCH (display name, colour, order): JSON of
	// qualified name to raw XML, at most 4 KiB.
	if _, err := app.DB().NewQuery(`CREATE TABLE IF NOT EXISTS dav_collection_prefs (
		collection TEXT NOT NULL,
		user       TEXT NOT NULL,
		props      TEXT NOT NULL,
		PRIMARY KEY (collection, user)
	) WITHOUT ROWID`).Execute(); err != nil {
		return fmt.Errorf("create dav_collection_prefs: %w", err)
	}
	return nil
}

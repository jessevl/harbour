// @file 012_dav_objects.go
// @description Migration 012: `dav_objects` (every stored iCalendar and vCard object, tombstones included), its full-text index and the contact key tables.
// Used by: the migration runner, internal/calstore. Idempotent (existing collections, tables and triggers are kept); there is no down migration.
//
// The text in `data` is the truth; every index column (times, summary, keys, ...) is rebuilt from it and written only
// together with it (data rule). The collection has no API rules: calstore writes it with SQL on the hot paths.
//
// Full text: `dav_objects_fts` is a contentless FTS5 table keyed by the object's rowid and kept by triggers that index
// live rows only (a tombstone has no text). A contentless table cannot be asked for its old values, so the triggers
// issue the 'delete' command with the row's own columns, which are what was indexed. `names` is the card's `fn`; for
// cards calstore writes nickname, organisation, notes and addresses into `notes`. A VACUUM that renumbers rowids would need `INSERT INTO dav_objects_fts(dav_objects_fts) VALUES('rebuild')`
// to be replaced by a re-index from the table, which calstore.ReindexSearch does.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunDavObjects, nil)
}

// RunDavObjects applies migration 012; it is idempotent (the test runs it twice).
func RunDavObjects(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("dav_objects"); err != nil {
		colls, err := app.FindCollectionByNameOrId("dav_collections")
		if err != nil {
			return fmt.Errorf("find dav_collections: %w", err)
		}
		folders, err := app.FindCollectionByNameOrId("contact_folders")
		if err != nil {
			return fmt.Errorf("find contact_folders: %w", err)
		}
		zero := types.Pointer(0.0)
		c := core.NewBaseCollection("dav_objects")
		c.Fields.Add(
			&core.RelationField{Name: "collection", CollectionId: colls.Id, Required: true, MaxSelect: 1, CascadeDelete: true},
			&core.TextField{Name: "href", Required: true, Max: 255},
			&core.TextField{Name: "uid", Required: true, Max: 255},
			&core.SelectField{Name: "component", MaxSelect: 1, Values: []string{"VEVENT", "VTODO", "VCARD"}},
			&core.TextField{Name: "data", Max: 1_048_576},
			&core.TextField{Name: "etag", Max: 80},
			&core.NumberField{Name: "size", OnlyInt: true, Min: zero},
			&core.NumberField{Name: "modseq", OnlyInt: true, Min: zero},
			&core.DateField{Name: "deletedAt"},
			// Not cascading: deleting a folder unsets this column on its cards.
			&core.RelationField{Name: "folder", CollectionId: folders.Id, MaxSelect: 1},
			// Index columns, events.
			&core.DateField{Name: "dtstart"},
			&core.DateField{Name: "dtend"},
			&core.DateField{Name: "rangeStart"},
			&core.DateField{Name: "rangeEnd"},
			&core.BoolField{Name: "allDay"},
			&core.BoolField{Name: "recurs"},
			&core.BoolField{Name: "needsDriver"},
			&core.TextField{Name: "tzid", Max: 100},
			&core.TextField{Name: "summary", Max: 1000},
			&core.TextField{Name: "location", Max: 1000},
			&core.TextField{Name: "notes", Max: 10_000},
			&core.TextField{Name: "place", Max: 255},
			&core.TextField{Name: "transp", Max: 20},
			&core.TextField{Name: "status", Max: 20},
			&core.TextField{Name: "class", Max: 20},
			&core.JSONField{Name: "forPeople", MaxSize: 100_000},
			// Index columns, cards.
			&core.TextField{Name: "fn", Max: 1000},
			&core.TextField{Name: "sortName", Max: 1000},
			&core.TextField{Name: "kind", Max: 20},
			&core.TextField{Name: "bday", Max: 10},
			&core.TextField{Name: "bdayMD", Max: 5},
			&core.TextField{Name: "userRef", Max: 255},
			&core.TextField{Name: "version", Max: 5},
			&core.JSONField{Name: "members", MaxSize: 1_000_000},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_dav_objects_href", true, "`collection`, `href`", "")
		c.AddIndex("idx_dav_objects_uid_live", true, "`collection`, `uid`", "`deletedAt` = ''")
		c.AddIndex("idx_dav_objects_modseq", false, "`collection`, `modseq`", "")
		c.AddIndex("idx_dav_objects_range", false, "`collection`, `rangeStart`, `rangeEnd`", "`deletedAt` = ''")
		c.AddIndex("idx_dav_objects_uid", false, "`uid`", "")
		c.AddIndex("idx_dav_objects_needs_driver", false, "`rangeStart`, `rangeEnd`", "`needsDriver` = 1 AND `deletedAt` = ''")
		c.AddIndex("idx_dav_objects_bday", false, "`bdayMD`", "`bdayMD` != '' AND `deletedAt` = ''")
		c.AddIndex("idx_dav_objects_place", false, "`place`", "`place` != '' AND `deletedAt` = ''")
		c.AddIndex("idx_dav_objects_folder", false, "`folder`", "`folder` != ''")
		c.AddIndex("idx_dav_objects_tombstones", false, "`deletedAt`", "`deletedAt` != ''")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create dav_objects: %w", err)
		}
	}

	stmts := []string{
		// Email and phone keys of live cards, for duplicates (contacts.md).
		`CREATE TABLE IF NOT EXISTS dav_contact_keys (
			object     TEXT NOT NULL,
			collection TEXT NOT NULL,
			kind       TEXT NOT NULL,
			value      TEXT NOT NULL,
			PRIMARY KEY (object, kind, value)
		) WITHOUT ROWID`,
		`CREATE INDEX IF NOT EXISTS idx_dav_contact_keys_value ON dav_contact_keys (value, collection)`,
		// Pairs of card UIDs someone said are not duplicates (a < b).
		`CREATE TABLE IF NOT EXISTS dav_contact_dismissals (
			a  TEXT NOT NULL,
			b  TEXT NOT NULL,
			by TEXT NOT NULL,
			at INTEGER NOT NULL,
			PRIMARY KEY (a, b)
		) WITHOUT ROWID`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS dav_objects_fts USING fts5(
			summary, location, notes, names,
			content='', tokenize='unicode61 remove_diacritics 2'
		)`,
		`CREATE TRIGGER IF NOT EXISTS dav_objects_fts_ai AFTER INSERT ON dav_objects BEGIN
			INSERT INTO dav_objects_fts(rowid, summary, location, notes, names)
			SELECT new.rowid, new.summary, new.location, new.notes, new.fn WHERE new.deletedAt = '';
		END`,
		`CREATE TRIGGER IF NOT EXISTS dav_objects_fts_au AFTER UPDATE ON dav_objects BEGIN
			INSERT INTO dav_objects_fts(dav_objects_fts, rowid, summary, location, notes, names)
			SELECT 'delete', old.rowid, old.summary, old.location, old.notes, old.fn WHERE old.deletedAt = '';
			INSERT INTO dav_objects_fts(rowid, summary, location, notes, names)
			SELECT new.rowid, new.summary, new.location, new.notes, new.fn WHERE new.deletedAt = '';
		END`,
		`CREATE TRIGGER IF NOT EXISTS dav_objects_fts_ad AFTER DELETE ON dav_objects BEGIN
			INSERT INTO dav_objects_fts(dav_objects_fts, rowid, summary, location, notes, names)
			SELECT 'delete', old.rowid, old.summary, old.location, old.notes, old.fn WHERE old.deletedAt = '';
		END`,
	}
	for _, s := range stmts {
		if _, err := app.DB().NewQuery(s).Execute(); err != nil {
			return fmt.Errorf("012: %w", err)
		}
	}
	return nil
}

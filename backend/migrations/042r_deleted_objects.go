// @file 042r_deleted_objects.go
// @description Migration 042r (Recently deleted): `deleted_objects`, the kept copy of an event a person deleted (in the app or on a phone): its last stored text, collection, href, UID, the dav_objects id it had, who deleted it and through what, and when. Kept 30 days by the daily dav-purge job.
// Used by: the migration runner, internal/calstore (deleted.go). Idempotent (CREATE ... IF NOT EXISTS); there is no down migration.
//
// A plain SQL table beside dav_objects, reached only through calstore, like connector_items. It is not the tombstone:
// a tombstone stays textless (sync needs only its href and modseq, and a Put at the same href revives it), while this
// row holds the text a Restore writes back. The collection index serves the list (newest first per calendar), the
// object index serves Undo (the newest copy of one object), the deletedAt index serves the purge. Nothing is
// backfilled: tombstones made before this migration hold no text, so there is nothing to keep.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunDeletedObjects, nil)
}

// RunDeletedObjects applies migration 042r; it is idempotent (the test runs it twice).
func RunDeletedObjects(app core.App) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS deleted_objects (
			id         TEXT NOT NULL PRIMARY KEY,
			object     TEXT NOT NULL,
			collection TEXT NOT NULL,
			href       TEXT NOT NULL,
			uid        TEXT NOT NULL,
			data       TEXT NOT NULL,
			deletedBy  TEXT NOT NULL DEFAULT '',
			via        TEXT NOT NULL DEFAULT '',
			deletedAt  TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_deleted_objects_collection ON deleted_objects (collection, deletedAt)`,
		`CREATE INDEX IF NOT EXISTS idx_deleted_objects_object ON deleted_objects (object, deletedAt)`,
		`CREATE INDEX IF NOT EXISTS idx_deleted_objects_at ON deleted_objects (deletedAt)`,
	}
	for _, q := range stmts {
		if _, err := app.DB().NewQuery(q).Execute(); err != nil {
			return fmt.Errorf("042r deleted_objects: %w", err)
		}
	}
	return nil
}

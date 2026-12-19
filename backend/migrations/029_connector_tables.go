// @file 029_connector_tables.go
// @description Migration 029: SQL tables beside the connected collections: `connector_items` (an object's remote id, version and the ETag Harbour last synced), `connector_cursors` (the pull cursor and push mark per collection) and `connector_log` (one row per check).
// Used by: the migration runner, internal/connectors. Idempotent (CREATE TABLE IF NOT EXISTS); there is no down migration.
//
// These never hold object text (the text stays the provider's content plus Harbour's lines, in dav_objects) and are
// reached only through internal/connectors, like dav_objects through calstore.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunConnectorTables, nil)
}

// RunConnectorTables applies migration 029; it is idempotent (the test runs it twice).
func RunConnectorTables(app core.App) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS connector_items (
			collection TEXT NOT NULL,
			href       TEXT NOT NULL,
			connector  TEXT NOT NULL,
			remoteId   TEXT NOT NULL,
			version    TEXT NOT NULL DEFAULT '',
			localEtag  TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (collection, href)
		) WITHOUT ROWID`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_connector_items_remote ON connector_items (collection, remoteId)`,
		`CREATE INDEX IF NOT EXISTS idx_connector_items_connector ON connector_items (connector)`,
		`CREATE TABLE IF NOT EXISTS connector_cursors (
			collection   TEXT NOT NULL PRIMARY KEY,
			connector    TEXT NOT NULL,
			cursor       TEXT NOT NULL DEFAULT '',
			pushedModseq INTEGER NOT NULL DEFAULT 0,
			fullAt       TEXT NOT NULL DEFAULT ''
		) WITHOUT ROWID`,
		`CREATE INDEX IF NOT EXISTS idx_connector_cursors_connector ON connector_cursors (connector)`,
		`CREATE TABLE IF NOT EXISTS connector_log (
			id        TEXT NOT NULL PRIMARY KEY,
			connector TEXT NOT NULL,
			at        TEXT NOT NULL,
			result    TEXT NOT NULL,
			status    INTEGER NOT NULL DEFAULT 0,
			added     INTEGER NOT NULL DEFAULT 0,
			changed   INTEGER NOT NULL DEFAULT 0,
			removed   INTEGER NOT NULL DEFAULT 0,
			error     TEXT NOT NULL DEFAULT '',
			note      TEXT NOT NULL DEFAULT ''
		) WITHOUT ROWID`,
		`CREATE INDEX IF NOT EXISTS idx_connector_log_at ON connector_log (connector, at)`,
	}
	for _, q := range stmts {
		if _, err := app.DB().NewQuery(q).Execute(); err != nil {
			return fmt.Errorf("connector tables: %w", err)
		}
	}
	return nil
}

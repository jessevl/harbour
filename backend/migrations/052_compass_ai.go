// @file 052_compass_ai.go
// @description Migration 052: the two plain tables of the Compass features. `compass_config` keeps Settings ›
// Compass (the address, the sealed token and the feature switches) when Yard did not give them; `mail_ai` keeps what
// Compass wrote about mail, one row per piece (a thread's gist, an Updates mail's line, a mail's quick replies or
// recipe, and the note that a mail's events were asked for), sealed like the mail cache, keyed by what it was written
// from so a new message in the thread makes a new gist.
// Used by: the migration runner, internal/compass (compass_config), internal/mail (mail_ai). Idempotent; there is no
// down migration.
//
// Plain tables, not collections: derived data the dashboard has no reason to edit, read in batches on hot paths (the
// Updates list) with bound parameters. No foreign keys: PocketBase rebuilds a collection's table on some schema
// changes, which would cascade. The mail worker removes rows whose thread is gone.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunCompassAI, nil)
}

// RunCompassAI applies migration 052; it is idempotent (the test runs it twice).
func RunCompassAI(app core.App) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS compass_config (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS mail_ai (
			key       TEXT PRIMARY KEY,
			kind      TEXT NOT NULL,
			thread    TEXT NOT NULL,
			message   TEXT NOT NULL DEFAULT '',
			version   TEXT NOT NULL DEFAULT '',
			state     TEXT NOT NULL,
			output    BLOB,
			model     TEXT NOT NULL DEFAULT '',
			tries     INTEGER NOT NULL DEFAULT 0,
			retryAt   INTEGER NOT NULL DEFAULT 0,
			createdAt INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mail_ai_thread ON mail_ai (thread, kind)`,
	}
	for _, s := range stmts {
		if _, err := app.DB().NewQuery(s).Execute(); err != nil {
			return fmt.Errorf("052: compass tables: %w", err)
		}
	}
	return nil
}

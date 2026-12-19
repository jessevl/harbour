// @file 041s_sessions.go
// @description Migration 041s (Settings › Security): `sessions`, one row per browser sign-in of a person (and its chain of token refreshes): the browser's User-Agent and address, when it signed in (`created`) and when it was last seen. The token carries the row's id, and a token whose row is gone stops working.
// Used by: the migration runner, internal/sessions. Idempotent; there is no down migration.
//
// The collection has no API rules: internal/sessions writes it with its own handlers and hooks. The person's index
// serves the list in Settings and the removal of every row when the person's token key is renewed; the lastSeen index
// serves the daily prune. There is nothing to backfill: tokens issued before this migration carry no session id and
// keep working until they expire or are refreshed, when they get a row (docs/architecture.md, "Sessions").
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunSessions, nil)
}

// RunSessions applies migration 041s; it is idempotent (the test runs it twice).
func RunSessions(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("041s needs users: %w", err)
	}
	_, _, err = careCollection(app, "sessions", func(c *core.Collection) error {
		c.Fields.Add(
			&core.RelationField{Name: "person", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "userAgent", Max: 500},
			&core.TextField{Name: "ip", Max: 100},
			&core.DateField{Name: "lastSeen"},
		)
		c.AddIndex("idx_sessions_person", false, "`person`, `lastSeen`", "")
		c.AddIndex("idx_sessions_last_seen", false, "`lastSeen`", "")
		return nil
	})
	if err != nil {
		return fmt.Errorf("041s: %w", err)
	}
	return nil
}

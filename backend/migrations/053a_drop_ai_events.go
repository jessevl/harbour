// @file 053a_drop_ai_events.go
// @description Migration 053a: Harbour does not ask Compass for events, since its own rules find them well
// enough. It removes what the AI event findings left: the `events` rows of `mail_ai` (each only
// marked a mail as asked) and the findings Compass made (key `ai:…`) that nobody added. A finding a person added stays,
// with the event it made, and shows as any added finding does.
// Used by: the migration runner. Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunDropAIEvents, nil)
}

// RunDropAIEvents applies migration 053a; it is idempotent (the test runs it twice).
func RunDropAIEvents(app core.App) error {
	stmts := []string{
		`DELETE FROM mail_ai WHERE kind = 'events'`,
		`DELETE FROM mail_findings WHERE substr(key, 1, 3) = 'ai:' AND state != 'accepted'`,
	}
	for _, s := range stmts {
		if _, err := app.DB().NewQuery(s).Execute(); err != nil {
			return fmt.Errorf("053a: drop AI events: %w", err)
		}
	}
	return nil
}

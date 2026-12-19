// @file 044_drop_thread_owner.go
// @description Migration 044: taking a mail thread ("owner" of a thread) has no screen and no endpoint any more, so `mail_threads` loses its `owner` field. A thread that had an owner simply has none; nothing else read it.
// Used by: the migration runner. Idempotent: a database without the field is left as it is; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunDropThreadOwner, nil)
}

// RunDropThreadOwner applies migration 044; it is idempotent (the test runs it twice).
func RunDropThreadOwner(app core.App) error {
	threads, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		return nil // no mail index (019 has not run): nothing to drop
	}
	if threads.Fields.GetByName("owner") == nil {
		return nil
	}
	threads.Fields.RemoveByName("owner")
	if err := app.Save(threads); err != nil {
		return fmt.Errorf("044: drop mail_threads.owner: %w", err)
	}
	return nil
}

// @file 038c_unshare_threads.go
// @description Migration 038c: sharing a mail thread with the family is gone (a thread is moved to the Home mailbox instead), so `mail_threads` loses its `shared` flag and the `idx_mail_threads_shared` index. A thread that was shared simply becomes unshared and stays in its owner's account; nothing is moved.
// Used by: the migration runner. Idempotent: a database without the field or the index is left as it is; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunUnshareThreads, nil)
}

// RunUnshareThreads applies migration 038c; it is idempotent (the test runs it twice).
func RunUnshareThreads(app core.App) error {
	threads, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		return nil // no mail index (019 has not run): nothing to drop
	}
	changed := removeIndexes(threads, "idx_mail_threads_shared")
	if threads.Fields.GetByName("shared") != nil {
		threads.Fields.RemoveByName("shared")
		changed = true
	}
	if !changed {
		return nil
	}
	if err := app.Save(threads); err != nil {
		return fmt.Errorf("038c: drop mail_threads.shared: %w", err)
	}
	return nil
}

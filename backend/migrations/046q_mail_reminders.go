// @file 046q_mail_reminders.go
// @description Migration 046q (remind me if nobody replies): `mail_reminders`, one row for a thread the person wants to hear back on (`thread`, empty while a mail just sent is not indexed yet and then found by its `messageId`; `account`, `due`, `since` when it was asked for, `by` who asked), and `mail_threads.remindedAt`, when a due reminder found no reply and brought the thread back to the top of the Inbox ("No reply yet").
// Used by: the migration runner, internal/mail (reminders.go). Idempotent (the collection, the column and the indexes are made only when missing); there is no down migration.
//
// Nothing to backfill: no thread has a reminder before this migration. The collection has no API rules; internal/mail
// answers it with its own handlers, which check the person.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailReminders, nil)
}

// RunMailReminders applies migration 046q; it is idempotent (the test runs it twice).
func RunMailReminders(app core.App) error {
	threads, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		return fmt.Errorf("046q needs mail_threads (019): %w", err)
	}
	accounts, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		return fmt.Errorf("046q needs mail_accounts (018): %w", err)
	}
	changed := addFields(threads, &core.DateField{Name: "remindedAt"})
	changed = addIndex(threads, "idx_mail_threads_reminded", "`account`, `remindedAt`", "`remindedAt` != ''") || changed
	if changed {
		if err := app.Save(threads); err != nil {
			return fmt.Errorf("046q: save mail_threads: %w", err)
		}
	}
	// Re-read: the collection must know the thread's id for the relation below.
	threads, err = app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		return fmt.Errorf("046q: %w", err)
	}
	_, _, err = careCollection(app, "mail_reminders", func(c *core.Collection) error {
		c.Fields.Add(
			&core.RelationField{Name: "thread", CollectionId: threads.Id, MaxSelect: 1, CascadeDelete: true},
			&core.TextField{Name: "messageId", Max: 998},
			&core.RelationField{Name: "account", CollectionId: accounts.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.DateField{Name: "due", Required: true},
			&core.DateField{Name: "since", Required: true},
			&core.TextField{Name: "by", Max: 40},
		)
		c.AddIndex("idx_mail_reminders_thread", true, "`thread`", "`thread` != ''")
		c.AddIndex("idx_mail_reminders_due", false, "`due`", "")
		return nil
	})
	if err != nil {
		return fmt.Errorf("046q: %w", err)
	}
	return nil
}

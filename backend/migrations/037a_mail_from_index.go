// @file 037a_mail_from_index.go
// @description Migration 037a: two indexes on `mail_messages`, `(account, fromAddr, date)` for a search by sender alone and a partial `(account, date)` where `hasAttachments` for a search by attachment alone, so neither scans the table.
// Used by: the migration runner, internal/mail (search). Idempotent (each index is added only when it is missing); there is no down migration.
package migrations

import (
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailFromIndex, nil)
}

const (
	mailFromIndex   = "idx_mail_messages_from"
	mailAttachIndex = "idx_mail_messages_attach"
)

// RunMailFromIndex applies migration 037a; it is idempotent (the test runs it twice).
func RunMailFromIndex(app core.App) error {
	msgs, err := app.FindCollectionByNameOrId("mail_messages")
	if err != nil {
		return fmt.Errorf("037a needs mail_messages (019): %w", err)
	}
	changed := false
	for _, add := range []struct{ name, cols, where string }{
		{mailFromIndex, "`account`, `fromAddr`, `date`", ""},
		// Partial: only mail with an attachment is in it, so "has attachment" alone reads it newest first.
		{mailAttachIndex, "`account`, `date`", "`hasAttachments` = TRUE"},
	} {
		if slices.ContainsFunc(msgs.Indexes, func(idx string) bool { return strings.Contains(idx, add.name) }) {
			continue
		}
		msgs.AddIndex(add.name, false, add.cols, add.where)
		changed = true
	}
	if !changed {
		return nil
	}
	if err := app.Save(msgs); err != nil {
		return fmt.Errorf("037a: add the sender and attachment indexes: %w", err)
	}
	return nil
}

// @file 042m_mail_saved.go
// @description Migration 042m (mail search and saved replies): `mail_saved_searches`, a person's searches pinned in the mail pane (the typed search, a name, an account or none); `mail_saved_replies`, snippets of rich text in the compose set, a person's own (`owner` set) or shared by the adults of the Home mailbox (`owner` empty); and the index `(account, date)` on `mail_messages`, so a search by date, unread or starred alone reads an account's mail newest first instead of scanning it.
// Used by: the migration runner, internal/mail (saved.go, saved_replies.go, search). Idempotent (each collection and the index are made only when missing); there is no down migration.
//
// Neither collection has API rules: internal/mail answers them with its own handlers, which check the person. There is
// nothing to backfill: both start empty, and the index is built from the rows there are.
package migrations

import (
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailSaved, nil)
}

const mailAccountDateIndex = "idx_mail_messages_account_date"

// RunMailSaved applies migration 042m; it is idempotent (the test runs it twice).
func RunMailSaved(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("042m needs users: %w", err)
	}
	msgs, err := app.FindCollectionByNameOrId("mail_messages")
	if err != nil {
		return fmt.Errorf("042m needs mail_messages (019): %w", err)
	}
	if !slices.ContainsFunc(msgs.Indexes, func(idx string) bool { return strings.Contains(idx, mailAccountDateIndex) }) {
		msgs.AddIndex(mailAccountDateIndex, false, "`account`, `date`", "")
		// First in the list, so it is made first: SQLite takes the index made last between two that serve a query as
		// well, and the partial attachment index (037a), smaller, must keep a search by attachment alone.
		last := len(msgs.Indexes) - 1
		msgs.Indexes = append([]string{msgs.Indexes[last]}, msgs.Indexes[:last]...)
		if err := app.Save(msgs); err != nil {
			return fmt.Errorf("042m: add the account and date index: %w", err)
		}
	}
	_, _, err = careCollection(app, "mail_saved_searches", func(c *core.Collection) error {
		c.Fields.Add(
			&core.RelationField{Name: "person", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "name", Required: true, Max: 100},
			&core.TextField{Name: "query", Max: 500},
			&core.TextField{Name: "account", Max: 40},
		)
		c.AddIndex("idx_mail_saved_searches_person", false, "`person`, `created`", "")
		return nil
	})
	if err != nil {
		return fmt.Errorf("042m: %w", err)
	}
	_, _, err = careCollection(app, "mail_saved_replies", func(c *core.Collection) error {
		c.Fields.Add(
			// Empty for a shared reply (the Home mailbox's, which every adult uses and edits).
			&core.RelationField{Name: "owner", CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true},
			&core.TextField{Name: "name", Required: true, Max: 100},
			&core.TextField{Name: "html", Max: 40_000},
			&core.TextField{Name: "text", Max: 20_000},
		)
		c.AddIndex("idx_mail_saved_replies_owner", false, "`owner`, `name`", "")
		return nil
	})
	if err != nil {
		return fmt.Errorf("042m: %w", err)
	}
	return nil
}

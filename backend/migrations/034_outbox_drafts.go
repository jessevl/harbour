// @file 034_outbox_drafts.go
// @description Migration 034: `mail_drafts` (the sealed compose state beside the provider's draft) and `outbox` (the sealed message that waits for its Undo window or its Send later time). Both are sealed (secrets.Box, contexts `mail-draft:<id>` and `outbox:<id>`), so no subject, address or body of a message in them is readable in the database; `subject` and `toNames` of an outbox row are the two short labels the status line and Scheduled show.
// Used by: the migration runner, internal/mail (drafts, outbox, the mail-send job).
//
// No collection has API rules. The objects made from Found while you write are kept in `made` (not `created`, which
// would read like a timestamp), so an Undo can remove them.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunOutboxDrafts, nil)
}

// RunOutboxDrafts applies migration 034; it is idempotent (the test runs it twice).
func RunOutboxDrafts(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	accounts, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		return fmt.Errorf("034 needs mail_accounts (018): %w", err)
	}
	threads, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		return fmt.Errorf("034 needs mail_threads (019): %w", err)
	}

	drafts, err := app.FindCollectionByNameOrId("mail_drafts")
	if err != nil {
		drafts = core.NewBaseCollection("mail_drafts")
		drafts.Fields.Add(
			&core.RelationField{Name: "account", CollectionId: accounts.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "thread", CollectionId: threads.Id, MaxSelect: 1},
			&core.TextField{Name: "sealed", Max: 8_000_000},
			&core.NumberField{Name: "version", OnlyInt: true},
			&core.TextField{Name: "providerId", Max: 500},
			&core.DateField{Name: "providerSavedAt"},
			&core.DateField{Name: "savedAt"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		drafts.AddIndex("idx_mail_drafts_user", false, "`user`, `savedAt`", "")
		if err := app.Save(drafts); err != nil {
			return fmt.Errorf("create mail_drafts: %w", err)
		}
	}

	if _, err := app.FindCollectionByNameOrId("outbox"); err != nil {
		c := core.NewBaseCollection("outbox")
		c.Fields.Add(
			&core.RelationField{Name: "account", CollectionId: accounts.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "draft", CollectionId: drafts.Id, MaxSelect: 1},
			&core.TextField{Name: "sealed", Max: 40_000_000},
			&core.TextField{Name: "messageId", Max: 998},
			&core.TextField{Name: "subject", Max: 200},
			&core.JSONField{Name: "toNames", MaxSize: 20_000},
			&core.DateField{Name: "sendAt"},
			&core.DateField{Name: "undoUntil"},
			&core.SelectField{Name: "state", MaxSelect: 1, Required: true, Values: []string{"waiting", "sending", "failed"}},
			&core.TextField{Name: "error", Max: 1000},
			&core.NumberField{Name: "attempts", OnlyInt: true},
			&core.JSONField{Name: "made", MaxSize: 100_000},
			&core.JSONField{Name: "accepts", MaxSize: 20_000},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_outbox_state", false, "`state`, `sendAt`", "")
		c.AddIndex("idx_outbox_user", false, "`user`, `state`", "")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create outbox: %w", err)
		}
	}
	return nil
}

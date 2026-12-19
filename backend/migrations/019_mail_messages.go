// @file 019_mail_messages.go
// @description Migration 019: the mail index. `mail_threads` (one row per conversation of an account, with its tray), `mail_messages` (one row per message in an indexed folder: envelope data, flags and a 200-character snippet, never a body) and `mail_index_fts`, the full-text index over subject, snippet and names.
// Used by: the migration runner, internal/mail. Idempotent (existing collections are kept); there is no down migration.
//
// Neither collection has API rules: every read goes through internal/mail, which checks who may read the account.
// Mail at rest lives only in the sealed mail cache: nothing here holds a message body.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailMessages, nil)
}

var mailTrays = []string{"needs-you", "family", "updates", "done"}

// RunMailMessages applies migration 019; it is idempotent (the test runs it twice).
func RunMailMessages(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	accounts, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		return fmt.Errorf("019 needs mail_accounts (018): %w", err)
	}
	folders, err := app.FindCollectionByNameOrId("mail_folders")
	if err != nil {
		return fmt.Errorf("019 needs mail_folders (018): %w", err)
	}

	threads, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		threads = core.NewBaseCollection("mail_threads")
		threads.Fields.Add(
			&core.RelationField{Name: "account", CollectionId: accounts.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "providerThreadId", Max: 255},
			&core.TextField{Name: "subject", Max: 998},
			&core.TextField{Name: "subjectKey", Max: 998},
			&core.JSONField{Name: "participants", MaxSize: 100_000},
			&core.DateField{Name: "lastDate"},
			&core.DateField{Name: "lastIncomingDate"},
			&core.NumberField{Name: "count", OnlyInt: true},
			&core.NumberField{Name: "unread", OnlyInt: true},
			&core.SelectField{Name: "tray", MaxSelect: 1, Values: mailTrays},
			&core.SelectField{Name: "trayBy", MaxSelect: 1, Values: []string{"manual", "rule", "muted", "automated", "asks", "family", "people"}},
			&core.BoolField{Name: "manualTray"},
			&core.BoolField{Name: "muted"},
			&core.BoolField{Name: "shared"},
			&core.RelationField{Name: "owner", CollectionId: users.Id, MaxSelect: 1},
			&core.JSONField{Name: "forPeople", MaxSize: 10_000},
			&core.NumberField{Name: "findingsOffered", OnlyInt: true},
			&core.NumberField{Name: "findingsAccepted", OnlyInt: true},
			&core.JSONField{Name: "findingKinds", MaxSize: 2_000},
			&core.BoolField{Name: "hasAttachments"},
			&core.TextField{Name: "snippet", Max: 200},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		threads.AddIndex("idx_mail_threads_account_tray", false, "`account`, `tray`, `lastDate`", "")
		threads.AddIndex("idx_mail_threads_tray", false, "`tray`, `lastDate`", "")
		threads.AddIndex("idx_mail_threads_shared", false, "`shared`, `lastDate`", "`shared` = TRUE")
		threads.AddIndex("idx_mail_threads_subject", false, "`account`, `subjectKey`, `lastDate`", "")
		threads.AddIndex("idx_mail_threads_provider", false, "`account`, `providerThreadId`", "")
		if err := app.Save(threads); err != nil {
			return fmt.Errorf("create mail_threads: %w", err)
		}
	}

	if _, err := app.FindCollectionByNameOrId("mail_messages"); err != nil {
		msgs := core.NewBaseCollection("mail_messages")
		msgs.Fields.Add(
			&core.RelationField{Name: "account", CollectionId: accounts.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "folder", CollectionId: folders.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "thread", CollectionId: threads.Id, MaxSelect: 1},
			&core.NumberField{Name: "uid", OnlyInt: true},
			&core.TextField{Name: "providerId", Required: true, Max: 255},
			&core.TextField{Name: "messageId", Max: 998},
			&core.TextField{Name: "inReplyTo", Max: 998},
			&core.JSONField{Name: "references", MaxSize: 100_000},
			&core.TextField{Name: "fromName", Max: 500},
			&core.TextField{Name: "fromAddr", Max: 500},
			&core.JSONField{Name: "to", MaxSize: 100_000},
			&core.JSONField{Name: "cc", MaxSize: 100_000},
			&core.JSONField{Name: "replyTo", MaxSize: 20_000},
			&core.TextField{Name: "subject", Max: 998},
			&core.TextField{Name: "snippet", Max: 200},
			&core.DateField{Name: "date"},
			&core.BoolField{Name: "seen"},
			&core.BoolField{Name: "flagged"},
			&core.BoolField{Name: "answered"},
			&core.BoolField{Name: "draft"},
			&core.NumberField{Name: "size", OnlyInt: true},
			&core.BoolField{Name: "hasAttachments"},
			&core.TextField{Name: "listId", Max: 998},
			&core.BoolField{Name: "automated"},
			&core.TextField{Name: "imip", Max: 20},
			&core.SelectField{Name: "tray", MaxSelect: 1, Values: mailTrays},
			&core.JSONField{Name: "forPeople", MaxSize: 10_000},
			&core.BoolField{Name: "own"},
			&core.BoolField{Name: "asks"},
			&core.DateField{Name: "extractedAt"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		msgs.AddIndex("idx_mail_messages_provider", true, "`account`, `folder`, `providerId`", "")
		msgs.AddIndex("idx_mail_messages_thread", false, "`thread`, `date`", "")
		msgs.AddIndex("idx_mail_messages_msgid", false, "`account`, `messageId`", "")
		msgs.AddIndex("idx_mail_messages_inreplyto", false, "`account`, `inReplyTo`", "`inReplyTo` != ''")
		msgs.AddIndex("idx_mail_messages_folder", false, "`folder`, `date`", "")
		if err := app.Save(msgs); err != nil {
			return fmt.Errorf("create mail_messages: %w", err)
		}
	}

	// Full text over subject, snippet and names, keyed by the message's rowid (the pattern of dav_objects_fts in 012).
	stmts := []string{
		`CREATE VIRTUAL TABLE IF NOT EXISTS mail_index_fts USING fts5(
			subject, snippet, names,
			content='', tokenize='unicode61 remove_diacritics 2'
		)`,
		`CREATE TRIGGER IF NOT EXISTS mail_index_fts_ai AFTER INSERT ON mail_messages BEGIN
			INSERT INTO mail_index_fts(rowid, subject, snippet, names)
			VALUES (new.rowid, new.subject, new.snippet, new.fromName || ' ' || new.fromAddr || ' ' || new."to");
		END`,
		`CREATE TRIGGER IF NOT EXISTS mail_index_fts_au AFTER UPDATE OF subject, snippet, fromName, fromAddr, "to" ON mail_messages BEGIN
			INSERT INTO mail_index_fts(mail_index_fts, rowid, subject, snippet, names)
			VALUES ('delete', old.rowid, old.subject, old.snippet, old.fromName || ' ' || old.fromAddr || ' ' || old."to");
			INSERT INTO mail_index_fts(rowid, subject, snippet, names)
			VALUES (new.rowid, new.subject, new.snippet, new.fromName || ' ' || new.fromAddr || ' ' || new."to");
		END`,
		`CREATE TRIGGER IF NOT EXISTS mail_index_fts_ad AFTER DELETE ON mail_messages BEGIN
			INSERT INTO mail_index_fts(mail_index_fts, rowid, subject, snippet, names)
			VALUES ('delete', old.rowid, old.subject, old.snippet, old.fromName || ' ' || old.fromAddr || ' ' || old."to");
		END`,
	}
	for _, s := range stmts {
		if _, err := app.DB().NewQuery(s).Execute(); err != nil {
			return fmt.Errorf("019: %w", err)
		}
	}
	return nil
}

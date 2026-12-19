// @file 018_mail_accounts.go
// @description Migration 018: `mail_accounts` (a person's mail account, or the Home mailbox when `owner` is empty) and `mail_folders` (its folders at the provider, with the sync state of the ones Harbour indexes).
// Used by: the migration runner, internal/mail. Idempotent (existing collections are kept); there is no down migration.
//
// Neither collection has API rules: the sealed password and the sync state never leave the server, and every read and
// write goes through internal/mail (docs/api/mail.md). The password is sealed with context `mail-account:<id>`.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailAccounts, nil)
}

var (
	mailSecurity = []string{"tls", "starttls", "none"}
	mailStates   = []string{"indexing", "ok", "syncing", "failing", "reconnect", "disconnected"}
	mailRoles    = []string{"inbox", "archive", "sent", "drafts", "trash", "junk"}
)

// RunMailAccounts applies migration 018; it is idempotent (the test runs it twice).
func RunMailAccounts(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	accounts, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		accounts = core.NewBaseCollection("mail_accounts")
		accounts.Fields.Add(
			&core.RelationField{Name: "owner", CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true},
			&core.EmailField{Name: "address", Required: true},
			&core.TextField{Name: "name", Max: 100},
			&core.SelectField{Name: "protocol", Required: true, MaxSelect: 1, Values: []string{"imap", "jmap"}},
			&core.SelectField{Name: "auth", Required: true, MaxSelect: 1, Values: []string{"password", "xoauth2"}},
			&core.TextField{Name: "imapHost", Max: 255},
			&core.TextField{Name: "smtpHost", Max: 255},
			&core.TextField{Name: "jmapUrl", Max: 500},
			&core.TextField{Name: "username", Max: 255},
			&core.NumberField{Name: "imapPort", OnlyInt: true, Min: floatPtr(0), Max: floatPtr(65535)},
			&core.NumberField{Name: "smtpPort", OnlyInt: true, Min: floatPtr(0), Max: floatPtr(65535)},
			&core.SelectField{Name: "imapSecurity", MaxSelect: 1, Values: mailSecurity},
			&core.SelectField{Name: "smtpSecurity", MaxSelect: 1, Values: mailSecurity},
			&core.TextField{Name: "secret", Max: 4000},
			&core.TextField{Name: "connector", Max: 100},
			&core.SelectField{Name: "sentCopy", MaxSelect: 1, Values: []string{"append", "auto"}},
			&core.TextField{Name: "signature", Max: 2000},
			&core.BoolField{Name: "lan"},
			&core.SelectField{Name: "state", MaxSelect: 1, Values: mailStates},
			&core.TextField{Name: "error", Max: 500},
			&core.DateField{Name: "lastSyncAt"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		accounts.AddIndex("idx_mail_accounts_owner_address", true, "`owner`, `address`", "")
		if err := app.Save(accounts); err != nil {
			return fmt.Errorf("create mail_accounts: %w", err)
		}
	}

	if _, err := app.FindCollectionByNameOrId("mail_folders"); err == nil {
		return nil
	}
	folders := core.NewBaseCollection("mail_folders")
	folders.Fields.Add(
		&core.RelationField{Name: "account", CollectionId: accounts.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.TextField{Name: "path", Required: true, Max: 500},
		&core.TextField{Name: "name", Max: 255},
		&core.SelectField{Name: "role", MaxSelect: 1, Values: mailRoles},
		&core.TextField{Name: "providerId", Max: 255},
		&core.BoolField{Name: "indexed"},
		&core.NumberField{Name: "uidValidity", OnlyInt: true},
		&core.NumberField{Name: "uidNext", OnlyInt: true},
		&core.NumberField{Name: "lastUid", OnlyInt: true},
		&core.TextField{Name: "highestModseq", Max: 30}, // a uint64 as decimal
		&core.TextField{Name: "jmapState", Max: 255},
		&core.NumberField{Name: "count", OnlyInt: true},
		&core.DateField{Name: "lastSyncAt"},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	folders.AddIndex("idx_mail_folders_account_path", true, "`account`, `path`", "")
	if err := app.Save(folders); err != nil {
		return fmt.Errorf("create mail_folders: %w", err)
	}
	// A folder's parent is another folder, so the relation needs the collection to exist first.
	folders.Fields.Add(&core.RelationField{Name: "parent", CollectionId: folders.Id, MaxSelect: 1})
	if err := app.Save(folders); err != nil {
		return fmt.Errorf("add mail_folders.parent: %w", err)
	}
	return nil
}

func floatPtr(f float64) *float64 { return &f }

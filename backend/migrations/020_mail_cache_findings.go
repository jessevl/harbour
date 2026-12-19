// @file 020_mail_cache_findings.go
// @description Migration 020: the mail cache ledger (`mail_cache`) and the keyed hashes of cached words (`mail_body_terms`), the findings of mail (`mail_findings`, filled by the findings packages), the person's rules (`mail_rules`) and the senders whose images a person allowed (`mail_senders`).
// Used by: the migration runner, internal/mail. Idempotent; there is no down migration.
//
// No collection has API rules. `mail_body_terms` is a raw table: its `term` is the hex HMAC of a word under a key
// derived from secret.key, never the word, so no body text lies outside the sealed cache.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailCacheFindings, nil)
}

// RunMailCacheFindings applies migration 020; it is idempotent (the test runs it twice).
func RunMailCacheFindings(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	accounts, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		return fmt.Errorf("020 needs mail_accounts (018): %w", err)
	}
	threads, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		return fmt.Errorf("020 needs mail_threads (019): %w", err)
	}
	msgs, err := app.FindCollectionByNameOrId("mail_messages")
	if err != nil {
		return fmt.Errorf("020 needs mail_messages (019): %w", err)
	}

	if _, err := app.FindCollectionByNameOrId("mail_cache"); err != nil {
		c := core.NewBaseCollection("mail_cache")
		c.Fields.Add(
			&core.RelationField{Name: "message", CollectionId: msgs.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "file", Max: 500},
			&core.NumberField{Name: "size", OnlyInt: true},
			&core.DateField{Name: "lastUsedAt"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_mail_cache_message", true, "`message`", "")
		c.AddIndex("idx_mail_cache_used", false, "`lastUsedAt`", "")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create mail_cache: %w", err)
		}
	}

	if _, err := app.FindCollectionByNameOrId("mail_findings"); err != nil {
		c := core.NewBaseCollection("mail_findings")
		c.Fields.Add(
			&core.RelationField{Name: "thread", CollectionId: threads.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "message", CollectionId: msgs.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.SelectField{Name: "kind", MaxSelect: 1, Required: true, Values: []string{"event", "bring", "closure", "signup", "invite"}},
			&core.SelectField{Name: "state", MaxSelect: 1, Required: true, Values: []string{"offered", "known", "accepted", "dismissed", "superseded"}},
			&core.NumberField{Name: "confidence"},
			&core.TextField{Name: "key", Max: 500},
			&core.TextField{Name: "evidence", Max: 1000},
			&core.JSONField{Name: "payload", MaxSize: 100_000},
			&core.JSONField{Name: "match", MaxSize: 20_000},
			&core.JSONField{Name: "result", MaxSize: 20_000},
			&core.JSONField{Name: "drift", MaxSize: 5_000},
			&core.RelationField{Name: "actedBy", CollectionId: users.Id, MaxSelect: 1},
			&core.DateField{Name: "actedAt"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_mail_findings_thread", false, "`thread`, `state`", "")
		c.AddIndex("idx_mail_findings_message", false, "`message`", "")
		c.AddIndex("idx_mail_findings_state", false, "`state`, `created`", "")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create mail_findings: %w", err)
		}
		// A finding replaced by a later one points at it; the relation needs the collection to exist first.
		c.Fields.Add(&core.RelationField{Name: "supersededBy", CollectionId: c.Id, MaxSelect: 1})
		if err := app.Save(c); err != nil {
			return fmt.Errorf("add mail_findings.supersededBy: %w", err)
		}
	}

	if _, err := app.FindCollectionByNameOrId("mail_rules"); err != nil {
		c := core.NewBaseCollection("mail_rules")
		c.Fields.Add(
			&core.RelationField{Name: "owner", CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true},
			&core.RelationField{Name: "account", CollectionId: accounts.Id, MaxSelect: 1, CascadeDelete: true},
			&core.NumberField{Name: "order", OnlyInt: true},
			&core.TextField{Name: "name", Max: 100},
			&core.JSONField{Name: "match", MaxSize: 20_000},
			&core.JSONField{Name: "action", MaxSize: 5_000},
			&core.BoolField{Name: "enabled"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_mail_rules_owner", false, "`owner`, `order`", "")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create mail_rules: %w", err)
		}
	}

	if _, err := app.FindCollectionByNameOrId("mail_senders"); err != nil {
		c := core.NewBaseCollection("mail_senders")
		c.Fields.Add(
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "address", Required: true, Max: 500},
			&core.BoolField{Name: "images"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_mail_senders_user_address", true, "`user`, `address`", "")
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create mail_senders: %w", err)
		}
	}

	for _, s := range []string{
		`CREATE TABLE IF NOT EXISTS mail_body_terms (
			term    TEXT NOT NULL,
			message TEXT NOT NULL,
			PRIMARY KEY (term, message)
		) WITHOUT ROWID`,
		`CREATE INDEX IF NOT EXISTS idx_mail_body_terms_message ON mail_body_terms (message)`,
	} {
		if _, err := app.DB().NewQuery(s).Execute(); err != nil {
			return fmt.Errorf("020: %w", err)
		}
	}
	return nil
}

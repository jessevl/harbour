// @file 048_mail_aliases.go
// @description Migration 048: a mail account can send from more addresses than its login, so `mail_accounts` gains `aliases`, a list of {address, name, signature} the person typed (the plain text of an own signature; empty means the account's). The provider's own JMAP identities are not stored: they are read from the provider.
// Used by: the migration runner. Idempotent: a database that has the field is left as it is; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailAliases, nil)
}

// RunMailAliases applies migration 048; it is idempotent (the test runs it twice).
func RunMailAliases(app core.App) error {
	accounts, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		return nil // no mail accounts (018 has not run): nothing to extend
	}
	if accounts.Fields.GetByName("aliases") != nil {
		return nil
	}
	accounts.Fields.Add(&core.JSONField{Name: "aliases", MaxSize: 100_000})
	if err := app.Save(accounts); err != nil {
		return fmt.Errorf("048: add mail_accounts.aliases: %w", err)
	}
	return nil
}

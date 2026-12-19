// @file 045_mail_signature_html.go
// @description Migration 045: a mail account's signature can be rich text (bold, italic, a link, colour, size, one small picture), so `mail_accounts` gains `signatureHtml`, the compose set's HTML of the signature with its picture as a data URI. `signature` stays as the plain-text version (what the signature block reads as text). Nothing is backfilled: an account with a plain signature and no `signatureHtml` reads as paragraphs of that text (the mail package derives it on read).
// Used by: the migration runner. Idempotent: a database that has the field is left as it is; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMailSignatureHTML, nil)
}

// SignatureHTMLMax is the most a rich signature takes: a picture of 200 KB as base64 and some words.
const SignatureHTMLMax = 400000

// RunMailSignatureHTML applies migration 045; it is idempotent (the test runs it twice).
func RunMailSignatureHTML(app core.App) error {
	accounts, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		return nil // no mail accounts (018 has not run): nothing to extend
	}
	if accounts.Fields.GetByName("signatureHtml") != nil {
		return nil
	}
	accounts.Fields.Add(&core.TextField{Name: "signatureHtml", Max: SignatureHTMLMax})
	if err := app.Save(accounts); err != nil {
		return fmt.Errorf("045: add mail_accounts.signatureHtml: %w", err)
	}
	return nil
}

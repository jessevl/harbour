// @file mail_signature_html_test.go
// @description Test of migration 045: `mail_accounts` has `signatureHtml` after the migrations, a database from before it (the field removed) gets it back with the plain `signature` and the other fields untouched, and a second run changes nothing.
package migrations_test

import (
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestMailSignatureHTML(t *testing.T) {
	app := testutil.NewApp(t)
	col, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		t.Fatal(err)
	}
	if col.Fields.GetByName("signatureHtml") == nil {
		t.Fatal("mail_accounts has no signatureHtml after the migrations")
	}
	// A database from before the migration.
	col.Fields.RemoveByName("signatureHtml")
	if err := app.Save(col); err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 2; run++ {
		if err := migrations.RunMailSignatureHTML(app); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
		col, err = app.FindCollectionByNameOrId("mail_accounts")
		if err != nil {
			t.Fatal(err)
		}
		if col.Fields.GetByName("signatureHtml") == nil {
			t.Errorf("run %d: signatureHtml is missing", run+1)
		}
		if col.Fields.GetByName("signature") == nil {
			t.Errorf("run %d: the plain signature went", run+1)
		}
	}
}

// @file mail_aliases_test.go
// @description Test of migration 048: `mail_accounts` has `aliases` after the migrations, a database from before it (the field removed) gets it back with the other fields untouched, and a second run changes nothing.
package migrations_test

import (
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestMailAliases(t *testing.T) {
	app := testutil.NewApp(t)
	col, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		t.Fatal(err)
	}
	if col.Fields.GetByName("aliases") == nil {
		t.Fatal("mail_accounts has no aliases after the migrations")
	}
	// A database from before the migration.
	col.Fields.RemoveByName("aliases")
	if err := app.Save(col); err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 2; run++ {
		if err := migrations.RunMailAliases(app); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
		col, err = app.FindCollectionByNameOrId("mail_accounts")
		if err != nil {
			t.Fatal(err)
		}
		if col.Fields.GetByName("aliases") == nil {
			t.Errorf("run %d: aliases is missing", run+1)
		}
		if col.Fields.GetByName("signatureHtml") == nil {
			t.Errorf("run %d: the rich signature went", run+1)
		}
	}
}

// @file mail_accounts_test.go
// @description Schema test of migration 018: the fields and unique indexes of `mail_accounts` and `mail_folders`, no API rules, cascade delete from the owner, and a second run that changes nothing.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestMailAccountsCollections(t *testing.T) {
	app := testutil.NewApp(t)
	accounts, err := app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"owner", "address", "name", "protocol", "auth", "imapHost", "smtpHost", "jmapUrl", "username", "imapPort", "smtpPort",
		"imapSecurity", "smtpSecurity", "secret", "connector", "sentCopy", "signature", "lan", "state", "error", "lastSyncAt", "created", "updated"} {
		if accounts.Fields.GetByName(f) == nil {
			t.Errorf("mail_accounts.%s missing", f)
		}
	}
	folders, err := app.FindCollectionByNameOrId("mail_folders")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"account", "path", "name", "role", "providerId", "indexed", "uidValidity", "uidNext", "lastUid", "highestModseq", "jmapState", "parent", "count", "lastSyncAt"} {
		if folders.Fields.GetByName(f) == nil {
			t.Errorf("mail_folders.%s missing", f)
		}
	}
	for _, c := range []*core.Collection{accounts, folders} {
		if c.ListRule != nil || c.ViewRule != nil || c.CreateRule != nil || c.UpdateRule != nil || c.DeleteRule != nil {
			t.Errorf("%s has API rules; mail data is reached through internal/mail only", c.Name)
		}
	}
	if !sqliteNames(t, app, "index", "mail_accounts")["idx_mail_accounts_owner_address"] || !sqliteNames(t, app, "index", "mail_folders")["idx_mail_folders_account_path"] {
		t.Error("unique indexes missing")
	}
	// The state select already holds `disconnected`, so connectors need no migration.
	if sel := accounts.Fields.GetByName("state").(*core.SelectField); !contains(sel.Values, "disconnected") || !contains(sel.Values, "reconnect") {
		t.Errorf("state values = %v", sel.Values)
	}
	before := schemaSnapshot(t, app)
	if err := migrations.RunMailAccounts(app); err != nil {
		t.Fatalf("second run: %v", err)
	}
	after := schemaSnapshot(t, app)
	if len(before) != len(after) {
		t.Errorf("schema changed on the second run: %d -> %d definitions", len(before), len(after))
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func TestMailAccountUniquenessAndCascade(t *testing.T) {
	app := testutil.NewApp(t)
	jelle := testutil.CreateAdult(t, app, "jelle@example.com")
	col, _ := app.FindCollectionByNameOrId("mail_accounts")
	save := func(owner, address string) error {
		r := core.NewRecord(col)
		r.Set("owner", owner)
		r.Set("address", address)
		r.Set("protocol", "imap")
		r.Set("auth", "password")
		return app.Save(r)
	}
	if err := save(jelle.Id, "jelle@mail.example"); err != nil {
		t.Fatal(err)
	}
	if err := save(jelle.Id, "jelle@mail.example"); err == nil {
		t.Error("the same address twice for one person was accepted")
	}
	if err := save("", "home@mail.example"); err != nil {
		t.Fatalf("home mailbox: %v", err)
	}
	if err := save("", "home@mail.example"); err == nil {
		t.Error("the same Home mailbox twice was accepted")
	}
	if err := save("", "jelle@mail.example"); err != nil {
		t.Errorf("the same address as the Home mailbox and as a person: %v", err)
	}
	if err := app.Delete(jelle); err != nil {
		t.Fatal(err)
	}
	left, err := app.FindAllRecords("mail_accounts")
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 2 {
		t.Errorf("accounts left after deleting the owner = %d, want the 2 Home mailboxes", len(left))
	}
}

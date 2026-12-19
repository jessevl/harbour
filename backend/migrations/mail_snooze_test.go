// @file mail_snooze_test.go
// @description Test of migration 037b: mail_threads has the snooze columns and their partial indexes, mail_folders accepts the role `snoozed`, a folder already listed as "Snoozed" gets that role and is indexed, and a second run changes nothing.
package migrations_test

import (
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestMailSnoozeMigration(t *testing.T) {
	app := testutil.NewApp(t)
	threads, _ := app.FindCollectionByNameOrId("mail_threads")
	for _, f := range []string{"snoozedUntil", "snoozedBy", "snoozedFrom", "wokeAt"} {
		if threads.Fields.GetByName(f) == nil {
			t.Errorf("mail_threads.%s missing", f)
		}
	}
	names := sqliteNames(t, app, "index", "mail_threads")
	if !names["idx_mail_threads_snoozed"] || !names["idx_mail_threads_woke"] {
		t.Errorf("snooze indexes missing: %v", names)
	}
	jelle := testutil.CreateAdult(t, app, "jelle@example.com")
	acc := save(t, app, "mail_accounts", map[string]any{"owner": jelle.Id, "address": "j@mail.test", "protocol": "imap", "auth": "password"})
	f := save(t, app, "mail_folders", map[string]any{"account": acc.Id, "path": "Snoozed", "name": "Snoozed", "role": "", "indexed": false})
	for i := 0; i < 2; i++ {
		if err := migrations.RunMailSnooze(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	got, err := app.FindRecordById("mail_folders", f.Id)
	if err != nil || got.GetString("role") != "snoozed" || !got.GetBool("indexed") {
		t.Errorf("folder after migration: role %q indexed %v (%v)", got.GetString("role"), got.GetBool("indexed"), err)
	}
}

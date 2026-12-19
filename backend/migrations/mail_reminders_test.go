// @file mail_reminders_test.go
// @description Test of migration 046q: mail_reminders and mail_threads.remindedAt exist with their indexes, one thread can have only one reminder, and a second run changes nothing.
package migrations_test

import (
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestMailRemindersMigration(t *testing.T) {
	app := testutil.NewApp(t)
	for i := 0; i < 2; i++ {
		if err := migrations.RunMailReminders(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	threads, _ := app.FindCollectionByNameOrId("mail_threads")
	if threads.Fields.GetByName("remindedAt") == nil {
		t.Error("mail_threads.remindedAt missing")
	}
	if names := sqliteNames(t, app, "index", "mail_threads"); !names["idx_mail_threads_reminded"] {
		t.Errorf("remindedAt index missing: %v", names)
	}
	if names := sqliteNames(t, app, "index", "mail_reminders"); !names["idx_mail_reminders_thread"] || !names["idx_mail_reminders_due"] {
		t.Errorf("reminder indexes missing: %v", names)
	}
	jelle := testutil.CreateAdult(t, app, "jelle@example.com")
	acc := save(t, app, "mail_accounts", map[string]any{"owner": jelle.Id, "address": "j@mail.test", "protocol": "imap", "auth": "password"})
	th := save(t, app, "mail_threads", map[string]any{"account": acc.Id, "subject": "x"})
	row := map[string]any{"thread": th.Id, "account": acc.Id, "due": time.Now().UTC(), "since": time.Now().UTC(), "by": jelle.Id}
	save(t, app, "mail_reminders", row)
	col, _ := app.FindCollectionByNameOrId("mail_reminders")
	again := core.NewRecord(col)
	for k, v := range row {
		again.Set(k, v)
	}
	if err := app.Save(again); err == nil {
		t.Error("a second reminder for one thread was accepted")
	}
}

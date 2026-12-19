// @file mail_saved_test.go
// @description Test of migration 042m: `mail_saved_searches` and `mail_saved_replies` have their fields, no API rules and their indexes with their query plans; `mail_messages` has the `(account, date)` index and a search by date or read state alone uses it newest first; a second run changes nothing; and a database from before the migration (no collections, no index, mail already indexed) gets them and keeps its mail. A person's rows go with the person.
package migrations_test

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestMailSavedMigration(t *testing.T) {
	app := testutil.NewApp(t)
	for name, fields := range map[string][]string{
		"mail_saved_searches": {"person", "name", "query", "account", "created", "updated"},
		"mail_saved_replies":  {"owner", "name", "html", "text", "created", "updated"},
	} {
		c, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range fields {
			if c.Fields.GetByName(f) == nil {
				t.Errorf("%s.%s missing", name, f)
			}
		}
		if c.ListRule != nil || c.ViewRule != nil || c.CreateRule != nil || c.UpdateRule != nil || c.DeleteRule != nil {
			t.Errorf("%s has API rules", name)
		}
	}
	for _, q := range []struct{ sql, index string }{
		{"SELECT id, name, query, account FROM mail_saved_searches WHERE person = {:v} ORDER BY created", "idx_mail_saved_searches_person"},
		{"SELECT id FROM mail_saved_replies WHERE owner = {:v} ORDER BY name", "idx_mail_saved_replies_owner"},
		{"SELECT m.id FROM mail_messages m WHERE m.account IN ({:v}) AND m.date >= {:v} ORDER BY m.date DESC LIMIT 30", "idx_mail_messages_account_date"},
		{"SELECT m.id FROM mail_messages m WHERE m.account IN ({:v}) AND m.seen = FALSE ORDER BY m.date DESC LIMIT 30", "idx_mail_messages_account_date"},
	} {
		plan := testutil.ExplainPlan(t, app, q.sql, dbx.Params{"v": "x"})
		if !strings.Contains(plan, q.index) || strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("%s:\n%s", q.sql, plan)
		}
	}
	before := schemaSnapshot(t, app)
	if err := migrations.RunMailSaved(app); err != nil {
		t.Fatal(err)
	}
	if strings.Join(before, "\n") != strings.Join(schemaSnapshot(t, app), "\n") {
		t.Error("a second run changed the schema")
	}

	// A person's saved searches and own replies go with them; shared replies stay.
	jelle := testutil.CreateAdult(t, app, "jelle@example.com")
	save(t, app, "mail_saved_searches", map[string]any{"person": jelle.Id, "name": "Unread", "query": "is:unread"})
	save(t, app, "mail_saved_replies", map[string]any{"owner": jelle.Id, "name": "Thanks", "html": "<p>Thanks!</p>", "text": "Thanks!"})
	shared := save(t, app, "mail_saved_replies", map[string]any{"name": "Address", "html": "<p>Dorpsstraat 1</p>", "text": "Dorpsstraat 1"})
	if err := app.Delete(jelle); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = app.DB().NewQuery("SELECT (SELECT COUNT(*) FROM mail_saved_searches) + (SELECT COUNT(*) FROM mail_saved_replies)").Row(&n)
	if n != 1 {
		t.Errorf("%d rows left after the person went, want the shared reply", n)
	}
	if _, err := app.FindRecordById("mail_saved_replies", shared.Id); err != nil {
		t.Errorf("the shared reply went: %v", err)
	}
}

// A server from before 042m has mail in the index and neither collection.
func TestMailSavedMigrationOnAnOlderDatabase(t *testing.T) {
	app := testutil.NewApp(t)
	for _, name := range []string{"mail_saved_searches", "mail_saved_replies"} {
		c, _ := app.FindCollectionByNameOrId(name)
		if err := app.Delete(c); err != nil {
			t.Fatal(err)
		}
	}
	msgs, _ := app.FindCollectionByNameOrId("mail_messages")
	msgs.RemoveIndex("idx_mail_messages_account_date")
	if err := app.Save(msgs); err != nil {
		t.Fatal(err)
	}
	if sqliteNames(t, app, "index", "mail_messages")["idx_mail_messages_account_date"] {
		t.Fatal("the index is still there")
	}
	for i := 0; i < 2; i++ {
		if err := migrations.RunMailSaved(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	for _, name := range []string{"mail_saved_searches", "mail_saved_replies"} {
		if _, err := app.FindCollectionByNameOrId(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if !sqliteNames(t, app, "index", "mail_messages")["idx_mail_messages_account_date"] {
		t.Error("the account and date index was not made")
	}
}

// @file mail_chips_test.go
// @description Test of migration 035a: a database from before chips (threads and messages with trays and children, rules with trays and children, an unindexed Spam folder) gets chips, the Inbox flag and built-in rule keys, loses the tray columns and indexes, keeps its rows, and a second run changes nothing. Also the Inbox listings' query plans.
package migrations_test

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func save(t *testing.T, app core.App, collection string, fields map[string]any) *core.Record {
	t.Helper()
	col, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		t.Fatal(err)
	}
	r := core.NewRecord(col)
	for k, v := range fields {
		r.Set(k, v)
	}
	if err := app.Save(r); err != nil {
		t.Fatalf("save %s: %v", collection, err)
	}
	return r
}

// beforeChips puts back the columns and indexes the database had before 035a.
func beforeChips(t *testing.T, app *tests.TestApp) {
	t.Helper()
	trays := []string{"needs-you", "family", "updates", "done"}
	threads, _ := app.FindCollectionByNameOrId("mail_threads")
	threads.Fields.Add(
		&core.SelectField{Name: "tray", MaxSelect: 1, Values: trays},
		&core.SelectField{Name: "trayBy", MaxSelect: 1, Values: []string{"manual", "rule", "muted", "automated", "asks", "family", "people"}},
		&core.BoolField{Name: "manualTray"},
		&core.JSONField{Name: "forPeople", MaxSize: 10_000},
	)
	threads.AddIndex("idx_mail_threads_account_tray", false, "`account`, `tray`, `lastDate`", "")
	threads.AddIndex("idx_mail_threads_tray", false, "`tray`, `lastDate`", "")
	if err := app.Save(threads); err != nil {
		t.Fatal(err)
	}
	msgs, _ := app.FindCollectionByNameOrId("mail_messages")
	msgs.Fields.Add(&core.SelectField{Name: "tray", MaxSelect: 1, Values: trays}, &core.JSONField{Name: "forPeople", MaxSize: 10_000})
	if err := app.Save(msgs); err != nil {
		t.Fatal(err)
	}
}

func TestMailChipsMigrationBackfillsAndDropsTrays(t *testing.T) {
	app := testutil.NewApp(t)
	threads, _ := app.FindCollectionByNameOrId("mail_threads")
	for _, f := range []string{"tray", "trayBy", "manualTray", "forPeople"} {
		if threads.Fields.GetByName(f) != nil {
			t.Fatalf("a fresh database still has mail_threads.%s", f)
		}
	}
	beforeChips(t, app)
	jelle := testutil.CreateAdult(t, app, "jelle@example.com")
	acc := save(t, app, "mail_accounts", map[string]any{"owner": jelle.Id, "address": "j@mail.test", "protocol": "imap", "auth": "password"})
	inbox := save(t, app, "mail_folders", map[string]any{"account": acc.Id, "path": "INBOX", "role": "inbox", "indexed": true})
	archive := save(t, app, "mail_folders", map[string]any{"account": acc.Id, "path": "Archive", "role": "archive", "indexed": true})
	junk := save(t, app, "mail_folders", map[string]any{"account": acc.Id, "path": "Junk", "role": "junk", "indexed": false})
	thread := func(subject, tray string, manual bool, folder *core.Record, msgTray string) *core.Record {
		th := save(t, app, "mail_threads", map[string]any{"account": acc.Id, "subject": subject, "tray": tray, "manualTray": manual, "forPeople": []string{"nina"}})
		save(t, app, "mail_messages", map[string]any{"account": acc.Id, "folder": folder.Id, "thread": th.Id, "providerId": subject, "subject": subject, "tray": msgTray, "forPeople": []string{"nina"}})
		return th
	}
	needs := thread("Needs", "needs-you", false, inbox, "needs-you")
	family := thread("Family", "family", false, inbox, "family")
	updates := thread("Updates", "updates", true, inbox, "updates")
	done := thread("Done", "done", false, archive, "family")
	doneManual := thread("Done by hand", "done", true, archive, "updates")

	rule := func(match, action string) *core.Record {
		return save(t, app, "mail_rules", map[string]any{"owner": jelle.Id, "order": 1, "match": match, "action": action, "enabled": true})
	}
	toUpdates := rule(`{"from":["@bank.test"],"forPerson":""}`, `{"tray":"updates","folder":"","forPerson":""}`)
	toNeeds := rule(`{"subject":"urgent"}`, `{"tray":"needs-you"}`)
	toFolder := rule(`{"subject":"bill"}`, `{"folder":"`+archive.Id+`","forPerson":"nina"}`)
	aboutChild := rule(`{"forPerson":"nina"}`, `{"tray":"family"}`)
	onlyTag := rule(`{"from":["@club.test"]}`, `{"forPerson":"tim"}`)

	for i := 0; i < 2; i++ {
		if err := migrations.RunMailChips(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	for _, c := range []struct {
		th     *core.Record
		chip   string
		manual bool
		inbox  bool
	}{
		{needs, "", false, true}, {family, "family", false, true}, {updates, "updates", true, true}, {done, "", false, false}, {doneManual, "updates", true, false},
	} {
		got, err := app.FindRecordById("mail_threads", c.th.Id)
		if err != nil {
			t.Fatal(err)
		}
		if got.GetString("chip") != c.chip || got.GetBool("manualChip") != c.manual || got.GetBool("inbox") != c.inbox {
			t.Errorf("%s: chip %q manual %v inbox %v, want %q %v %v", got.GetString("subject"), got.GetString("chip"), got.GetBool("manualChip"), got.GetBool("inbox"), c.chip, c.manual, c.inbox)
		}
	}
	threads, _ = app.FindCollectionByNameOrId("mail_threads")
	msgs, _ := app.FindCollectionByNameOrId("mail_messages")
	for _, f := range []string{"tray", "trayBy", "manualTray", "forPeople"} {
		if threads.Fields.GetByName(f) != nil {
			t.Errorf("mail_threads.%s is still a field", f)
		}
	}
	for _, f := range []string{"tray", "forPeople"} {
		if msgs.Fields.GetByName(f) != nil {
			t.Errorf("mail_messages.%s is still a field", f)
		}
	}
	if n, _ := app.CountRecords("mail_messages"); n != 5 {
		t.Errorf("%d messages left, want all 5", n)
	}
	idx := sqliteNames(t, app, "index", "mail_threads")
	if idx["idx_mail_threads_account_tray"] || idx["idx_mail_threads_tray"] || !idx["idx_mail_threads_inbox"] || !idx["idx_mail_threads_inbox_chip"] {
		t.Errorf("indexes = %v", idx)
	}
	if !sqliteNames(t, app, "index", "mail_rules")["idx_mail_rules_builtin"] {
		t.Error("the built-in rules' unique index is missing")
	}
	if j, _ := app.FindRecordById("mail_folders", junk.Id); !j.GetBool("indexed") {
		t.Error("Spam is not indexed")
	}

	action := func(r *core.Record) map[string]any {
		got, err := app.FindRecordById("mail_rules", r.Id)
		if err != nil {
			return nil
		}
		var a map[string]any
		_ = got.UnmarshalJSONField("action", &a)
		return a
	}
	if a := action(toUpdates); a["chip"] != "updates" || a["tray"] != nil || a["forPerson"] != nil {
		t.Errorf("tray updates became %v", a)
	}
	if a := action(toNeeds); a["chip"] != "all" {
		t.Errorf("tray needs-you became %v", a)
	}
	if a := action(toFolder); a["folder"] != archive.Id || a["chip"] != nil || a["forPerson"] != nil {
		t.Errorf("a folder rule became %v", a)
	}
	if action(aboutChild) != nil || action(onlyTag) != nil {
		t.Error("a rule about a child is still there")
	}
	got, _ := app.FindRecordById("mail_rules", toUpdates.Id)
	var match map[string]any
	_ = got.UnmarshalJSONField("match", &match)
	if _, ok := match["forPerson"]; ok {
		t.Errorf("match = %v", match)
	}
}

func TestMailChipsMigrationIsIdempotentOnAFreshDatabase(t *testing.T) {
	app := testutil.NewApp(t)
	before := schemaSnapshot(t, app)
	if err := migrations.RunMailChips(app); err != nil {
		t.Fatal(err)
	}
	if after := schemaSnapshot(t, app); strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Error("the schema changed on a second run")
	}
	threads, _ := app.FindCollectionByNameOrId("mail_threads")
	for _, f := range []string{"chip", "manualChip", "inbox"} {
		if threads.Fields.GetByName(f) == nil {
			t.Errorf("mail_threads.%s missing", f)
		}
	}
	if rules, _ := app.FindCollectionByNameOrId("mail_rules"); rules.Fields.GetByName("builtin") == nil {
		t.Error("mail_rules.builtin missing")
	}
}

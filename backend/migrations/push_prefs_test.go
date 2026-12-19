// @file push_prefs_test.go
// @description Test of migration 038a: push_subscriptions has kinds, mailAccounts and preview; rows that existed before keep the care kind and the preview, and a second run neither fails nor resets a choice.
package migrations_test

import (
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestPushPrefsMigration(t *testing.T) {
	app := testutil.NewApp(t)
	subs, _ := app.FindCollectionByNameOrId("push_subscriptions")
	for _, f := range []string{"kinds", "mailAccounts", "preview"} {
		if subs.Fields.GetByName(f) == nil {
			t.Fatalf("push_subscriptions.%s missing", f)
		}
	}
	jelle := testutil.CreateAdult(t, app, "jelle@example.com")
	row := save(t, app, "push_subscriptions", map[string]any{"user": jelle.Id, "endpoint": "https://push.example/1", "p256dh": "p", "auth": "a",
		"kinds": []string{"mail"}, "preview": false})
	for i := 0; i < 2; i++ {
		if err := migrations.RunPushPrefs(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	got, err := app.FindRecordById("push_subscriptions", row.Id)
	if err != nil {
		t.Fatal(err)
	}
	if got.GetBool("preview") || got.GetString("kinds") != `["mail"]` {
		t.Errorf("a second run reset the choice: kinds %s preview %v", got.GetString("kinds"), got.GetBool("preview"))
	}
	// A row from before the columns existed is backfilled.
	subs, _ = app.FindCollectionByNameOrId("push_subscriptions")
	for _, f := range []string{"kinds", "mailAccounts", "preview"} {
		subs.Fields.RemoveByName(f)
	}
	if err := app.Save(subs); err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunPushPrefs(app); err != nil {
		t.Fatal(err)
	}
	got, err = app.FindRecordById("push_subscriptions", row.Id)
	if err != nil || got.GetString("kinds") != `["care"]` || !got.GetBool("preview") {
		t.Errorf("backfill: kinds %s preview %v (%v)", got.GetString("kinds"), got.GetBool("preview"), err)
	}
}

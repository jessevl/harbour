// @file quick_actions_test.go
// @description Test of migration 051: `users.quickActions` is there after the migrations and hidden; on a database from before it (the field removed) a person who already exists gets the field empty (the app's defaults) with their other fields untouched; a choice saved after the first run survives a second run.
package migrations_test

import (
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestQuickActions(t *testing.T) {
	app := testutil.NewApp(t)
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	if f := users.Fields.GetByName("quickActions"); f == nil || !f.GetHidden() {
		t.Fatal("users.quickActions must exist and be hidden after the migrations")
	}
	// A database from before the migration, with a person in it.
	users.Fields.RemoveByName("quickActions")
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	testutil.CreateHousehold(t, app)
	person := testutil.CreateAdult(t, app, "mila@example.com")

	if err := migrations.RunQuickActions(app); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	got, err := app.FindRecordById("users", person.Id)
	if err != nil {
		t.Fatal(err)
	}
	if raw := got.GetString("quickActions"); raw != "" && raw != "null" {
		t.Errorf("an existing person starts with no choice (the defaults), got %q", raw)
	}
	if got.Email() != "mila@example.com" || got.GetString("role") != "adult" {
		t.Errorf("the person's other fields changed: %v", got)
	}

	got.Set("quickActions", map[string]any{"hover": []string{"star"}, "swipeRight": nil, "swipeLeft": "delete"})
	if err := app.Save(got); err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunQuickActions(app); err != nil {
		t.Fatalf("run 2: %v", err)
	}
	again, err := app.FindRecordById("users", person.Id)
	if err != nil {
		t.Fatal(err)
	}
	if raw := again.GetString("quickActions"); raw != `{"hover":["star"],"swipeLeft":"delete","swipeRight":null}` {
		t.Errorf("a second run must keep the choice, got %s", raw)
	}
}

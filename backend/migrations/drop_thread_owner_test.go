// @file drop_thread_owner_test.go
// @description Test of migration 044: `mail_threads` has no `owner` field after the migrations, a database that still has it (as 019 made it) loses it and keeps the other fields, and a second run changes nothing.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestDropThreadOwner(t *testing.T) {
	app := testutil.NewApp(t)
	col, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		t.Fatal(err)
	}
	if col.Fields.GetByName("owner") != nil {
		t.Fatal("mail_threads still has `owner` after the migrations")
	}

	// Put 019's shape back.
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	col.Fields.Add(&core.RelationField{Name: "owner", CollectionId: users.Id, MaxSelect: 1})
	if err := app.Save(col); err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 2; run++ {
		if err := migrations.RunDropThreadOwner(app); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
		col, err = app.FindCollectionByNameOrId("mail_threads")
		if err != nil {
			t.Fatal(err)
		}
		if col.Fields.GetByName("owner") != nil {
			t.Errorf("run %d: `owner` is still a field", run+1)
		}
		if col.Fields.GetByName("muted") == nil {
			t.Errorf("run %d: the migration removed more than the owner", run+1)
		}
	}
}

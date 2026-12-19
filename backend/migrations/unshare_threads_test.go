// @file unshare_threads_test.go
// @description Test of migration 038c: `mail_threads` has no `shared` field and no shared index after the migrations, a database that still has them (as 019 made them) loses them, and a second run changes nothing.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestUnshareThreads(t *testing.T) {
	app := testutil.NewApp(t)
	col, err := app.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		t.Fatal(err)
	}
	if col.Fields.GetByName("shared") != nil || sqliteNames(t, app, "index", "mail_threads")["idx_mail_threads_shared"] {
		t.Fatal("mail_threads still has `shared` after the migrations")
	}

	// Put 019's shape back: the flag and its index.
	col.Fields.Add(&core.BoolField{Name: "shared"})
	col.AddIndex("idx_mail_threads_shared", false, "`shared`, `lastDate`", "`shared` = TRUE")
	if err := app.Save(col); err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 2; run++ {
		if err := migrations.RunUnshareThreads(app); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
		col, err = app.FindCollectionByNameOrId("mail_threads")
		if err != nil {
			t.Fatal(err)
		}
		if col.Fields.GetByName("shared") != nil {
			t.Errorf("run %d: `shared` is still a field", run+1)
		}
		if sqliteNames(t, app, "index", "mail_threads")["idx_mail_threads_shared"] {
			t.Errorf("run %d: the shared index is still there", run+1)
		}
		if col.Fields.GetByName("muted") == nil {
			t.Errorf("run %d: the migration removed more than the flag", run+1)
		}
	}
}

// @file drop_driver_index_test.go
// @description Test of migration 017: a database that still has the needsDriver column and its index loses both, keeps its rows, and a second run changes nothing.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestDropDriverIndexRemovesColumnAndIndexAndKeepsRows(t *testing.T) {
	app := testutil.NewApp(t)
	col, err := app.FindCollectionByNameOrId("dav_objects")
	if err != nil {
		t.Fatal(err)
	}
	if col.Fields.GetByName("needsDriver") != nil || sqliteNames(t, app, "index", "dav_objects")["idx_dav_objects_needs_driver"] {
		t.Fatal("a fresh database must not have the driver column or index")
	}

	// Rebuild the state of a database created before 017.
	col.Fields.Add(&core.BoolField{Name: "needsDriver"})
	col.AddIndex("idx_dav_objects_needs_driver", false, "`rangeStart`, `rangeEnd`", "`needsDriver` = 1 AND `deletedAt` = ''")
	if err := app.Save(col); err != nil {
		t.Fatal(err)
	}
	if !sqliteNames(t, app, "index", "dav_objects")["idx_dav_objects_needs_driver"] {
		t.Fatal("setup: index missing")
	}
	colls, err := app.FindFirstRecordByFilter("dav_collections", "slug = 'family'")
	if err != nil {
		t.Fatal(err)
	}
	rec := core.NewRecord(col)
	rec.Set("collection", colls.Id)
	rec.Set("href", "old.ics")
	rec.Set("uid", "old-uid")
	rec.Set("component", "VEVENT")
	rec.Set("data", "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n")
	rec.Set("needsDriver", true)
	if err := app.Save(rec); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := migrations.RunDropDriverIndex(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	after, err := app.FindCollectionByNameOrId("dav_objects")
	if err != nil {
		t.Fatal(err)
	}
	if after.Fields.GetByName("needsDriver") != nil {
		t.Error("needsDriver is still a field")
	}
	if sqliteNames(t, app, "index", "dav_objects")["idx_dav_objects_needs_driver"] {
		t.Error("the partial index is still there")
	}
	if _, err := app.FindFirstRecordByFilter("dav_objects", "uid = 'old-uid'"); err != nil {
		t.Errorf("the row was lost: %v", err)
	}
	if !sqliteNames(t, app, "index", "dav_objects")["idx_dav_objects_range"] {
		t.Error("the other indexes must stay")
	}
}

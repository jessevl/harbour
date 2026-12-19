// @file store_migrations_test.go
// @description Schema tests for migrations 010, 011, 012 and 016: fields and indexes exist, each runs twice, the family space is seeded once, and the full-text triggers follow live rows.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestStoreCollectionsHaveTheirFieldsAndIndexes(t *testing.T) {
	app := testutil.NewApp(t)
	want := map[string][]string{
		"dav_collections": {"owner", "kind", "component", "slug", "name", "hue", "description", "source", "computed", "work", "leaveOut", "order", "modseq", "purgedModseq", "ruleEpoch"},
		"contact_folders": {"book", "name", "icon", "order"},
		"dav_objects": {"collection", "href", "uid", "component", "data", "etag", "size", "modseq", "deletedAt", "folder", "dtstart", "dtend", "rangeStart", "rangeEnd",
			"allDay", "recurs", "tzid", "summary", "location", "notes", "place", "transp", "status", "class", "forPeople",
			"fn", "sortName", "kind", "bday", "bdayMD", "userRef", "version", "members"},
	}
	for name, fields := range want {
		col, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, f := range fields {
			if col.Fields.GetByName(f) == nil {
				t.Errorf("%s.%s missing", name, f)
			}
		}
		if col.ListRule != nil || col.ViewRule != nil || col.CreateRule != nil || col.UpdateRule != nil || col.DeleteRule != nil {
			t.Errorf("%s must have no API rules", name)
		}
	}
	indexes := map[string][]string{
		"dav_collections": {"idx_dav_collections_slug", "idx_dav_collections_owner"},
		"contact_folders": {"idx_contact_folders_book"},
		"dav_objects": {"idx_dav_objects_href", "idx_dav_objects_uid_live", "idx_dav_objects_modseq", "idx_dav_objects_range", "idx_dav_objects_uid",
			"idx_dav_objects_bday", "idx_dav_objects_place", "idx_dav_objects_folder", "idx_dav_objects_tombstones"},
		"dav_contact_keys": {"idx_dav_contact_keys_value"},
	}
	for table, names := range indexes {
		have := sqliteNames(t, app, "index", table)
		for _, n := range names {
			if !have[n] {
				t.Errorf("index %s on %s missing", n, table)
			}
		}
	}
	for _, table := range []string{"dav_collection_prefs", "dav_contact_keys", "dav_contact_dismissals", "dav_objects_fts"} {
		var n int
		if err := app.DB().NewQuery("SELECT COUNT(*) FROM sqlite_master WHERE name = {:n}").Bind(dbx.Params{"n": table}).Row(&n); err != nil || n != 1 {
			t.Errorf("table %s missing (%v)", table, err)
		}
	}
}

func TestStoreMigrationsRunTwice(t *testing.T) {
	app := testutil.NewApp(t)
	before := schemaSnapshot(t, app)
	var spaceBefore int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM dav_collections").Row(&spaceBefore); err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]func(core.App) error{
		"dav_collections": migrations.RunDavCollections, "contact_folders": migrations.RunContactFolders,
		"dav_objects": migrations.RunDavObjects, "family_space": migrations.RunFamilySpace, "drop_driver_index": migrations.RunDropDriverIndex,
	} {
		for i := 0; i < 2; i++ {
			if err := run(app); err != nil {
				t.Fatalf("%s, run %d: %v", name, i+1, err)
			}
		}
	}
	if after := schemaSnapshot(t, app); !equal(before, after) {
		t.Fatalf("schema changed:\nbefore: %v\nafter:  %v", before, after)
	}
	var spaceAfter int
	_ = app.DB().NewQuery("SELECT COUNT(*) FROM dav_collections").Row(&spaceAfter)
	if spaceBefore != 6 || spaceAfter != 6 {
		t.Errorf("family space has %d then %d collections, want 6 (family, meals, birthdays, care, public holidays, family-book)", spaceBefore, spaceAfter)
	}
	var folders int
	_ = app.DB().NewQuery("SELECT COUNT(*) FROM contact_folders").Row(&folders)
	if folders != 5 {
		t.Errorf("%d folders, want the five of the Family book", folders)
	}
}

func TestFamilySpaceGivesEveryExistingPersonTheirCollections(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	testutil.CreateAdmin(t, app, "jelle@example.com")
	if err := migrations.RunFamilySpace(app); err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunFamilySpace(app); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Slug string `db:"slug"`
		Kind string `db:"kind"`
	}
	if err := app.DB().NewQuery("SELECT slug, kind FROM dav_collections WHERE owner != '' ORDER BY slug").All(&rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Slug != "contacts" || rows[1].Slug != "personal" {
		t.Errorf("an adult gets personal and contacts once: %v", rows)
	}
	var n int
	_ = app.DB().NewQuery("SELECT COUNT(*) FROM contact_folders").Row(&n)
	if n != 7 {
		t.Errorf("%d folders, want 5 + Work and Everyone else", n)
	}
}

func TestFullTextTriggersIndexLiveRowsOnly(t *testing.T) {
	app := testutil.NewApp(t)
	var coll string
	if err := app.DB().NewQuery("SELECT id FROM dav_collections WHERE slug = 'family'").Row(&coll); err != nil {
		t.Fatal(err)
	}
	insert := func(id, summary, deleted string) {
		t.Helper()
		_, err := app.DB().NewQuery("INSERT INTO dav_objects (id, collection, href, uid, summary, deletedAt) VALUES ({:id}, {:c}, {:id}, {:id}, {:s}, {:d})").
			Bind(dbx.Params{"id": id, "c": coll, "s": summary, "d": deleted}).Execute()
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string) int {
		t.Helper()
		var n int
		if err := app.DB().NewQuery("SELECT COUNT(*) FROM dav_objects_fts WHERE dav_objects_fts MATCH {:q}").Bind(dbx.Params{"q": q}).Row(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	insert("a1", "Voetbal training", "")
	insert("a2", "Voetbal gone", "2026-11-01 10:00:00.000Z")
	if count("voetbal") != 1 {
		t.Errorf("live row only: %d", count("voetbal"))
	}
	if _, err := app.DB().NewQuery("UPDATE dav_objects SET summary = 'Zwemmen' WHERE id = 'a1'").Execute(); err != nil {
		t.Fatal(err)
	}
	if count("voetbal") != 0 || count("zwemmen") != 1 {
		t.Error("update must replace the indexed text")
	}
	if _, err := app.DB().NewQuery("UPDATE dav_objects SET deletedAt = '2026-11-02 10:00:00.000Z' WHERE id = 'a1'").Execute(); err != nil {
		t.Fatal(err)
	}
	if count("zwemmen") != 0 {
		t.Error("a tombstone must leave the index")
	}
	if _, err := app.DB().NewQuery("UPDATE dav_objects SET deletedAt = '' WHERE id = 'a1'").Execute(); err != nil {
		t.Fatal(err)
	}
	if count("zwemmen") != 1 {
		t.Error("a revived row must be indexed again")
	}
	if _, err := app.DB().NewQuery("DELETE FROM dav_objects WHERE id = 'a1'").Execute(); err != nil {
		t.Fatal(err)
	}
	if count("zwemmen") != 0 {
		t.Error("a deleted row must leave the index")
	}
}

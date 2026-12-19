// @file deleted_objects_test.go
// @description Test of migration 042r: `deleted_objects` has its columns and three indexes with their query plans; a second run changes nothing; a database from before the migration (live events and textless tombstones, no table) gets an empty table and its objects keep their text, ETags and modseqs.
package migrations_test

import (
	"context"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/calstore"
	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestDeletedObjectsMigration(t *testing.T) {
	app := testutil.NewApp(t)
	var cols []struct {
		Name string `db:"name"`
	}
	if err := app.DB().NewQuery("SELECT name FROM pragma_table_info('deleted_objects')").All(&cols); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, c := range cols {
		have[c.Name] = true
	}
	for _, c := range []string{"id", "object", "collection", "href", "uid", "data", "deletedBy", "via", "deletedAt"} {
		if !have[c] {
			t.Errorf("deleted_objects.%s missing", c)
		}
	}
	for _, q := range []struct{ sql, index string }{
		{"SELECT id FROM deleted_objects WHERE collection IN ({:v}, 'b') AND deletedAt >= {:v} ORDER BY deletedAt DESC, id LIMIT 200", "idx_deleted_objects_collection"},
		{"SELECT id FROM deleted_objects WHERE object = {:v} ORDER BY deletedAt DESC LIMIT 1", "idx_deleted_objects_object"},
		{"DELETE FROM deleted_objects WHERE deletedAt < {:v}", "idx_deleted_objects_at"},
	} {
		if plan := testutil.ExplainPlan(t, app, q.sql, dbx.Params{"v": "x"}); !strings.Contains(plan, q.index) {
			t.Errorf("%s does not use %s: %s", q.sql, q.index, plan)
		}
	}
	before := schemaSnapshot(t, app)
	if err := migrations.RunDeletedObjects(app); err != nil {
		t.Fatal(err)
	}
	if strings.Join(before, "\n") != strings.Join(schemaSnapshot(t, app), "\n") {
		t.Error("a second run changed the schema")
	}
}

// A server from before 042r has events and tombstones whose text is gone already: nothing is backfilled or touched.
func TestDeletedObjectsMigrationOnAnOlderDatabase(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	ctx := context.Background()
	store := calstore.New(app)
	fam, err := store.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	event := func(uid string) []byte {
		return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261101T100000Z\r\nDTSTART:20261111T160000Z\r\nSUMMARY:" + uid + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	}
	live, err := store.Put(ctx, fam.ID, "live.ics", event("live"), calstore.PutOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(ctx, fam.ID, "gone.ics", event("gone"), calstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, fam.ID, "gone.ics", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB().NewQuery("DROP TABLE deleted_objects").Execute(); err != nil {
		t.Fatal(err)
	}
	modseq := fam.Modseq
	if c, err := store.Collection(ctx, fam.ID); err == nil {
		modseq = c.Modseq
	}
	for i := 0; i < 2; i++ {
		if err := migrations.RunDeletedObjects(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM deleted_objects").Row(&n); err != nil || n != 0 {
		t.Errorf("deleted_objects: %d rows (%v); a tombstone has no text to keep", n, err)
	}
	got, err := store.Object(ctx, fam.ID, "live.ics")
	if err != nil || got.ETag != live.Object.ETag || got.Modseq != live.Object.Modseq || string(got.Data) != string(live.Object.Data) {
		t.Errorf("the live event changed: %+v %v", got, err)
	}
	if c, _ := store.Collection(ctx, fam.ID); c.Modseq != modseq {
		t.Errorf("modseq moved: %d, was %d", c.Modseq, modseq)
	}
	// A person's delete after the migration is kept.
	if err := store.DeleteKeeping(ctx, fam.ID, "live.ics", "", calstore.Deleter{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM deleted_objects").Row(&n); err != nil || n != 1 {
		t.Errorf("after a delete: %d rows (%v)", n, err)
	}
}

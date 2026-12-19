// @file object_source_message_test.go
// @description Tests of migration 036e: dav_objects has `sourceMessage` and its partial index; the backfill fills the column from the stored text of live events (either form of the Message-ID), leaves events without the property, tombstones and the text, ETag and modseq alone, and a second run changes nothing.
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

func TestObjectSourceMessageBackfillsFromTheText(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	objs, err := app.FindCollectionByNameOrId("dav_objects")
	if err != nil {
		t.Fatal(err)
	}
	if objs.Fields.GetByName("sourceMessage") == nil {
		t.Fatal("dav_objects.sourceMessage missing")
	}
	if !strings.Contains(strings.Join(objs.Indexes, "\n"), "idx_dav_objects_source") {
		t.Fatal("idx_dav_objects_source missing")
	}

	store := calstore.New(app)
	ctx := context.Background()
	if err := store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	fam, err := store.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	event := func(href, extra string) {
		t.Helper()
		data := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:" + href + "\r\nDTSTAMP:20261101T100000Z\r\n" +
			"DTSTART:20261110T140000Z\r\nDTEND:20261110T150000Z\r\nSUMMARY:x\r\n" + extra + "END:VEVENT\r\nEND:VCALENDAR\r\n"
		if _, err := store.Put(ctx, fam.ID, href, []byte(data), calstore.PutOptions{Via: "api"}); err != nil {
			t.Fatal(err)
		}
	}
	event("bracketed.ics", "X-HARBOUR-SOURCE:<a1@school.example>\r\n")
	event("bare.ics", "x-harbour-source:b2@school.example\r\n")
	event("none.ics", "")
	event("gone.ics", "X-HARBOUR-SOURCE:<c3@school.example>\r\n")
	if err := store.Delete(ctx, fam.ID, "gone.ics", ""); err != nil {
		t.Fatal(err)
	}

	type row struct {
		Href          string `db:"href"`
		SourceMessage string `db:"sourceMessage"`
		ETag          string `db:"etag"`
		Modseq        int64  `db:"modseq"`
		Data          string `db:"data"`
	}
	read := func() map[string]row {
		t.Helper()
		var rows []row
		if err := app.DB().NewQuery("SELECT href, sourceMessage, etag, modseq, data FROM dav_objects WHERE collection = {:c}").Bind(dbx.Params{"c": fam.ID}).All(&rows); err != nil {
			t.Fatal(err)
		}
		out := map[string]row{}
		for _, r := range rows {
			out[r.Href] = r
		}
		return out
	}
	// The rows as they stood before 036e: the column empty.
	if _, err := app.DB().NewQuery("UPDATE dav_objects SET sourceMessage = ''").Execute(); err != nil {
		t.Fatal(err)
	}
	before := read()

	want := map[string]string{"bracketed.ics": "a1@school.example", "bare.ics": "b2@school.example", "none.ics": "", "gone.ics": ""}
	for run := 1; run <= 2; run++ {
		if err := migrations.RunObjectSourceMessage(app); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		after := read()
		for href, w := range want {
			got := after[href]
			if got.SourceMessage != w {
				t.Errorf("run %d: %s sourceMessage = %q, want %q", run, href, got.SourceMessage, w)
			}
			if b := before[href]; got.ETag != b.ETag || got.Modseq != b.Modseq || got.Data != b.Data {
				t.Errorf("run %d: %s text, ETag or modseq changed", run, href)
			}
		}
	}
	found, err := store.BySource(ctx, []string{"a1@school.example", "b2@school.example", "c3@school.example"})
	if err != nil || len(found) != 2 {
		t.Fatalf("BySource after the backfill = %d, %v; want 2", len(found), err)
	}
}

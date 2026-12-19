// @file zonechange_test.go
// @description Tests the household-zone job: Start queues one job (a second change while it waits gets the same id), and Run rebuilds the index of a floating event and raises its collection's rule epoch.
package zonechange_test

import (
	"context"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/calstore"
	"harbour/internal/testutil"
	"harbour/internal/zonechange"
)

const floating = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:float\r\nDTSTAMP:20261101T100000Z\r\n" +
	"DTSTART:20261111T164500\r\nDTEND:20261111T181500\r\nSUMMARY:Dentist\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestStartQueuesOneJob(t *testing.T) {
	app := testutil.NewApp(t)
	ctx := context.Background()
	first, err := zonechange.Start(ctx, app)
	if err != nil || first == "" {
		t.Fatalf("start: %q %v", first, err)
	}
	second, err := zonechange.Start(ctx, app)
	if err != nil || second != first {
		t.Fatalf("a second change while the job waits: %q %v (first %q)", second, err, first)
	}
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM jobs WHERE type = {:t}").Bind(dbx.Params{"t": zonechange.Job}).Row(&n); err != nil || n != 1 {
		t.Fatalf("jobs = %d %v", n, err)
	}
}

func TestRunRebuildsTheIndex(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	ctx := context.Background()
	store := calstore.New(app)
	fam, err := store.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(ctx, fam.ID, "float.ics", []byte(floating), calstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB().NewQuery("UPDATE household SET timeZone = 'Asia/Tokyo'").Execute(); err != nil {
		t.Fatal(err)
	}
	var done, total int
	if err := zonechange.Run(ctx, zonechange.Deps{Store: store}, func(d, n int) { done, total = d, n }); err != nil {
		t.Fatal(err)
	}
	var start string
	if err := app.DB().NewQuery("SELECT dtstart FROM dav_objects WHERE href = 'float.ics'").Row(&start); err != nil || start != "2026-11-11 07:45:00.000Z" {
		t.Errorf("dtstart in Tokyo = %q %v", start, err)
	}
	after, _ := store.Collection(ctx, fam.ID)
	if after.RuleEpoch != fam.RuleEpoch+1 || done != total || total != 1 {
		t.Errorf("rule epoch %d -> %d, progress %d of %d", fam.RuleEpoch, after.RuleEpoch, done, total)
	}
}

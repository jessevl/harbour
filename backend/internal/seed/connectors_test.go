// @file connectors_test.go
// @description Tests the seeded connectors: Jelle's Work is an ICS feed connector whose first download is done (seven objects, none in the seed's week), read-only, with Mila at busy-place; the admin's Microsoft and Google apps are set; Mila has no connector.
package seed_test

import (
	"context"
	"testing"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/seed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

func TestWorkCalendarIsAFeed(t *testing.T) {
	app := testutil.NewApp(t)
	if err := seed.Ensure(app, ""); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	store := calstore.New(app)
	jelle, _ := app.FindAuthRecordByEmail("users", "jelle@harbour.test")
	mila, _ := app.FindAuthRecordByEmail("users", "mila@harbour.test")
	work, err := store.CollectionBySlug(ctx, jelle.Id, "calendar", "work")
	if err != nil {
		t.Fatal(err)
	}
	if work.Source != "ics" || !work.Work || !work.LeaveOut || work.Connector == "" || !work.ReadOnly() {
		t.Fatalf("work = %+v", work)
	}
	objs, err := store.List(ctx, work.ID, false)
	if err != nil || len(objs) != 7 {
		t.Fatalf("%d objects, %v", len(objs), err)
	}
	// Nothing falls in the seed week (9 to 15 November 2026), so its 23 events hold.
	for _, o := range objs {
		if o.Index.DTStart.Before(mustDay(2026, 11, 16)) {
			t.Errorf("%s starts %s, inside or before the seed's week", o.UID, o.Index.DTStart)
		}
	}
	rules, _ := visibility.New(app, store).Rules(ctx, work.ID)
	if len(rules) != 1 || rules[0].Viewer != "user:"+mila.Id || rules[0].Level != visibility.BusyPlace {
		t.Errorf("rules = %+v", rules)
	}
	var n int
	_ = app.DB().NewQuery("SELECT COUNT(*) FROM connectors WHERE provider = 'ics' AND user = {:u}").Bind(map[string]any{"u": jelle.Id}).Row(&n)
	if n != 1 {
		t.Errorf("%d feed connectors for Jelle", n)
	}
	_ = app.DB().NewQuery("SELECT COUNT(*) FROM connectors WHERE user = {:u}").Bind(map[string]any{"u": mila.Id}).Row(&n)
	if n != 0 {
		t.Error("Mila must have no connector, so onboarding can be walked")
	}
	var ms, g string
	_ = app.DB().NewQuery("SELECT clientId FROM connector_apps WHERE provider = 'microsoft'").Row(&ms)
	_ = app.DB().NewQuery("SELECT clientId FROM connector_apps WHERE provider = 'google'").Row(&g)
	if ms == "" || g == "" {
		t.Errorf("apps = %q %q", ms, g)
	}
}

func mustDay(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

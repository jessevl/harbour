// @file public_holidays_test.go
// @description Tests of migration 043h: the family space's computed Public holidays calendar exists once, and a second run (also after EnsureFamilySpace) changes nothing.
package migrations_test

import (
	"context"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestPublicHolidaysMigration(t *testing.T) {
	app := testutil.NewApp(t)
	count := func() int {
		var n int
		if err := app.DB().NewQuery("SELECT COUNT(*) FROM dav_collections WHERE owner = '' AND kind = 'calendar' AND slug = 'public-holidays' AND computed = 'holidays' AND source = 'computed' AND name = 'Public holidays'").Row(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count() != 1 {
		t.Fatalf("the Public holidays collection is missing: %d", count())
	}
	// A household from before the migration: the row is gone, the migration brings it back.
	if _, err := app.DB().NewQuery("DELETE FROM dav_collections WHERE slug = 'public-holidays'").Execute(); err != nil {
		t.Fatal(err)
	}
	for _, run := range []func() error{
		func() error { return migrations.RunPublicHolidays(app) },
		func() error { return migrations.RunPublicHolidays(app) },
		func() error { return calstore.New(app).EnsureFamilySpace(context.Background()) },
	} {
		if err := run(); err != nil {
			t.Fatal(err)
		}
	}
	if count() != 1 {
		t.Errorf("after the runs there are %d Public holidays collections", count())
	}
}

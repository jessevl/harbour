// @file push_care_migrations_test.go
// @description Tests of migrations 032 (push) and 033 (the Care calendar): fields, indexes with their query plans, no API rules, the family space's computed care collection, and a second run (also after EnsureFamilySpace) that changes nothing.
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

func TestPushMigration(t *testing.T) {
	app := testutil.NewApp(t)
	for name, fields := range map[string][]string{
		"push_subscriptions": {"user", "endpoint", "p256dh", "auth", "label", "lastUsedAt", "failures"},
		"push_keys":          {"public", "private"},
	} {
		c, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, f := range fields {
			if c.Fields.GetByName(f) == nil {
				t.Errorf("%s.%s missing", name, f)
			}
		}
		if c.ListRule != nil || c.ViewRule != nil || c.CreateRule != nil || c.UpdateRule != nil || c.DeleteRule != nil {
			t.Errorf("%s has API rules", name)
		}
	}
	for _, q := range []struct{ sql, index string }{
		{"SELECT id FROM push_subscriptions WHERE user = {:v}", "idx_push_subscriptions_user"},
		{"SELECT id FROM push_subscriptions WHERE endpoint = {:v}", "idx_push_subscriptions_endpoint"},
	} {
		if plan := testutil.ExplainPlan(t, app, q.sql, dbx.Params{"v": "x"}); !strings.Contains(plan, q.index) {
			t.Errorf("%s scans: %s", q.sql, plan)
		}
	}
}

func TestCareCalendarMigration(t *testing.T) {
	app := testutil.NewApp(t)
	count := func() int {
		var n int
		if err := app.DB().NewQuery("SELECT COUNT(*) FROM dav_collections WHERE owner = '' AND slug = 'care' AND computed = 'care' AND source = 'computed' AND hue = 'yellow'").Row(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count() != 1 {
		t.Fatalf("the care collection is missing: %d", count())
	}
	before := schemaSnapshot(t, app)
	for _, run := range []func() error{
		func() error { return migrations.RunPush(app) },
		func() error { return migrations.RunCareCollection(app) },
		func() error { return calstore.New(app).EnsureFamilySpace(context.Background()) },
	} {
		if err := run(); err != nil {
			t.Fatal(err)
		}
	}
	if count() != 1 {
		t.Errorf("a second run made %d care collections", count())
	}
	if strings.Join(before, "\n") != strings.Join(schemaSnapshot(t, app), "\n") {
		t.Error("the schema changed on the second run")
	}
}

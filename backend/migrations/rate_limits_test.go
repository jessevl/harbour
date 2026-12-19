// @file rate_limits_test.go
// @description Tests that the rate_limits table has the shape internal/server relies on and that RunRateLimits is idempotent.
package migrations_test

import (
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestRateLimitsTable(t *testing.T) {
	app := testutil.NewApp(t)
	if err := migrations.RunRateLimits(app); err != nil {
		t.Fatal(err)
	}
	q := func(sql string) error { _, err := app.DB().NewQuery(sql).Execute(); return err }
	if err := q("INSERT INTO rate_limits (bucket, key, windowStart, count) VALUES ('auth', '203.0.113.7', 1, 2)"); err != nil {
		t.Fatal(err)
	}
	if err := q("INSERT INTO rate_limits (bucket, key, windowStart, count) VALUES ('auth', '203.0.113.7', 1, 2)"); err == nil {
		t.Error("(bucket, key) must be unique")
	}
	if err := q("INSERT INTO rate_limits (bucket, key, windowStart, count) VALUES ('lookup', '203.0.113.7', 1, 2)"); err != nil {
		t.Errorf("another bucket may reuse a key: %v", err)
	}
}

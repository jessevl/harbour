// @file compass_ai_test.go
// @description Test of migration 052: `compass_config` and `mail_ai` exist after the migrations with the thread
// index, a second run keeps the rows, and the AI rows' thread lookup uses the index.
package migrations_test

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestCompassAI(t *testing.T) {
	app := testutil.NewApp(t)
	if _, err := app.DB().NewQuery("INSERT INTO compass_config (key, value) VALUES ('url', 'http://compass:8040')").Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB().NewQuery("INSERT INTO mail_ai (key, kind, thread, state, createdAt) VALUES ('gist:t1', 'gist', 't1', 'ok', 1)").Execute(); err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunCompassAI(app); err != nil {
		t.Fatalf("second run: %v", err)
	}
	var n int
	if err := app.DB().NewQuery("SELECT (SELECT COUNT(*) FROM compass_config) + (SELECT COUNT(*) FROM mail_ai)").Row(&n); err != nil || n != 2 {
		t.Errorf("rows after a second run = %d (%v)", n, err)
	}
	plan := testutil.ExplainPlan(t, app, "SELECT key FROM mail_ai WHERE thread = {:t} AND state = 'ok'", dbx.Params{"t": "t1"})
	if !strings.Contains(plan, "idx_mail_ai_thread") {
		t.Errorf("the thread's rows are not read through the index: %s", plan)
	}
}

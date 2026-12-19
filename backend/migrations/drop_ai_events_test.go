// @file drop_ai_events_test.go
// @description Test of migration 053a: the `events` rows of `mail_ai` and the AI findings nobody added go; the other
// AI rows, the rules' findings and an AI finding a person added stay; a second run changes nothing.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestDropAIEvents(t *testing.T) {
	app := testutil.NewApp(t)
	exec := func(q string, p dbx.Params) {
		t.Helper()
		if _, err := app.DB().NewQuery(q).Bind(p).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO mail_ai (key, kind, thread, state, createdAt) VALUES ('events:m1', 'events', 't1', 'none', 1), ('gist:t1', 'gist', 't1', 'ok', 1)", nil)
	for _, f := range []struct{ id, key, state string }{
		{"f1aaaaaaaaaaaaa", "ai:0123", "offered"},
		{"f2aaaaaaaaaaaaa", "ai:4567", "dismissed"},
		{"f3aaaaaaaaaaaaa", "ai:89ab", "accepted"},
		{"f4aaaaaaaaaaaaa", "event:sports", "offered"},
	} {
		exec("INSERT INTO mail_findings (id, thread, message, kind, key, state) VALUES ({:id}, 't1', 'm1', 'event', {:key}, {:state})",
			dbx.Params{"id": f.id, "key": f.key, "state": f.state})
	}
	for run := 1; run <= 2; run++ {
		if err := migrations.RunDropAIEvents(app); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		var ai, findings []string
		if err := app.DB().NewQuery("SELECT key FROM mail_ai ORDER BY key").Column(&ai); err != nil {
			t.Fatal(err)
		}
		if err := app.DB().NewQuery("SELECT key FROM mail_findings ORDER BY key").Column(&findings); err != nil {
			t.Fatal(err)
		}
		if len(ai) != 1 || ai[0] != "gist:t1" {
			t.Errorf("run %d: mail_ai keeps %v", run, ai)
		}
		if len(findings) != 2 || findings[0] != "ai:89ab" || findings[1] != "event:sports" {
			t.Errorf("run %d: findings kept %v", run, findings)
		}
	}
}

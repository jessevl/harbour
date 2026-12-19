// @file sessions_test.go
// @description Test of migration 041s: `sessions` has its fields, no API rules and its two indexes with their query plans; a second run changes nothing, and a database from before the migration (no sessions table, people already there) gets the table and keeps its people.
package migrations_test

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestSessionsMigration(t *testing.T) {
	app := testutil.NewApp(t)
	c, err := app.FindCollectionByNameOrId("sessions")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"person", "userAgent", "ip", "lastSeen", "created", "updated"} {
		if c.Fields.GetByName(f) == nil {
			t.Errorf("sessions.%s missing", f)
		}
	}
	if c.ListRule != nil || c.ViewRule != nil || c.CreateRule != nil || c.UpdateRule != nil || c.DeleteRule != nil {
		t.Error("sessions has API rules")
	}
	for _, q := range []struct{ sql, index string }{
		{"SELECT id, userAgent, ip, created, lastSeen FROM sessions WHERE person = {:v} ORDER BY lastSeen DESC, id", "idx_sessions_person"},
		{"DELETE FROM sessions WHERE person = {:v}", "idx_sessions_person"},
		{"SELECT id FROM sessions WHERE lastSeen < {:v}", "idx_sessions_last_seen"},
	} {
		if plan := testutil.ExplainPlan(t, app, q.sql, dbx.Params{"v": "x"}); !strings.Contains(plan, q.index) {
			t.Errorf("%s scans: %s", q.sql, plan)
		}
	}
	before := schemaSnapshot(t, app)
	if err := migrations.RunSessions(app); err != nil {
		t.Fatal(err)
	}
	if strings.Join(before, "\n") != strings.Join(schemaSnapshot(t, app), "\n") {
		t.Error("a second run changed the schema")
	}
}

// A server from before 041s has people and no sessions table; their tokens carry no session (internal/sessions tests).
func TestSessionsMigrationOnAnOlderDatabase(t *testing.T) {
	app := testutil.NewApp(t)
	mila := testutil.CreateAdult(t, app, "mila@example.com")
	c, _ := app.FindCollectionByNameOrId("sessions")
	if err := app.Delete(c); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := migrations.RunSessions(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	if _, err := app.FindCollectionByNameOrId("sessions"); err != nil {
		t.Fatalf("sessions not made: %v", err)
	}
	if _, err := app.FindRecordById("users", mila.Id); err != nil {
		t.Errorf("a person was lost: %v", err)
	}
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM sessions").Row(&n); err != nil || n != 0 {
		t.Errorf("sessions: %d rows (%v); there is nothing to backfill", n, err)
	}
}

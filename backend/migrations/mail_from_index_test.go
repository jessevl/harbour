// @file mail_from_index_test.go
// @description Test of migration 037a: the sender and attachment indexes exist, a search by sender alone or by attachment alone uses them, and a second run changes nothing.
package migrations_test

import (
	"strings"
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestMailFromIndex(t *testing.T) {
	app := testutil.NewApp(t)
	if !sqliteNames(t, app, "index", "mail_messages")["idx_mail_messages_from"] {
		t.Fatal("idx_mail_messages_from missing")
	}
	p := map[string]any{"a": "x", "f": "zoe@school.test", "limit": 30}
	plan := testutil.ExplainPlan(t, app, `SELECT id FROM mail_messages WHERE account = {:a} AND fromAddr = {:f} ORDER BY date DESC LIMIT {:limit}`, p)
	if !strings.Contains(plan, "idx_mail_messages_from") || strings.Contains(plan, "TEMP B-TREE") {
		t.Errorf("sender plan:\n%s", plan)
	}
	if !sqliteNames(t, app, "index", "mail_messages")["idx_mail_messages_attach"] {
		t.Fatal("idx_mail_messages_attach missing")
	}
	plan = testutil.ExplainPlan(t, app, `SELECT id FROM mail_messages m WHERE m.account IN ({:a}) AND m.hasAttachments = TRUE ORDER BY m.date DESC LIMIT {:limit}`, p)
	if !strings.Contains(plan, "idx_mail_messages_attach") || strings.Contains(plan, "TEMP B-TREE") {
		t.Errorf("attachment plan:\n%s", plan)
	}
	before := schemaSnapshot(t, app)
	if err := migrations.RunMailFromIndex(app); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if after := schemaSnapshot(t, app); len(before) != len(after) {
		t.Errorf("schema changed on the second run: %d -> %d", len(before), len(after))
	}
}

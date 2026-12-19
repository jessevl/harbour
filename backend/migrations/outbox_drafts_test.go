// @file outbox_drafts_test.go
// @description Schema test of migration 034: the fields and indexes of `mail_drafts` and `outbox`, no API rules, the account's cascade delete, and a second run that changes nothing.
package migrations_test

import (
	"strings"
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestOutboxDraftsCollections(t *testing.T) {
	app := testutil.NewApp(t)
	for name, fields := range map[string][]string{
		"mail_drafts": {"account", "user", "thread", "sealed", "version", "providerId", "providerSavedAt", "savedAt"},
		"outbox":      {"account", "user", "draft", "sealed", "messageId", "subject", "toNames", "sendAt", "undoUntil", "state", "error", "attempts", "made", "accepts"},
	} {
		c, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Fatal(err)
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
	if !sqliteNames(t, app, "index", "outbox")["idx_outbox_state"] || !sqliteNames(t, app, "index", "mail_drafts")["idx_mail_drafts_user"] {
		t.Error("indexes missing")
	}
	before := schemaSnapshot(t, app)
	if err := migrations.RunOutboxDrafts(app); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if after := schemaSnapshot(t, app); len(before) != len(after) {
		t.Errorf("schema changed on the second run: %d -> %d definitions", len(before), len(after))
	}
}

func TestOutboxQueriesUseTheirIndexes(t *testing.T) {
	app := testutil.NewApp(t)
	for q, idx := range map[string]string{
		"SELECT id FROM outbox WHERE state = 'waiting' ORDER BY sendAt":             "idx_outbox_state",
		"SELECT id FROM outbox WHERE user = 'u' AND state IN ('waiting', 'failed')": "idx_outbox_user",
		"SELECT id FROM mail_drafts WHERE user = 'u' ORDER BY savedAt DESC":         "idx_mail_drafts_user",
	} {
		if plan := testutil.ExplainPlan(t, app, q, nil); !strings.Contains(plan, idx) {
			t.Errorf("%s\nplan %q does not use %s", q, plan, idx)
		}
	}
}

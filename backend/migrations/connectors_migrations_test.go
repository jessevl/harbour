// @file connectors_migrations_test.go
// @description Tests of migrations 027 to 030: the connectors collection, the connector columns of dav_collections (and that earlier rows keep connector = ”), the SQL side tables and their query plans, the flows and apps collections, and that every migration runs twice without changing the schema.
package migrations_test

import (
	"fmt"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestConnectorMigrationsSchema(t *testing.T) {
	app := testutil.NewApp(t)
	for name, fields := range map[string][]string{
		"connectors": {"user", "provider", "account", "label", "tokens", "state", "stateWords", "failCount", "firstFailAt", "since", "lastSyncAt",
			"lastChangeAt", "nextSyncAt", "permissions", "copyMode", "newEventsTo", "schedule", "feed", "scopes", "remotes"},
		"connect_flows":   {"user", "provider", "state", "secret", "purpose", "returnTo", "userCode", "verificationUri", "interval", "expiresAt", "connector", "error"},
		"connector_apps":  {"provider", "clientId", "clientSecret", "updatedBy"},
		"dav_collections": {"connector", "remote"},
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
		if name != "dav_collections" && (c.ListRule != nil || c.ViewRule != nil || c.CreateRule != nil || c.UpdateRule != nil || c.DeleteRule != nil) {
			t.Errorf("%s has API rules; connector data is reached through internal/connectors only", name)
		}
	}
	for _, tbl := range []string{"connector_items", "connector_cursors", "connector_log"} {
		if len(sqliteNames(t, app, "table", tbl)) == 0 {
			t.Errorf("table %s missing", tbl)
		}
	}
	if !sqliteNames(t, app, "index", "connectors")["idx_connectors_account"] {
		t.Error("the unique (user, provider, account) index is missing")
	}
}

func TestConnectorMigrationsRunTwice(t *testing.T) {
	app := testutil.NewApp(t)
	before := schemaSnapshot(t, app)
	if err := migrations.RunConnectors(app); err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunConnectorCollections(app); err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunConnectorTables(app); err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunConnectFlows(app); err != nil {
		t.Fatal(err)
	}
	after := schemaSnapshot(t, app)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Error("the schema changed on the second run")
	}
}

func TestConnectorMigrationsBackfill(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	// A collection written before connectors (no connector columns set) reads back with empty values.
	_, err := app.DB().NewQuery("INSERT INTO dav_collections (id, owner, kind, component, slug, name, hue, description, source, computed, work, leaveOut, `order`, modseq, purgedModseq, ruleEpoch, created, updated) " +
		"VALUES ('old0000000000aa', '', 'calendar', 'VEVENT', 'old', 'Old', 'blue', '', 'local', '', 0, 0, 1, 0, 0, 0, '', '')").Execute()
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunConnectorCollections(app); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Connector string `db:"connector"`
		Remote    string `db:"remote"`
	}
	if err := app.DB().NewQuery("SELECT connector, remote FROM dav_collections").All(&rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("no collections")
	}
	for _, r := range rows {
		if r.Connector != "" || r.Remote != "" {
			t.Errorf("row %+v has connector data", r)
		}
	}
}

func TestConnectorQueryPlans(t *testing.T) {
	app := testutil.NewApp(t)
	// SQLite scans tiny tables whatever the indexes; fill them and let it learn the sizes, as a household's database would.
	for i := 0; i < 300; i++ {
		n := fmt.Sprintf("%04d", i)
		for _, q := range []string{
			"INSERT INTO dav_collections (id, owner, kind, component, slug, name, source, connector) VALUES ('c" + n + "', '', 'calendar', 'VEVENT', 's" + n + "', 'n', 'graph', 'k" + n + "')",
			"INSERT INTO connector_items (collection, href, connector, remoteId) VALUES ('c" + n + "', 'h', 'k', 'r" + n + "')",
			"INSERT INTO connector_log (id, connector, at, result) VALUES ('l" + n + "', 'k" + n + "', 'a" + n + "', 'changed')",
			"INSERT INTO connectors (id, user, provider, account, state, nextSyncAt) VALUES ('k" + n + "', 'u', 'ics', 'a" + n + "', 'ok', 'a" + n + "')",
		} {
			if _, err := app.DB().NewQuery(q).Execute(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := app.DB().NewQuery("ANALYZE").Execute(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, sql, want string }{
		{"item by remote id", "SELECT href FROM connector_items WHERE collection = {:c} AND remoteId = {:r}", "idx_connector_items_remote"},
		{"item by href", "SELECT remoteId FROM connector_items WHERE collection = {:c} AND href = {:h}", "PRIMARY KEY"},
		{"collections of a connector", "SELECT id FROM dav_collections WHERE connector = {:c}", "idx_dav_collections_connector"},
		{"connectors due", "SELECT id FROM connectors WHERE state = {:s} AND nextSyncAt <= {:n}", "idx_connectors_due"},
		{"log of a connector", "SELECT id FROM connector_log WHERE connector = {:c} ORDER BY at DESC LIMIT 50", "idx_connector_log_at"},
	} {
		plan := testutil.ExplainPlan(t, app, c.sql, dbx.Params{"c": "x", "r": "x", "h": "x", "s": "ok", "n": "a0010"})
		if !strings.Contains(plan, c.want) || strings.Contains(plan, "SCAN") {
			t.Errorf("%s: plan = %q, want %s and no scan", c.name, plan, c.want)
		}
	}
}

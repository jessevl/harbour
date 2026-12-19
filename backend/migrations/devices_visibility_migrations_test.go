// @file devices_visibility_migrations_test.go
// @description Schema tests for migrations 013 and 014: fields and indexes exist, each runs twice, and the rule index keeps a collection's and an owner's rules apart.
package migrations_test

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestDevicesAndVisibilityRulesExistAndRunTwice(t *testing.T) {
	app := testutil.NewApp(t)
	want := map[string][]string{
		"devices":          {"user", "name", "kind", "platform", "books", "companion", "hash", "lastSeenAt", "lastClient", "revokedAt", "setupHash", "setupSealed", "setupExpiresAt", "created", "updated"},
		"visibility_rules": {"collection", "owner", "viewer", "level", "created", "updated"},
	}
	for name, fields := range want {
		col, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Fatalf("%s missing: %v", name, err)
		}
		for _, f := range fields {
			if col.Fields.GetByName(f) == nil {
				t.Errorf("%s.%s missing", name, f)
			}
		}
		for _, rule := range []*string{col.ListRule, col.ViewRule, col.CreateRule, col.UpdateRule, col.DeleteRule} {
			if rule != nil {
				t.Errorf("%s has an API rule (%q): it is reached only through endpoints", name, *rule)
			}
		}
	}
	have := sqliteNames(t, app, "index", "devices")
	for _, idx := range []string{"idx_devices_user", "idx_devices_setup"} {
		if !have[idx] {
			t.Errorf("index %s missing", idx)
		}
	}
	if !sqliteNames(t, app, "index", "visibility_rules")["idx_visibility_rules"] {
		t.Error("index idx_visibility_rules missing")
	}
	var sql string
	if err := app.DB().NewQuery("SELECT sql FROM sqlite_master WHERE name = 'idx_devices_setup'").Row(&sql); err != nil || !strings.Contains(sql, "WHERE") {
		t.Errorf("idx_devices_setup must be partial: %q (%v)", sql, err)
	}

	before := schemaSnapshot(t, app)
	for name, run := range map[string]func(core.App) error{"devices": migrations.RunDevices, "visibility_rules": migrations.RunVisibilityRules} {
		for i := 0; i < 2; i++ {
			if err := run(app); err != nil {
				t.Fatalf("%s, run %d: %v", name, i+1, err)
			}
		}
	}
	if after := schemaSnapshot(t, app); !equal(before, after) {
		t.Fatalf("schema changed:\nbefore: %v\nafter:  %v", before, after)
	}
}

func TestVisibilityRuleIsUniquePerTargetAndViewer(t *testing.T) {
	app := testutil.NewApp(t)
	col, _ := app.FindCollectionByNameOrId("visibility_rules")
	jelle := testutil.CreateAdmin(t, app, "jelle@example.org")
	if err := migrations.RunFamilySpace(app); err != nil {
		t.Fatal(err)
	}
	var family string
	if err := app.DB().NewQuery("SELECT id FROM dav_collections WHERE slug = 'family'").Row(&family); err != nil {
		t.Fatal(err)
	}
	save := func(collection, owner, viewer string) error {
		r := core.NewRecord(col)
		r.Set("collection", collection)
		r.Set("owner", owner)
		r.Set("viewer", viewer)
		r.Set("level", "busy")
		return app.Save(r)
	}
	for _, ok := range [][3]string{{family, "", "role:kid"}, {"", jelle.Id, "role:kid"}, {family, "", "role:adult"}, {family, "", "sitter"}} {
		if err := save(ok[0], ok[1], ok[2]); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	if err := save(family, "", "role:kid"); err == nil {
		t.Error("the same viewer twice for one collection was accepted")
	}
	if err := save("", jelle.Id, "role:kid"); err == nil {
		t.Error("the same viewer twice for one owner's defaults was accepted")
	}
	for _, bad := range []string{"everyone", "role:boss", "user:short", "Role:kid"} {
		if err := save(family, "", bad); err == nil {
			t.Errorf("viewer %q was accepted", bad)
		}
	}
}

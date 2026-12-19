// @file care_migrations_test.go
// @description Schema tests of migrations 021 to 025 (the care tables; 026's contracts are dropped by 054, drop_care_contracts_test.go): fields, indexes, no API rules, a second run that changes nothing, and the cascade from a person to their rules.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestCareCollections(t *testing.T) {
	app := testutil.NewApp(t)
	want := map[string][]string{
		"places":         {"name", "kind", "card", "children", "hours", "closedCalendar", "closedTerm", "closedDays", "closedLike", "site", "collectsFrom", "groupName", "leader", "pickupNote", "mail", "invoicesTo", "extraDays"},
		"care_rules":     {"series", "child", "weekday", "kind", "place", "people", "halves", "from", "to", "follows", "weeks", "start", "end", "termOnly", "drop", "pick", "draft", "source", "createdBy"},
		"care_overrides": {"date", "child", "reason", "replaces", "block", "pair", "state", "ask", "createdBy"},
		"care_closures":  {"place", "from", "to", "times", "allGroups", "label", "source"},
		"handoffs":       {"date", "weekday", "start", "end", "time", "kind", "children", "by", "event", "createdBy"},
		"handoff_marks":  {"leg", "date", "by", "time", "state", "at", "doneBy", "ask"},
		"helper_away":    {"helpers", "from", "to", "createdBy"},
		"care_asks":      {"from", "to", "kind", "date", "children", "text", "proposal", "target", "state", "answeredBy", "answeredAt", "sent"},
		"care_ask_links": {"ask", "helper", "tokenHash", "expiresAt", "usedAt"},
	}
	for name, fields := range want {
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
	for table, idx := range map[string][]string{
		"care_rules":     {"idx_care_rules_child", "idx_care_rules_series", "idx_care_rules_end"},
		"care_overrides": {"idx_care_overrides_date", "idx_care_overrides_child"},
		"care_closures":  {"idx_care_closures_place"},
		"handoffs":       {"idx_handoffs_date", "idx_handoffs_weekday"},
		"handoff_marks":  {"idx_handoff_marks_leg", "idx_handoff_marks_date"},
		"helper_away":    {"idx_helper_away_to"},
		"care_asks":      {"idx_care_asks_state"},
		"care_ask_links": {"idx_care_ask_links_token"},
	} {
		have := sqliteNames(t, app, "index", table)
		for _, i := range idx {
			if !have[i] {
				t.Errorf("index %s on %s missing", i, table)
			}
		}
	}
	before := schemaSnapshot(t, app)
	for name, run := range map[string]func(core.App) error{
		"021": migrations.RunCarePlaces, "022": migrations.RunCareRules, "023": migrations.RunCareOverrides,
		"024": migrations.RunCareHandoffs, "025": migrations.RunCareHelpers,
	} {
		if err := run(app); err != nil {
			t.Fatalf("%s second run: %v", name, err)
		}
	}
	if after := schemaSnapshot(t, app); len(before) != len(after) {
		t.Errorf("schema changed on the second run: %d -> %d definitions", len(before), len(after))
	}
}

func TestCareRulesGoWithTheirChild(t *testing.T) {
	app := testutil.NewApp(t)
	pip := testutil.CreatePerson(t, app, testutil.Person{Name: "Pip", Role: "kid"})
	col, _ := app.FindCollectionByNameOrId("care_rules")
	r := core.NewRecord(col)
	r.Set("child", pip.Id)
	r.Set("kind", "home")
	r.Set("weekday", 5)
	r.Set("from", "08:00")
	r.Set("to", "18:00")
	if err := app.Save(r); err != nil {
		t.Fatal(err)
	}
	if err := app.Delete(pip); err != nil {
		t.Fatal(err)
	}
	if n, _ := app.CountRecords("care_rules"); n != 0 {
		t.Errorf("%d rules left after the child was removed", n)
	}
}

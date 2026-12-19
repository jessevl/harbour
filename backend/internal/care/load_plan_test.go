// @file load_plan_test.go
// @description Query-plan tests of the loader's hot reads: rules overlapping a window, overrides and marks by date, stored handoffs by date and by weekday, asks by state and date, answer links by token hash. Each must use an index (no full table scan).
package care

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/testutil"
)

func TestLoaderQueriesUseIndexes(t *testing.T) {
	app := testutil.NewApp(t)
	window := dbx.Params{"from": "2026-11-09", "to": "2026-11-15"}
	cases := []struct {
		name, table, where string
		params             dbx.Params
		index              string
	}{
		{"rules overlapping the window", tRules, whereRules, window, "idx_care_rules_end"},
		{"a child's rules", tRules, "`child` = {:child} AND " + whereRules, dbx.Params{"child": "x", "from": "2026-11-09", "to": "2026-11-15"}, "idx_care_rules"},
		{"overrides by date", tOverrides, whereOverrides, window, "idx_care_overrides_date"},
		{"a child's overrides by date", tOverrides, "`child` = {:child} AND " + whereOverrides, dbx.Params{"child": "x", "from": "2026-11-09", "to": "2026-11-15"}, "idx_care_overrides_child"},
		{"marks by date", tMarks, whereMarks, window, "idx_handoff_marks_date"},
		{"stored handoffs by date and weekday", tHandoffs, whereHandoffs, window, "idx_handoffs_"},
		{"asks by state and date", tAsks, whereAsks, window, "idx_care_asks_state"},
		{"away by end", tAway, "`to` >= {:from}", window, "idx_helper_away_to"},
		{"links by token hash", tLinks, "`tokenHash` = {:h}", dbx.Params{"h": "abc"}, "idx_care_ask_links_token"},
	}
	for _, c := range cases {
		plan := testutil.ExplainPlan(t, app, "SELECT * FROM "+c.table+" WHERE "+c.where, c.params)
		if !strings.Contains(plan, c.index) || strings.Contains(plan, "SCAN "+c.table) {
			t.Errorf("%s: plan does not use %s:\n%s", c.name, c.index, plan)
		}
	}
}

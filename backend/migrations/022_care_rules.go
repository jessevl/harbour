// @file 022_care_rules.go
// @description Migration 022: the `care_rules` collection, one row per child, weekday and block of the usual week.
// Used by: the migration runner, internal/care. Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunCareRules, nil)
}

// RunCareRules applies migration 022; it is idempotent.
func RunCareRules(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	places, err := app.FindCollectionByNameOrId("places")
	if err != nil {
		return fmt.Errorf("022 needs places (021): %w", err)
	}
	_, _, err = careCollection(app, "care_rules", func(c *core.Collection) error {
		c.Fields.Add(
			careText("series"),
			&core.RelationField{Name: "child", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.NumberField{Name: "weekday", OnlyInt: true, Min: careFloat(1), Max: careFloat(7)},
			&core.SelectField{Name: "kind", MaxSelect: 1, Required: true, Values: []string{"school", "pre", "day", "bso", "helper-ours", "helper-theirs", "home"}},
			&core.RelationField{Name: "place", CollectionId: places.Id, MaxSelect: 1},
			careJSON("people"),
			careJSON("halves"),
			careText("from"),
			careText("to"),
			&core.BoolField{Name: "follows"},
			&core.SelectField{Name: "weeks", MaxSelect: 1, Values: []string{"every", "A", "B"}},
			careText("start"),
			careText("end"),
			&core.BoolField{Name: "termOnly"},
			careJSON("drop"),
			careJSON("pick"),
			&core.BoolField{Name: "draft"},
			careJSON("source"),
			careText("createdBy"),
		)
		c.AddIndex("idx_care_rules_child", false, "`child`, `weekday`", "")
		c.AddIndex("idx_care_rules_series", false, "`series`", "")
		c.AddIndex("idx_care_rules_end", false, "`end`", "")
		return nil
	})
	return err
}

func careFloat(f float64) *float64 { return &f }

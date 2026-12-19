// @file 023_care_overrides.go
// @description Migration 023: `care_overrides` (one-off changes of a child's day: swaps, sick days, covers, extra days, events) and `care_closures` (a place's closed days that its calendar does not list).
// Used by: the migration runner, internal/care. Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunCareOverrides, nil)
}

// RunCareOverrides applies migration 023; it is idempotent.
func RunCareOverrides(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	places, err := app.FindCollectionByNameOrId("places")
	if err != nil {
		return fmt.Errorf("023 needs places (021): %w", err)
	}
	if _, _, err := careCollection(app, "care_overrides", func(c *core.Collection) error {
		c.Fields.Add(
			careText("date"),
			&core.RelationField{Name: "child", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.SelectField{Name: "reason", MaxSelect: 1, Required: true, Values: []string{"swap", "sick", "cover", "extra", "event"}},
			careJSON("replaces"),
			careJSON("block"),
			careText("pair"),
			careText("state"),
			careText("ask"),
			careText("createdBy"),
		)
		c.AddIndex("idx_care_overrides_date", false, "`date`", "")
		c.AddIndex("idx_care_overrides_child", false, "`child`, `date`", "")
		return nil
	}); err != nil {
		return err
	}
	_, _, err = careCollection(app, "care_closures", func(c *core.Collection) error {
		c.Fields.Add(
			&core.RelationField{Name: "place", CollectionId: places.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			careText("from"),
			careText("to"),
			careJSON("times"),
			&core.BoolField{Name: "allGroups"},
			careText("label"),
			careJSON("source"),
		)
		c.AddIndex("idx_care_closures_place", false, "`place`, `from`", "")
		return nil
	})
	return err
}

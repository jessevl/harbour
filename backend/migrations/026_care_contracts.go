// @file 026_care_contracts.go
// @description Migration 026: the `contracts` collection, a place's contract for a child (hours a month, swap days a year).
// Used by: the migration runner, internal/care. Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunCareContracts, nil)
}

// RunCareContracts applies migration 026; it is idempotent.
func RunCareContracts(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	places, err := app.FindCollectionByNameOrId("places")
	if err != nil {
		return fmt.Errorf("026 needs places (021): %w", err)
	}
	_, _, err = careCollection(app, "contracts", func(c *core.Collection) error {
		c.Fields.Add(
			&core.RelationField{Name: "place", CollectionId: places.Id, MaxSelect: 1, Required: true},
			&core.RelationField{Name: "child", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.NumberField{Name: "hoursPerMonth", OnlyInt: true},
			&core.NumberField{Name: "swapDaysPerYear", OnlyInt: true},
			&core.NumberField{Name: "swapDaysBefore", OnlyInt: true},
			careText("from"),
			careText("to"),
		)
		c.AddIndex("idx_contracts_child", false, "`child`, `place`", "")
		return nil
	})
	return err
}

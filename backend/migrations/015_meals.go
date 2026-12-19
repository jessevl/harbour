// @file 015_meals.go
// @description Migration 015: the `meals` collection (one dinner a day) that the app reads and writes through PocketBase's record API.
// Used by: the migration runner, internal/calendar (validation hooks, the computed Dinners calendar). Idempotent; there is no down migration.
//
// Meals are native rows, not stored objects: the week view reads them through the record API and phones see
// them as the computed `meals` calendar. List and view are for adults and kids; only adults write.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMeals, nil)
}

// MealsReadRule and MealsWriteRule are the record rules of `meals`.
const (
	MealsReadRule  = "@request.auth.collectionName = 'users' && (@request.auth.role = 'adult' || @request.auth.role = 'kid')"
	MealsWriteRule = "@request.auth.collectionName = 'users' && @request.auth.role = 'adult'"
)

// RunMeals applies migration 015; it is idempotent (the test runs it twice).
func RunMeals(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("meals"); err == nil {
		return nil
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	c := core.NewBaseCollection("meals")
	c.Fields.Add(
		&core.TextField{Name: "date", Required: true, Pattern: `^\d{4}-\d{2}-\d{2}$`},
		&core.TextField{Name: "dish", Max: 200},
		&core.RelationField{Name: "cook", CollectionId: users.Id, MaxSelect: 1},
		&core.SelectField{Name: "verb", MaxSelect: 1, Values: []string{"cooks", "picks"}},
		&core.BoolField{Name: "anyone"},
		&core.BoolField{Name: "noCooking"},
		&core.TextField{Name: "reason", Max: 100},
		&core.JSONField{Name: "ingredients", MaxSize: 100_000},
		&core.RelationField{Name: "createdBy", CollectionId: users.Id, MaxSelect: 1},
		&core.RelationField{Name: "updatedBy", CollectionId: users.Id, MaxSelect: 1},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	c.AddIndex("idx_meals_date", true, "`date`", "")
	c.ListRule = types.Pointer(MealsReadRule)
	c.ViewRule = types.Pointer(MealsReadRule)
	c.CreateRule = types.Pointer(MealsWriteRule)
	c.UpdateRule = types.Pointer(MealsWriteRule)
	c.DeleteRule = types.Pointer(MealsWriteRule)
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create meals: %w", err)
	}
	return nil
}

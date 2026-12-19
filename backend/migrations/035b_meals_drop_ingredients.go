// @file 035b_meals_drop_ingredients.go
// @description Migration 035b: drops the unused `ingredients` field from `meals` (a dinner is a dish, a cook and a reason; Harbour keeps no lists), together with whatever it held.
// Used by: the migration runner. Idempotent: a database without the field is left as it is; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunMealsDropIngredients, nil)
}

// RunMealsDropIngredients applies migration 035b; it is idempotent (the test runs it twice).
func RunMealsDropIngredients(app core.App) error {
	col, err := app.FindCollectionByNameOrId("meals")
	if err != nil {
		return nil // no meals collection (015 has not run): nothing to drop
	}
	if col.Fields.GetByName("ingredients") == nil {
		return nil
	}
	col.Fields.RemoveByName("ingredients")
	if err := app.Save(col); err != nil {
		return fmt.Errorf("drop meals.ingredients: %w", err)
	}
	return nil
}

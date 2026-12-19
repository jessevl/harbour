// @file meals_test.go
// @description Schema test of migration 015: the fields, the unique date index and the record rules of `meals`; it runs twice without a change.
package migrations_test

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestMealsCollection(t *testing.T) {
	app := testutil.NewApp(t)
	col, err := app.FindCollectionByNameOrId("meals")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"date", "dish", "cook", "verb", "anyone", "noCooking", "reason", "createdBy", "updatedBy"} {
		if col.Fields.GetByName(f) == nil {
			t.Errorf("meals.%s missing", f)
		}
	}
	if col.ListRule == nil || *col.ListRule != migrations.MealsReadRule || col.CreateRule == nil || *col.CreateRule != migrations.MealsWriteRule || *col.DeleteRule != migrations.MealsWriteRule {
		t.Errorf("rules = %v %v %v", col.ListRule, col.CreateRule, col.DeleteRule)
	}
	if !sqliteNames(t, app, "index", "meals")["idx_meals_date"] {
		t.Errorf("idx_meals_date missing")
	}
	if err := migrations.RunMeals(app); err != nil {
		t.Errorf("second run: %v", err)
	}
}

func TestMealsDropIngredients(t *testing.T) {
	app := testutil.NewApp(t)
	col, err := app.FindCollectionByNameOrId("meals")
	if err != nil {
		t.Fatal(err)
	}
	if col.Fields.GetByName("ingredients") != nil {
		t.Fatal("meals.ingredients still exists after the migrations")
	}
	// A database from before 035b: the field is back, with data in a row.
	col.Fields.Add(&core.JSONField{Name: "ingredients", MaxSize: 100_000})
	if err := app.Save(col); err != nil {
		t.Fatal(err)
	}
	rec := core.NewRecord(col)
	rec.Set("date", "2026-11-10")
	rec.Set("dish", "Pasta pesto")
	rec.Set("ingredients", []string{"pasta", "pesto"})
	if err := app.Save(rec); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // the second run changes nothing
		if err := migrations.RunMealsDropIngredients(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	col, _ = app.FindCollectionByNameOrId("meals")
	if col.Fields.GetByName("ingredients") != nil || col.Fields.GetByName("dish") == nil {
		t.Errorf("fields after the migration: ingredients=%v dish=%v", col.Fields.GetByName("ingredients"), col.Fields.GetByName("dish"))
	}
	got, err := app.FindFirstRecordByData("meals", "date", "2026-11-10")
	if err != nil || got.GetString("dish") != "Pasta pesto" {
		t.Errorf("the dinner did not survive: %v %v", got, err)
	}
}

// @file evening.go
// @description Seeds Saturday 21 November 2026 on the Family calendar: the children's bedtimes and a pizza dinner, an evening the household is out.
// Used by: seed.go (Ensure).
package seed

import (
	"context"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
)

func seedEvening(app core.App) error {
	ctx := context.Background()
	store := calstore.New(app)
	ids, err := people(app)
	if err != nil {
		return err
	}
	family, err := store.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		return err
	}
	if err := putICS(ctx, store, family.ID, "sitter.ics", ids); err != nil {
		return err
	}
	meals, err := app.FindCollectionByNameOrId("meals")
	if err != nil {
		return err
	}
	dinner := core.NewRecord(meals)
	dinner.Set("date", "2026-11-21")
	dinner.Set("dish", "Pizza")
	dinner.Set("cook", ids["{{jelle}}"])
	dinner.Set("verb", "cooks")
	if err := app.Save(dinner); err != nil {
		return fmt.Errorf("seed the evening's dinner: %w", err)
	}

	return nil
}

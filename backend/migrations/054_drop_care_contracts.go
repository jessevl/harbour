// @file 054_drop_care_contracts.go
// @description Migration 054: the household keeps no care contracts. It
// drops the `contracts` collection of migration 026 (a place's contract for a child: hours a month, swap days a
// year) with its rows. Swaps no longer count swap days, so nothing else changes shape.
// Used by: the migration runner. Idempotent; there is no down migration and no data is kept.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunDropCareContracts, nil)
}

// RunDropCareContracts applies migration 054; it is idempotent (the test runs it twice).
func RunDropCareContracts(app core.App) error {
	if contracts, err := app.FindCollectionByNameOrId("contracts"); err == nil {
		if err := app.Delete(contracts); err != nil {
			return fmt.Errorf("054: drop contracts: %w", err)
		}
	}
	return nil
}

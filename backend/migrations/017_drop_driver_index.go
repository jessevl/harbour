// @file 017_drop_driver_index.go
// @description Migration 017: drops the `needsDriver` index column of `dav_objects` and its partial index; Who drives? is removed.
// Used by: the migration runner. Idempotent (a column or index that is already gone is skipped); there is no down migration.
//
// Only the index column goes. The iCalendar text in `data` is the truth and is not touched: an event that still carries
// X-HARBOUR-NEEDS-DRIVER, X-HARBOUR-DRIVER, X-HARBOUR-DRIVER-BACK or X-HARBOUR-TURNS-WITH keeps those lines as unknown
// properties on every write.
package migrations

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunDropDriverIndex, nil)
}

// RunDropDriverIndex applies migration 017; it is idempotent (the test runs it twice).
func RunDropDriverIndex(app core.App) error {
	c, err := app.FindCollectionByNameOrId("dav_objects")
	if err != nil {
		return fmt.Errorf("find dav_objects: %w", err)
	}
	changed := false
	// The index goes first: a column used by an index cannot be dropped.
	if _, err := app.DB().NewQuery("DROP INDEX IF EXISTS `idx_dav_objects_needs_driver`").Execute(); err != nil {
		return fmt.Errorf("017: drop index: %w", err)
	}
	for _, idx := range c.Indexes {
		if strings.Contains(idx, "idx_dav_objects_needs_driver") {
			c.RemoveIndex("idx_dav_objects_needs_driver")
			changed = true
			break
		}
	}
	if c.Fields.GetByName("needsDriver") != nil {
		c.Fields.RemoveByName("needsDriver")
		changed = true
	}
	if !changed {
		return nil
	}
	if err := app.Save(c); err != nil {
		return fmt.Errorf("017: save dav_objects: %w", err)
	}
	return nil
}

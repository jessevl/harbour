// @file 028_connector_collections.go
// @description Migration 028: `dav_collections` gains `connector` (the connector a collection belongs to) and `remote` (the provider's id of it), and `caldav` as a source.
// Used by: the migration runner, internal/calstore, internal/connectors. Idempotent: each field is added only when missing; there is no down migration.
//
// `connector` is a plain id, not a relation: removing a connector must never cascade into the collections, because
// Disconnect with "keep" leaves them as local ones. internal/connectors clears or deletes them itself.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunConnectorCollections, nil)
}

// RunConnectorCollections applies migration 028; it is idempotent (the test runs it twice).
func RunConnectorCollections(app core.App) error {
	c, err := app.FindCollectionByNameOrId("dav_collections")
	if err != nil {
		return fmt.Errorf("find dav_collections: %w", err)
	}
	changed := false
	if c.Fields.GetByName("connector") == nil {
		c.Fields.Add(&core.TextField{Name: "connector", Max: 100}, &core.TextField{Name: "remote", Max: 500})
		changed = true
	}
	if sel, ok := c.Fields.GetByName("source").(*core.SelectField); ok {
		has := false
		for _, v := range sel.Values {
			if v == "caldav" {
				has = true
			}
		}
		if !has {
			sel.Values = append(sel.Values, "caldav")
			changed = true
		}
	}
	if c.GetIndex("idx_dav_collections_connector") == "" {
		c.AddIndex("idx_dav_collections_connector", false, "`connector`", "")
		changed = true
	}
	if !changed {
		return nil
	}
	if err := app.Save(c); err != nil {
		return fmt.Errorf("extend dav_collections: %w", err)
	}
	return nil
}

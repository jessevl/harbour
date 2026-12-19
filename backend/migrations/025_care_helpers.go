// @file 025_care_helpers.go
// @description Migration 025: `helper_away` (days helpers are away), `care_asks` (questions to helpers, answered by the first) and `care_ask_links` (one-time answer tokens for helpers without the app, stored as SHA-256 only).
// Used by: the migration runner, internal/care. Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunCareHelpers, nil)
}

// RunCareHelpers applies migration 025; it is idempotent.
func RunCareHelpers(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	if _, _, err := careCollection(app, "helper_away", func(c *core.Collection) error {
		c.Fields.Add(careJSON("helpers"), careText("from"), careText("to"), careText("createdBy"))
		c.AddIndex("idx_helper_away_to", false, "`to`", "")
		return nil
	}); err != nil {
		return err
	}
	asks, _, err := careCollection(app, "care_asks", func(c *core.Collection) error {
		c.Fields.Add(
			&core.RelationField{Name: "from", CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true},
			careJSON("to"),
			&core.SelectField{Name: "kind", MaxSelect: 1, Required: true, Values: []string{"gap", "sick", "rule", "handoff"}},
			careText("date"),
			careJSON("children"),
			careText("text"),
			careJSON("proposal"),
			careJSON("target"),
			&core.SelectField{Name: "state", MaxSelect: 1, Required: true, Values: []string{"asked", "yes", "no", "withdrawn"}},
			careText("answeredBy"),
			careText("answeredAt"),
			careJSON("sent"),
		)
		c.AddIndex("idx_care_asks_state", false, "`state`, `date`", "")
		return nil
	})
	if err != nil {
		return err
	}
	_, _, err = careCollection(app, "care_ask_links", func(c *core.Collection) error {
		c.Fields.Add(
			&core.RelationField{Name: "ask", CollectionId: asks.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			careText("helper"),
			&core.TextField{Name: "tokenHash", Required: true, Max: 100},
			careText("expiresAt"),
			careText("usedAt"),
		)
		c.AddIndex("idx_care_ask_links_token", true, "`tokenHash`", "")
		return nil
	})
	return err
}

// @file 032_push.go
// @description Migration 032: `push_subscriptions` (one row per browser endpoint of a person) and `push_keys` (the one row holding the VAPID key pair, the private half sealed).
// Used by: the migration runner, internal/push. Idempotent; there is no down migration.
//
// Neither collection has API rules: push writes them with its own handlers. The endpoint is unique, so subscribing
// again replaces the row. The private key is sealed with `secrets` by push, never stored in the clear.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunPush, nil)
}

// RunPush applies migration 032; it is idempotent (the test runs it twice).
func RunPush(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	if _, _, err := careCollection(app, "push_subscriptions", func(c *core.Collection) error {
		c.Fields.Add(
			&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "endpoint", Required: true, Max: 2000},
			&core.TextField{Name: "p256dh", Required: true, Max: 200},
			&core.TextField{Name: "auth", Required: true, Max: 100},
			&core.TextField{Name: "label", Max: 200},
			&core.DateField{Name: "lastUsedAt"},
			&core.NumberField{Name: "failures", OnlyInt: true},
		)
		c.AddIndex("idx_push_subscriptions_endpoint", true, "`endpoint`", "")
		c.AddIndex("idx_push_subscriptions_user", false, "`user`", "")
		return nil
	}); err != nil {
		return err
	}
	_, _, err = careCollection(app, "push_keys", func(c *core.Collection) error {
		c.Fields.Add(
			&core.TextField{Name: "public", Required: true, Max: 200},
			&core.TextField{Name: "private", Required: true, Max: 4000},
		)
		return nil
	})
	return err
}

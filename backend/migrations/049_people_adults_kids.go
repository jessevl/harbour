// @file 049_people_adults_kids.go
// @description Migration 049: a household is adults who sign in and kids who never do. `users.role` loses `guest` and `helper`, the helper's contact link (`contactCard`, `contactAddress`) goes, and the `shares` collection of sitter links is dropped. A care handoff names a Family-book contact by its card UID instead of a helper account, so nothing else changes shape.
// Used by: the migration runner, internal/household (PersonRoles). Idempotent; there is no down migration and no data is converted.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// PersonRoles are what a person is in the household: an adult signs in, a kid never does. Migration 001
// keeps its own list (Roles) as it was when it ran.
var PersonRoles = []string{"adult", "kid"}

func init() {
	m.Register(RunPeopleAdultsKids, nil)
}

// RunPeopleAdultsKids applies migration 049; it is idempotent (the test runs it twice).
func RunPeopleAdultsKids(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("049: find users: %w", err)
	}
	changed := false
	if role, ok := users.Fields.GetByName("role").(*core.SelectField); ok && len(role.Values) != len(PersonRoles) {
		role.Values = append([]string{}, PersonRoles...)
		changed = true
	}
	for _, name := range []string{"contactCard", "contactAddress"} {
		if users.Fields.GetByName(name) != nil {
			users.Fields.RemoveByName(name)
			changed = true
		}
	}
	if changed {
		if err := app.Save(users); err != nil {
			return fmt.Errorf("049: save users: %w", err)
		}
	}
	if shares, err := app.FindCollectionByNameOrId("shares"); err == nil {
		if err := app.Delete(shares); err != nil {
			return fmt.Errorf("049: drop shares: %w", err)
		}
	}
	return nil
}

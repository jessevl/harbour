// @file people_adults_kids_test.go
// @description Test of migration 049: after the migrations a person's role is adult or kid, the helper contact link and the sitter-link collection are gone, a database in 048's shape is brought there, and a second run changes nothing.
package migrations_test

import (
	"slices"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestPeopleAdultsKids(t *testing.T) {
	app := testutil.NewApp(t)
	check := func(label string) {
		t.Helper()
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			t.Fatal(err)
		}
		role, ok := users.Fields.GetByName("role").(*core.SelectField)
		if !ok || !slices.Equal(role.Values, migrations.PersonRoles) {
			t.Errorf("%s: role values = %v, want adult and kid", label, role)
		}
		for _, f := range []string{"contactCard", "contactAddress"} {
			if users.Fields.GetByName(f) != nil {
				t.Errorf("%s: users.%s is still a field", label, f)
			}
		}
		if _, err := app.FindCollectionByNameOrId("shares"); err == nil {
			t.Errorf("%s: the shares collection is still there", label)
		}
	}
	check("fresh")

	// Put 048's shape back (the old role list and the helper link), then run again, twice.
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	users.Fields.GetByName("role").(*core.SelectField).Values = []string{"adult", "kid", "guest", "helper"}
	users.Fields.Add(&core.TextField{Name: "contactCard", Max: 255})
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 2; run++ {
		if err := migrations.RunPeopleAdultsKids(app); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
		check("run")
	}
}

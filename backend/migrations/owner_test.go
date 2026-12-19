// @file owner_test.go
// @description Test of migration 040: users has the hidden owner field and its unique index, a second run changes nothing, and the backfill marks the first admin by rowid, once.
package migrations_test

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func ownerIDs(t *testing.T, app core.App) []string {
	t.Helper()
	var ids []string
	if err := app.DB().NewQuery("SELECT id FROM users WHERE owner = 1 ORDER BY rowid").Column(&ids); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestOwnerMigrationFreshAndRerun(t *testing.T) {
	app := testutil.NewApp(t)
	for i := 0; i < 2; i++ {
		if err := migrations.RunOwner(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	f, ok := users.Fields.GetByName("owner").(*core.BoolField)
	if !ok || !f.Hidden {
		t.Fatalf("users.owner must be a hidden bool: %v", users.Fields.GetByName("owner"))
	}
	if !strings.Contains(strings.Join(users.Indexes, " "), "idx_users_owner") {
		t.Error("idx_users_owner missing")
	}
	if users.UpdateRule != nil || users.CreateRule != nil {
		t.Error("clients must not write users")
	}
	if n := len(ownerIDs(t, app)); n != 0 {
		t.Errorf("an empty database has %d owners", n)
	}
}

// A database made before 040 has admins and no owner flag on any of them.
func TestOwnerMigrationBackfillsTheFirstAdmin(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	testutil.CreatePerson(t, app, testutil.Person{Name: "Kid", Role: "kid"})
	first := testutil.CreatePerson(t, app, testutil.Person{Email: "first@example.com", Admin: true})
	testutil.CreatePerson(t, app, testutil.Person{Email: "second@example.com", Admin: true})
	if _, err := app.DB().NewQuery("UPDATE users SET owner = 0").Execute(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := migrations.RunOwner(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	if ids := ownerIDs(t, app); len(ids) != 1 || ids[0] != first.Id {
		t.Errorf("owners = %v, want only %s", ids, first.Id)
	}
}

func TestOwnerIsUnique(t *testing.T) {
	app := testutil.NewApp(t)
	a := testutil.CreatePerson(t, app, testutil.Person{Email: "a@example.com", Admin: true})
	b := testutil.CreatePerson(t, app, testutil.Person{Email: "b@example.com", Admin: true})
	for i, r := range []*core.Record{a, b} {
		r.Set("owner", true)
		err := app.Save(r)
		if (i == 0) != (err == nil) {
			t.Errorf("save %d as owner: %v", i, err)
		}
	}
}

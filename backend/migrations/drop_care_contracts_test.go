// @file drop_care_contracts_test.go
// @description Test of migration 054: a fresh database has no `contracts` collection, and on a database that still has
// one with a row, the collection and its table go; a second run changes nothing.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestDropCareContracts(t *testing.T) {
	app := testutil.NewApp(t)
	if _, err := app.FindCollectionByNameOrId("contracts"); err == nil {
		t.Fatal("a fresh database still has the contracts collection")
	}
	// A database from before 054: migration 026's collection with a contract in it.
	if err := migrations.RunCareContracts(app); err != nil {
		t.Fatal(err)
	}
	pip := testutil.CreatePerson(t, app, testutil.Person{Name: "Pip", Role: "kid"})
	places, _ := app.FindCollectionByNameOrId("places")
	place := core.NewRecord(places)
	place.Set("name", "De Berkhof")
	place.Set("kind", "day")
	if err := app.Save(place); err != nil {
		t.Fatal(err)
	}
	col, _ := app.FindCollectionByNameOrId("contracts")
	c := core.NewRecord(col)
	c.Set("place", place.Id)
	c.Set("child", pip.Id)
	c.Set("hoursPerMonth", 92)
	if err := app.Save(c); err != nil {
		t.Fatal(err)
	}
	for run := 1; run <= 2; run++ {
		if err := migrations.RunDropCareContracts(app); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if _, err := app.FindCollectionByNameOrId("contracts"); err == nil {
			t.Errorf("run %d: the contracts collection is still there", run)
		}
		if have := sqliteNames(t, app, "table", "contracts"); have["contracts"] {
			t.Errorf("run %d: the contracts table is still there", run)
		}
	}
	if _, err := app.FindRecordById("places", place.Id); err != nil {
		t.Errorf("the place went with the contracts: %v", err)
	}
}

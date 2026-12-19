// @file suite_accounts_test.go
// @description Test of migration 050: users carry the hidden yardSub and disabled fields and the partial unique index on yardSub, two people may both have no sub, two may not share one, and a second run changes nothing.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestSuiteAccountFields(t *testing.T) {
	app := testutil.NewApp(t)
	for run := 0; run < 2; run++ {
		if err := migrations.RunSuiteAccounts(app); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{"yardSub", "disabled"} {
			fld := users.Fields.GetByName(f)
			if fld == nil || !fld.GetHidden() {
				t.Errorf("run %d: users.%s must exist and be hidden", run+1, f)
			}
		}
		if _, ok := users.Fields.GetByName("yardSub").(*core.TextField); !ok {
			t.Errorf("yardSub is not a text field")
		}
	}
	testutil.CreateHousehold(t, app)
	a := testutil.CreateAdult(t, app, "a@example.com")
	b := testutil.CreateAdult(t, app, "b@example.com")
	c := testutil.CreateAdult(t, app, "c@example.com")
	a.Set("yardSub", "same")
	b.Set("yardSub", "same")
	if err := app.Save(a); err != nil {
		t.Fatal(err)
	}
	if err := app.Save(b); err == nil {
		t.Error("two people with the same yardSub were saved")
	}
	if err := app.Save(c); err != nil {
		t.Errorf("a second person without a sub must be fine: %v", err)
	}
}

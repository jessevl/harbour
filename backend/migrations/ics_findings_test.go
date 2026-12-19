// @file ics_findings_test.go
// @description Test of migration 039c: `mail_findings.kind` accepts `ics` after the migrations, a database whose kind lacks it (as 020 made it) gains it, and a second run changes nothing.
package migrations_test

import (
	"slices"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func kindValues(t *testing.T, app core.App) []string {
	t.Helper()
	c, err := app.FindCollectionByNameOrId("mail_findings")
	if err != nil {
		t.Fatal(err)
	}
	return c.Fields.GetByName("kind").(*core.SelectField).Values
}

func TestIcsFindingsMigration(t *testing.T) {
	app := testutil.NewApp(t)
	if !slices.Contains(kindValues(t, app), "ics") {
		t.Fatalf("kind values %v lack ics", kindValues(t, app))
	}
	// A database from before 039c.
	c, _ := app.FindCollectionByNameOrId("mail_findings")
	kind := c.Fields.GetByName("kind").(*core.SelectField)
	kind.Values = slices.DeleteFunc(kind.Values, func(v string) bool { return v == "ics" })
	if err := app.Save(c); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(kindValues(t, app), "ics") {
		t.Fatal("setup: ics still allowed")
	}
	for i := 0; i < 2; i++ {
		if err := migrations.RunIcsFindings(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	got := kindValues(t, app)
	if n := len(slices.DeleteFunc(slices.Clone(got), func(v string) bool { return v != "ics" })); n != 1 {
		t.Errorf("ics appears %d times in %v", n, got)
	}
	for _, k := range []string{"event", "invite"} {
		if !slices.Contains(got, k) {
			t.Errorf("kind %s lost: %v", k, got)
		}
	}
}

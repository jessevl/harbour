// @file default_reminder_test.go
// @description Test of migration 039b: dav_collections has the two default-reminder fields, a second run changes nothing, and existing calendars read them as empty.
package migrations_test

import (
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestDefaultReminderMigration(t *testing.T) {
	app := testutil.NewApp(t)
	for i := 0; i < 2; i++ {
		if err := migrations.RunDefaultReminder(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	c, err := app.FindCollectionByNameOrId("dav_collections")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"alarmTimed", "alarmDay"} {
		if c.Fields.GetByName(f) == nil {
			t.Errorf("dav_collections.%s missing", f)
		}
	}
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM dav_collections WHERE alarmTimed != '' OR alarmDay != ''").Row(&n); err != nil || n != 0 {
		t.Errorf("existing calendars have a default reminder: %d, %v", n, err)
	}
}

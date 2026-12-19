// @file push_reminders_test.go
// @description Test of migration 038b: push_reminders exists with its two indexes, and a second run changes nothing.
package migrations_test

import (
	"testing"

	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestPushRemindersMigration(t *testing.T) {
	app := testutil.NewApp(t)
	for i := 0; i < 2; i++ {
		if err := migrations.RunPushReminders(app); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	c, err := app.FindCollectionByNameOrId("push_reminders")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"user", "object", "instance", "at", "sentAt"} {
		if c.Fields.GetByName(f) == nil {
			t.Errorf("push_reminders.%s missing", f)
		}
	}
	if len(c.Indexes) != 2 {
		t.Errorf("indexes = %v", c.Indexes)
	}
}

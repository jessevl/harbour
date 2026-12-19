// @file 039b_default_reminder.go
// @description Migration 039b: `dav_collections` gains `alarmTimed` and `alarmDay`, the default reminder of a calendar for events with a time and for all-day events, each an iCalendar duration trigger ("-PT15M", "-PT15H" for 09:00 the day before an all-day event) or empty for none.
// Used by: the migration runner, internal/calstore (read and written with the collection), internal/calendar (applied to new web events), internal/dav (offered as CALDAV:default-alarm-vevent-datetime and -date). Idempotent: each field is added only when missing; there is no down migration.
//
// The two columns hold a trigger, not a VALARM: the VALARM text is built when it is written into an event or served over DAV, so the choice stays one short, validated string. Nothing is read by range or listing queries, so there is no index.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunDefaultReminder, nil)
}

// RunDefaultReminder applies migration 039b; it is idempotent (the test runs it twice).
func RunDefaultReminder(app core.App) error {
	c, err := app.FindCollectionByNameOrId("dav_collections")
	if err != nil {
		return fmt.Errorf("find dav_collections: %w", err)
	}
	changed := false
	for _, name := range []string{"alarmTimed", "alarmDay"} {
		if c.Fields.GetByName(name) == nil {
			c.Fields.Add(&core.TextField{Name: name, Max: 20})
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if err := app.Save(c); err != nil {
		return fmt.Errorf("extend dav_collections: %w", err)
	}
	return nil
}

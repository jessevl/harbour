// @file 024_care_handoffs.go
// @description Migration 024: `handoffs` (stored drop-offs and pick-ups, usually for an event) and `handoff_marks` (who does a leg, when, and whether it is done).
// Used by: the migration runner, internal/care. Idempotent; there is no down migration.
//
// A mark's `by` is text: empty for "no change", "~" for "Who?", or a person's id.
package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunCareHandoffs, nil)
}

// RunCareHandoffs applies migration 024; it is idempotent.
func RunCareHandoffs(app core.App) error {
	if _, _, err := careCollection(app, "handoffs", func(c *core.Collection) error {
		c.Fields.Add(
			careText("date"),
			&core.NumberField{Name: "weekday", OnlyInt: true},
			careText("start"),
			careText("end"),
			careText("time"),
			&core.SelectField{Name: "kind", MaxSelect: 1, Required: true, Values: []string{"drop", "pick"}},
			careJSON("children"),
			careText("by"),
			careText("event"),
			careText("createdBy"),
		)
		c.AddIndex("idx_handoffs_date", false, "`date`", "")
		c.AddIndex("idx_handoffs_weekday", false, "`weekday`, `start`", "")
		return nil
	}); err != nil {
		return err
	}
	_, _, err := careCollection(app, "handoff_marks", func(c *core.Collection) error {
		c.Fields.Add(
			&core.TextField{Name: "leg", Required: true, Max: 300},
			careText("date"),
			careText("by"),
			careText("time"),
			careText("state"),
			careText("at"),
			careText("doneBy"),
			careText("ask"),
		)
		c.AddIndex("idx_handoff_marks_leg", true, "`leg`", "")
		c.AddIndex("idx_handoff_marks_date", false, "`date`", "")
		return nil
	})
	return err
}

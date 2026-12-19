// @file 039c_ics_findings.go
// @description Migration 039c: `mail_findings.kind` accepts `ics`, the finding of a plain calendar file that came with a message (a school year, a club season), which carries its events and lets the person pick which to add.
// Used by: the migration runner; mail/findings.go stores the finding. Idempotent: a kind already allowed is left as it is; there is no down migration.
package migrations

import (
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunIcsFindings, nil)
}

// RunIcsFindings applies migration 039c; it is idempotent (the test runs it twice).
func RunIcsFindings(app core.App) error {
	findings, err := app.FindCollectionByNameOrId("mail_findings")
	if err != nil {
		return fmt.Errorf("039c needs mail_findings (020): %w", err)
	}
	kind, ok := findings.Fields.GetByName("kind").(*core.SelectField)
	if !ok || slices.Contains(kind.Values, "ics") {
		return nil
	}
	kind.Values = append(kind.Values, "ics")
	if err := app.Save(findings); err != nil {
		return fmt.Errorf("039c: save mail_findings: %w", err)
	}
	return nil
}

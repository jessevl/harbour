// @file care.go
// @description Seeds the demo care: the places, the usual week, the sports day, the stored handoffs and the helpers' away days, exactly the base of shared/care-vectors.json (care.WriteBase).
// Used by: seed.go (Ensure).
//
// Oma Rie's sign-in is part of the people (seed.go). The study-day letter and the pre-school sign-up letter in Jelle's
// fake mailbox, and the fake push service, arrive with their own packages.
package seed

import (
	"context"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/care"
	"harbour/internal/household"
)

func seedCare(app core.App) error {
	recs, err := household.People(app)
	if err != nil {
		return err
	}
	byName := map[string]string{}
	for _, r := range recs {
		byName[r.GetString("name")] = r.Id
	}
	// Oma Rie and Opa Hans are cards of the Family book (contacts.go), named by their card UIDs.
	ids := care.BaseIDs{Jelle: byName["Jelle"], Mila: byName["Mila"], Nina: byName["Nina"], Tim: byName["Tim"], Pip: byName["Pip"], Rie: CardRie, Hans: CardHans}
	if ids.Jelle == "" || ids.Pip == "" {
		return fmt.Errorf("the demo people are missing")
	}
	if err := care.WriteBase(app, ids); err != nil {
		return err
	}
	// The plan writes its drop-offs and pick-ups on the Family calendar.
	return care.New(app, calstore.New(app), nil, care.Deps{Now: func() time.Time { return calendar.Now() }}).SyncPlanEvents(context.Background())
}

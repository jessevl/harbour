// @file connectors.go
// @description Seeds the fake household's connectors (HARBOUR_FAKE=1): the admin's client IDs for Microsoft and Google, so Settings > Connectors is filled, and Jelle's Work calendar as an ICS feed on the in-process fake, checked every 30 minutes on work days, with Mila seeing it as busy with the place.
// Used by: seed.go (Ensure), the e2e suite.
//
// The feed is served by internal/connectors/fakes under its real host name (outlook.office365.com), so the first download
// is made here, through the same code a real feed uses, and the e2e is deterministic. Its events (Tuesday 17, Wednesday
// 18 and Friday 20 November, and a weekly stand-up from 16 November) are outside the seed week, so its count of 23 events
// holds. Mila has no connector, so onboarding can be walked from her invitation.
package seed

import (
	"context"
	"fmt"

	"harbour/internal/calstore"
	"harbour/internal/connectors"
	"harbour/internal/connectors/fakes"
	"harbour/internal/connectors/icsfeed"
	"harbour/internal/household"
	"harbour/internal/visibility"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Fake client IDs of the admin's Microsoft and Google apps. They match the shapes the settings page checks.
const (
	fakeMicrosoftClient = "00000000-0000-4000-8000-0000000fa4e1"
	fakeGoogleClient    = "harbour-fake-0000.apps.googleusercontent.com"
)

func seedConnectors(app core.App) error {
	ctx := context.Background()
	store := calstore.New(app)
	vis := visibility.New(app, store)
	reg := connectors.New(app, store, vis, connectors.Options{Transport: fakes.Default().Transport()})
	reg.Register(icsfeed.New())

	recs, err := household.People(app)
	if err != nil {
		return err
	}
	ids := map[string]*core.Record{}
	for _, r := range recs {
		ids[r.GetString("name")] = r
	}
	jelle, mila := ids["Jelle"], ids["Mila"]
	if jelle == nil || mila == nil {
		return fmt.Errorf("the fake household has no Jelle and Mila")
	}
	if err := reg.SetApp("microsoft", fakeMicrosoftClient, nil, jelle.Id); err != nil {
		return fmt.Errorf("seed the Microsoft app: %w", err)
	}
	secret := "fake-google-secret"
	if err := reg.SetApp("google", fakeGoogleClient, &secret, jelle.Id); err != nil {
		return fmt.Errorf("seed the Google app: %w", err)
	}

	rec, err := reg.CreateICS(ctx, jelle, connectors.ICSSpec{URL: fakes.WorkFeedURL, Name: "Work", Hue: "blue",
		Schedule: &connectors.Schedule{Every: "30m", During: "workdays"}})
	if err != nil {
		return fmt.Errorf("seed the work feed: %w", err)
	}
	work, err := store.CollectionBySlug(ctx, jelle.Id, "calendar", "work")
	if err != nil {
		return fmt.Errorf("find the work calendar (connector %s): %w", rec.Id, err)
	}
	busyPlace := visibility.BusyPlace
	return vis.SetRules(ctx, work.ID, []visibility.RuleChange{{Viewer: "user:" + mila.Id, Level: &busyPlace}}, nil)
}

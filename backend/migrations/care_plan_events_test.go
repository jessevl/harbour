// @file care_plan_events_test.go
// @description Tests of migration 036a: a database without care queues nothing; a household whose care plan was
// written before handoffs were events gets exactly one `care-plan-events` job however often the migration runs, and the
// job's work (care.SyncPlanEvents) then puts Nina's pick-ups on the Family calendar.
package migrations_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/care"
	"harbour/internal/testutil"
	"harbour/migrations"
)

func countPlanJobs(t *testing.T, app core.App) int {
	t.Helper()
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM jobs WHERE type = {:t}").Bind(dbx.Params{"t": "care-plan-events"}).Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCarePlanEventsBackfill(t *testing.T) {
	app := testutil.NewApp(t)
	if err := migrations.RunCarePlanEvents(app); err != nil {
		t.Fatal(err)
	}
	if n := countPlanJobs(t, app); n != 0 {
		t.Fatalf("%d jobs without any care", n)
	}

	// A household with the demo plan, written before the handoff events existed: rows only, no events.
	testutil.CreateHousehold(t, app)
	person := func(name, role string) string {
		return testutil.CreatePerson(t, app, testutil.Person{Name: name, Role: role}).Id
	}
	ids := care.BaseIDs{Jelle: person("Jelle", "adult"), Mila: person("Mila", "adult"), Nina: person("Nina", "kid"), Tim: person("Tim", "kid"), Pip: person("Pip", "kid"), Rie: "5f0b6c1e-0000-4000-8000-00000000c007", Hans: "5f0b6c1e-0000-4000-8000-00000000c006"} // contacts of the Family book
	store := calstore.New(app)
	ctx := context.Background()
	if err := store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	if err := care.WriteBase(app, ids); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := migrations.RunCarePlanEvents(app); err != nil {
			t.Fatal(err)
		}
	}
	if n := countPlanJobs(t, app); n != 1 {
		t.Fatalf("%d jobs after two runs, want 1", n)
	}

	// The job's work.
	svc := care.New(app, store, nil, care.Deps{Now: func() time.Time { return time.Date(2026, 11, 9, 7, 0, 0, 0, time.UTC) }})
	if err := svc.SyncPlanEvents(ctx); err != nil {
		t.Fatal(err)
	}
	fam, err := store.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	objs, err := store.List(ctx, fam.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	picks := 0
	for _, o := range objs {
		if strings.Contains(string(o.Data), "SUMMARY:Pick up Nina") && strings.Contains(string(o.Data), "RRULE:FREQ=WEEKLY") {
			picks++
		}
	}
	// Monday, Tuesday, Wednesday, Thursday and Friday each have their own time or person.
	if picks != 5 {
		t.Errorf("%d weekly pick-ups of Nina, want 5", picks)
	}
	before := fam.Modseq
	if err := svc.SyncPlanEvents(ctx); err != nil {
		t.Fatal(err)
	}
	if after, _ := store.CollectionBySlug(ctx, "", "calendar", "family"); after.Modseq != before {
		t.Errorf("a second run wrote: modseq %d -> %d", before, after.Modseq)
	}
}

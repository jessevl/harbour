// @file care_plan_siblings_test.go
// @description Tests of migration 036c: a database without care queues nothing; a household with the plan's events
// written one per child (as 036a did) gets one more `care-plan-events` job however often the migration runs, and the
// job's work regroups them: Nina and Tim's Thursday pick-up becomes one series, the per-child events go, and a one-off
// change to Nina's pick-up alone (19 November, Mila at 17:45) stays as that day's split event.
package migrations_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/calstore"
	"harbour/internal/care"
	"harbour/internal/testutil"
	"harbour/migrations"
)

func TestCarePlanSiblingsBackfill(t *testing.T) {
	app := testutil.NewApp(t)
	if err := migrations.RunCarePlanSiblings(app); err != nil {
		t.Fatal(err)
	}
	if n := countPlanJobs(t, app); n != 0 {
		t.Fatalf("%d jobs without any care", n)
	}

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
	fam, err := store.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	// Thursday's after-school pick-ups as 036a wrote them: one series per child; Nina's 19 November moved and given to Mila.
	ruleOf := func(child string) string {
		var id string
		if err := app.DB().NewQuery("SELECT id FROM care_rules WHERE child = {:c} AND weekday = 4 AND kind = 'bso'").Bind(dbx.Params{"c": child}).Row(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	old := func(uid, child, extra string) string {
		return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Harbour//Care plan 1//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20260831T000000Z\r\n" +
			"DTSTART;TZID=Europe/Amsterdam:20260903T173000\r\nDTEND;TZID=Europe/Amsterdam:20260903T174500\r\nRRULE:FREQ=WEEKLY;BYDAY=TH;UNTIL=20270709T215959Z\r\n" +
			"SUMMARY:Pick up\r\nLOCATION:Het Speelhoek\r\nX-HARBOUR-FOR:" + ids.Jelle + "\r\nX-HARBOUR-HANDOFF:PICK\r\nX-HARBOUR-CHILDREN:" + child + "\r\n" +
			"X-HARBOUR-CARE-PLAN;X-WRITTEN=0000:r:" + ruleOf(child) + ":pick\r\nEND:VEVENT\r\n" + extra + "END:VCALENDAR\r\n"
	}
	moved := "BEGIN:VEVENT\r\nUID:care-plan-00000000000000a1\r\nDTSTAMP:20261101T000000Z\r\nRECURRENCE-ID;TZID=Europe/Amsterdam:20261119T173000\r\n" +
		"DTSTART;TZID=Europe/Amsterdam:20261119T174500\r\nDTEND;TZID=Europe/Amsterdam:20261119T180000\r\nSUMMARY:Pick up Nina\r\nX-HARBOUR-FOR:" + ids.Mila + "\r\n" +
		"X-HARBOUR-HANDOFF:PICK\r\nX-HARBOUR-CHILDREN:" + ids.Nina + "\r\nEND:VEVENT\r\n"
	for href, data := range map[string]string{
		"care-plan-00000000000000a1.ics": old("care-plan-00000000000000a1", ids.Nina, moved),
		"care-plan-00000000000000b2.ics": old("care-plan-00000000000000b2", ids.Tim, ""),
	} {
		if _, err := store.Put(ctx, fam.ID, href, []byte(data), calstore.PutOptions{Via: "api"}); err != nil {
			t.Fatal(err)
		}
	}

	for i := 0; i < 2; i++ {
		if err := migrations.RunCarePlanSiblings(app); err != nil {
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
	objs, err := store.List(ctx, fam.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	together, split := 0, ""
	for _, o := range objs {
		text := string(o.Data)
		if o.Deleted {
			continue
		}
		if strings.Contains(o.UID, "00000000000000") {
			t.Errorf("the per-child event %s is still there", o.UID)
		}
		if strings.Contains(text, "SUMMARY:Pick up Nina and Tim") && strings.Contains(text, "BYDAY=TH") && strings.Contains(text, "LOCATION:Het Speelhoek") {
			together++
		}
		if strings.Contains(text, "X-SPLIT=2026-11-19") {
			split = text
		}
	}
	if together != 1 {
		t.Errorf("%d Thursday series for Nina and Tim, want 1", together)
	}
	if !strings.Contains(split, "SUMMARY:Pick up Nina") || !strings.Contains(split, "X-HARBOUR-FOR:"+ids.Mila) || !strings.Contains(split, "DTSTART;TZID=Europe/Amsterdam:20261119T174500") {
		t.Errorf("Nina's 19 November is not a split event for Mila at 17:45:\n%s", split)
	}
}

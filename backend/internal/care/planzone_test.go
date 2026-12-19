// @file planzone_test.go
// @description Tests RezonePlanEvents on the seeded household: after the household moves from Amsterdam to London, the plan's events carry the new zone at the same wall-clock times (a moved day keeps its time and person, a rule's end moves with it), nothing is left in the old zone, and a second run writes nothing.
package care_test

import (
	"context"
	"strings"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
)

func TestRezonePlanEventsKeepsWallClockTimes(t *testing.T) {
	w := newWorld(t)
	o := planEvent(t, w, "SUMMARY:Pick up Nina and Tim", "BYDAY=TH")
	moveOne(t, w, o, "2026-11-19T17:30:00+01:00", map[string]ical.Change{
		"start": change(t, ical.DateTime{DateTime: "2026-11-19T17:45:00", TZID: "Europe/Amsterdam"}),
		"end":   change(t, ical.DateTime{DateTime: "2026-11-19T18:00:00", TZID: "Europe/Amsterdam"}),
		"for":   change(t, []string{w.ids["mila"]}),
	})
	if _, err := w.srv.App.DB().NewQuery("UPDATE household SET timeZone = 'Europe/London'").Execute(); err != nil {
		t.Fatal(err)
	}
	n, err := w.svc.RezonePlanEvents(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no plan event was moved")
	}
	for _, ev := range planEvents(t, w) {
		if strings.Contains(string(ev.Data), "Europe/Amsterdam") {
			t.Errorf("%s still names the old zone:\n%s", ev.Href, ev.Data)
		}
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(planEvent(t, w, "SUMMARY:Pick up Nina and Tim", "BYDAY=TH").Data), "\r\n", "\n"), "\n ", "")
	for _, want := range []string{
		"DTSTART;TZID=Europe/London:20260903T173000", "UNTIL=20270709T225959Z",
		"RECURRENCE-ID;TZID=Europe/London:20261119T173000", "DTSTART;TZID=Europe/London:20261119T174500",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if in := instanceOn(t, w, "2026-11-19", "Pick up Nina and Tim"); len(in) != 1 || !strings.HasPrefix(in[0].Start, "2026-11-19T17:45:00Z") || in[0].For[0] != w.ids["mila"] {
		t.Errorf("19 November in London = %+v", in)
	}
	if in := instanceOn(t, w, "2026-11-26", "Pick up Nina and Tim"); len(in) != 1 || !strings.HasPrefix(in[0].Start, "2026-11-26T17:30:00Z") {
		t.Errorf("26 November in London = %+v", in)
	}

	store := calstore.New(w.srv.App)
	before, _ := store.CollectionBySlug(context.Background(), "", "calendar", "family")
	if n, err := w.svc.RezonePlanEvents(context.Background()); err != nil || n != 0 {
		t.Fatalf("second run moved %d: %v", n, err)
	}
	after, _ := store.CollectionBySlug(context.Background(), "", "calendar", "family")
	if after.Modseq != before.Modseq {
		t.Errorf("modseq %d -> %d on a second run", before.Modseq, after.Modseq)
	}
}

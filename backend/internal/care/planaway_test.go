// @file planaway_test.go
// @description Away days on the plan's handoff events: Jelle away on Thursday 19 November leaves that day's pick-up of
// Nina and Tim open on the Family calendar ("Who?") as in care's day, the next Thursday keeps him, and removing the away
// days puts him back. Someone who takes the open day keeps it when the away days go.
package care_test

import (
	"testing"

	"harbour/internal/calstore/ical"
)

func TestAwayDaysOpenThePlanEvents(t *testing.T) {
	w := newWorld(t)
	var made struct{ ID string }
	w.expect(201, "mila", "POST", "/api/care/away", jsonBody(t, obj{"people": []string{w.ids["jelle"]}, "from": "2026-11-19", "to": "2026-11-19"}), &made)

	in := instanceOn(t, w, "2026-11-19", "Pick up Nina and Tim")
	if len(in) != 1 || len(in[0].For) != 0 || !in[0].Open {
		t.Fatalf("the away day's pick-up = %+v", in)
	}
	if by, ok := pickOf(t, w, "2026-11-19", "nina", "17:30"); !ok || by != "" {
		t.Errorf("care's day has %q (found %v)", by, ok)
	}
	if next := instanceOn(t, w, "2026-11-26", "Pick up Nina and Tim"); len(next) != 1 || len(next[0].For) != 1 || next[0].For[0] != w.ids["jelle"] {
		t.Errorf("the next Thursday = %+v", next)
	}

	w.expect(204, "jelle", "DELETE", "/api/care/away/"+made.ID, "", nil)
	if in := instanceOn(t, w, "2026-11-19", "Pick up Nina and Tim"); len(in) != 1 || len(in[0].For) != 1 || in[0].For[0] != w.ids["jelle"] || in[0].Open {
		t.Errorf("after the away days went = %+v", in)
	}
	if by, ok := pickOf(t, w, "2026-11-19", "nina", "17:30"); !ok || by != w.ids["jelle"] {
		t.Errorf("care's day after = %q (found %v)", by, ok)
	}
}

func TestAwayDayTakenByAnotherStays(t *testing.T) {
	w := newWorld(t)
	var made struct{ ID string }
	w.expect(201, "jelle", "POST", "/api/care/away", jsonBody(t, obj{"people": []string{w.ids["jelle"]}, "from": "2026-11-19", "to": "2026-11-19"}), &made)
	in := instanceOn(t, w, "2026-11-19", "Pick up Nina and Tim")
	if len(in) != 1 {
		t.Fatalf("pick-up = %+v", in)
	}
	// Mila takes the open day from the calendar (the event's For on that occurrence).
	o := planEvent(t, w, "SUMMARY:Pick up Nina and Tim", "BYDAY=TH")
	moveOne(t, w, o, "2026-11-19T17:30:00+01:00", map[string]ical.Change{"for": change(t, []string{w.ids["mila"]})})
	if by, ok := pickOf(t, w, "2026-11-19", "nina", "17:30"); !ok || by != w.ids["mila"] {
		t.Errorf("care's day after Mila took it = %q (found %v)", by, ok)
	}
	w.expect(204, "jelle", "DELETE", "/api/care/away/"+made.ID, "", nil)
	if in := instanceOn(t, w, "2026-11-19", "Pick up Nina and Tim"); len(in) != 1 || len(in[0].For) != 1 || in[0].For[0] != w.ids["mila"] {
		t.Errorf("after the away days went = %+v", in)
	}
}

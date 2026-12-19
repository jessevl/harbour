// @file planitems_test.go
// @description Tests of the plan's sibling items and their rules: Nina and Tim dropped off by Jelle
// is one event; moving and resizing one day of "Pick up Nina and Tim" changes that day for both children; asking Oma
// marks it asked; giving one child's pick-up to Mila on a day splits that day; a kid cannot change a handoff and an
// adult cannot move one to another day or give it to a helper through the calendar; a rule's pick-up minutes set the
// events' length, and a new length keeps an occurrence resized by hand.
package care_test

import (
	"context"
	"strings"
	"testing"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
)

const tz = "Europe/Amsterdam"

func at(t *testing.T, day, clock string) ical.Change {
	t.Helper()
	return change(t, ical.DateTime{DateTime: day + "T" + clock + ":00", TZID: tz})
}

// handoffOn is care's handoff of a kind at a time on a date that includes the child.
func handoffOn(t *testing.T, w *world, date, kind, clock, child string) *handoffView {
	t.Helper()
	var day dayView
	w.expect(200, "jelle", "GET", "/api/care/day?date="+date, "", &day)
	for i, h := range day.Handoffs {
		if h.Kind == kind && h.Time == clock && containsID(h.Children, w.ids[child]) {
			return &day.Handoffs[i]
		}
	}
	return nil
}

func containsID(list []string, id string) bool {
	for _, x := range list {
		if x == id {
			return true
		}
	}
	return false
}

func one(t *testing.T, w *world, date, summary string) calendar.InstanceJSON {
	t.Helper()
	in := instanceOn(t, w, date, summary)
	if len(in) != 1 {
		t.Fatalf("%d instances of %q on %s", len(in), summary, date)
	}
	return in[0]
}

func TestSiblingsShareOneHandoffEvent(t *testing.T) {
	w := newWorld(t)
	// The seed's Monday: Jelle brings both to school, one event in his lane.
	drop := one(t, w, "2026-11-09", "Drop off Nina and Tim")
	if len(drop.For) != 1 || drop.For[0] != w.ids["jelle"] || drop.Plan == nil || len(drop.Plan.Children) != 2 || len(drop.Plan.Legs) < 2 ||
		!strings.Contains(drop.Plan.Legs[0], ":2026-11-09:drop") {
		t.Fatalf("Monday's drop-off = %+v", drop)
	}

	// Thursday's pick-up from after-school care: 15 minutes later and 30 minutes long, that day only, for both.
	pick := one(t, w, "2026-11-19", "Pick up Nina and Tim")
	o, err := calstore.New(w.srv.App).ObjectByID(context.Background(), pick.Object)
	if err != nil {
		t.Fatal(err)
	}
	moveOne(t, w, *o, *pick.RecurrenceID, map[string]ical.Change{"start": at(t, "2026-11-19", "17:45"), "end": at(t, "2026-11-19", "18:15")})
	moved := one(t, w, "2026-11-19", "Pick up Nina and Tim")
	if !strings.HasPrefix(moved.Start, "2026-11-19T17:45") || !strings.HasPrefix(moved.End, "2026-11-19T18:15") {
		t.Errorf("19 November = %s to %s", moved.Start, moved.End)
	}
	for _, child := range []string{"nina", "tim"} {
		if h := handoffOn(t, w, "2026-11-19", "pick", "17:45", child); h == nil || h.By == nil || *h.By != w.ids["jelle"] {
			t.Errorf("care's 19 November for %s = %+v", child, h)
		}
		if h := handoffOn(t, w, "2026-11-26", "pick", "17:30", child); h == nil {
			t.Errorf("26 November lost %s's 17:30 pick-up", child)
		}
	}

	// Given to Oma: she is asked, and the day shows it as asked until she answers.
	var ask struct{ State string }
	w.expect(201, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"kind": "handoff", "legs": moved.Plan.Legs, "to": []string{w.ids["oma"]}}), &ask)
	if h := handoffOn(t, w, "2026-11-19", "pick", "17:45", "tim"); ask.State != "asked" || h == nil || h.State != "asked" || len(h.Children) != 2 {
		t.Errorf("after asking Oma: ask %q, handoff %+v", ask.State, h)
	}

	// One child's pick-up given to Mila on 26 November: that day splits, the rest of the series stays one item.
	tim := handoffOn(t, w, "2026-11-26", "pick", "17:30", "tim")
	var timLeg string
	for _, l := range tim.Legs {
		if strings.HasPrefix(l, "r:"+w.rule("tim", 4, "bso")) {
			timLeg = l
		}
	}
	w.expect(200, "jelle", "PATCH", "/api/care/handoffs", jsonBody(t, obj{"legs": []string{timLeg}, "by": w.ids["mila"]}), nil)
	if in := one(t, w, "2026-11-26", "Pick up Tim"); len(in.For) != 1 || in.For[0] != w.ids["mila"] {
		t.Errorf("Tim's split pick-up = %+v", in)
	}
	if in := one(t, w, "2026-11-26", "Pick up Nina"); len(in.For) != 1 || in.For[0] != w.ids["jelle"] {
		t.Errorf("Nina's pick-up on the split day = %+v", in)
	}
	if h := handoffOn(t, w, "2026-11-26", "pick", "17:30", "tim"); h == nil || h.By == nil || *h.By != w.ids["mila"] || len(h.Children) != 1 {
		t.Errorf("care's 26 November for Tim = %+v", h)
	}
	one(t, w, "2026-12-03", "Pick up Nina and Tim")

	// A second run writes nothing.
	store := calstore.New(w.srv.App)
	fam, _ := store.CollectionBySlug(context.Background(), "", "calendar", "family")
	if err := w.svc.SyncPlanEvents(context.Background()); err != nil {
		t.Fatal(err)
	}
	if after, _ := store.CollectionBySlug(context.Background(), "", "calendar", "family"); after.Modseq != fam.Modseq {
		t.Errorf("modseq %d -> %d on a run with nothing to do", fam.Modseq, after.Modseq)
	}
	if one(t, w, "2026-11-26", "Pick up Tim").For[0] != w.ids["mila"] {
		t.Error("the split did not survive a run")
	}
}

func TestOnlyAdultsChangeHandoffEvents(t *testing.T) {
	w := newWorld(t)
	pick := one(t, w, "2026-11-19", "Pick up Nina and Tim")
	body := func(changes obj) string {
		return jsonBody(t, obj{"scope": "occurrence", "recurrenceId": *pick.RecurrenceID, "changes": changes})
	}
	later := obj{"start": obj{"to": obj{"dateTime": "2026-11-19T17:45:00", "tzid": tz}}}
	if code, _, _ := w.do("nina", "PATCH", "/api/calendar/events/"+pick.Object, body(later)); code != 403 {
		t.Errorf("a kid moving a pick-up: %d, want 403", code)
	}
	if code, _, _ := w.do("nina", "DELETE", "/api/calendar/events/"+pick.Object+"?scope=occurrence&recurrenceId="+strings.ReplaceAll(*pick.RecurrenceID, "+", "%2B"), ""); code != 403 {
		t.Errorf("a kid deleting a pick-up: %d, want 403", code)
	}
	res, err := w.cal.Range(context.Background(), w.viewer("nina"), calendar.RangeQuery{From: "2026-11-19", To: "2026-11-20"})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range res.Instances {
		if in.Plan != nil && !in.ReadOnly {
			t.Errorf("a kid may change %q", in.Summary)
		}
	}
	// An adult: not to another day, not the whole series, not to a helper through the calendar.
	for name, c := range map[string]string{
		"another day": body(obj{"start": obj{"to": obj{"dateTime": "2026-11-20T17:30:00", "tzid": tz}}, "end": obj{"to": obj{"dateTime": "2026-11-20T17:45:00", "tzid": tz}}}),
		"a helper":    body(obj{"for": obj{"to": []string{w.ids["oma"]}}}),
		"the series":  jsonBody(t, obj{"scope": "series", "changes": later}),
	} {
		if code, _, _ := w.do("jelle", "PATCH", "/api/calendar/events/"+pick.Object, c); code != 400 {
			t.Errorf("%s: %d, want 400", name, code)
		}
	}
	if code, _, _ := w.do("jelle", "PATCH", "/api/calendar/events/"+pick.Object, body(obj{"for": obj{"to": []string{w.ids["mila"]}}})); code != 200 {
		t.Errorf("giving it to Mila: %d", code)
	}
}

func TestRuleMinutesSetTheLength(t *testing.T) {
	w := newWorld(t)
	rule := w.rule("nina", 5, "school")
	w.expect(400, "jelle", "PATCH", "/api/care/rules/"+rule, jsonBody(t, obj{"pick": obj{"time": "15:00", "by": w.ids["jelle"], "minutes": 3}}), nil)
	w.expect(200, "jelle", "PATCH", "/api/care/rules/"+rule, jsonBody(t, obj{"pick": obj{"time": "15:00", "by": w.ids["jelle"], "minutes": 25}}), nil)
	if in := one(t, w, "2026-11-20", "Pick up Nina"); !strings.HasPrefix(in.End, "2026-11-20T15:25") {
		t.Fatalf("a 25-minute pick-up ends %s", in.End)
	}
	// 27 November resized by hand to 40 minutes; the rule then says 20: that day keeps its 40.
	pick := one(t, w, "2026-11-27", "Pick up Nina")
	o, _ := calstore.New(w.srv.App).ObjectByID(context.Background(), pick.Object)
	moveOne(t, w, *o, *pick.RecurrenceID, map[string]ical.Change{"end": at(t, "2026-11-27", "15:40")})
	w.expect(200, "jelle", "PATCH", "/api/care/rules/"+rule, jsonBody(t, obj{"pick": obj{"time": "15:00", "by": w.ids["jelle"], "minutes": 20}}), nil)
	if in := one(t, w, "2026-11-20", "Pick up Nina"); !strings.HasPrefix(in.End, "2026-11-20T15:20") {
		t.Errorf("20 November ends %s, want 15:20", in.End)
	}
	if in := one(t, w, "2026-11-27", "Pick up Nina"); !strings.HasPrefix(in.End, "2026-11-27T15:40") {
		t.Errorf("the resized 27 November ends %s, want 15:40", in.End)
	}
	var plan struct {
		Rules []struct {
			ID   string
			Pick *struct{ Minutes int }
		}
	}
	w.expect(200, "jelle", "GET", "/api/care/plan", "", &plan)
	for _, r := range plan.Rules {
		if r.ID == rule && (r.Pick == nil || r.Pick.Minutes != 20) {
			t.Errorf("the plan says %+v", r.Pick)
		}
	}
}

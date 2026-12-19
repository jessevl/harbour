// @file plansync_test.go
// @description Tests of the plan's handoff events on the seeded household: Nina's pick-up is a weekly event on
// the Family calendar; one occurrence moved by 15 minutes and given to Mila changes only that day, in the calendar and
// in care's day; a plan change from next month keeps it and carries a later one-off change into the new series;
// closed days are auto EXDATEs; a deleted day leaves care's day; the football pick-up is open; a second run writes nothing.
package care_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/visibility"
)

// planEvents lists the Family calendar's plan events by summary and weekday rule ("Pick up Nina|BYDAY=TH").
func planEvents(t *testing.T, w *world) []calstore.Object {
	t.Helper()
	store := calstore.New(w.srv.App)
	fam, err := store.CollectionBySlug(context.Background(), "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	objs, err := store.List(context.Background(), fam.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	var out []calstore.Object
	for _, o := range objs {
		if strings.HasPrefix(o.UID, "care-plan-") && !o.Deleted {
			out = append(out, o)
		}
	}
	return out
}

// planEvent finds the one plan event whose text holds every part.
func planEvent(t *testing.T, w *world, parts ...string) calstore.Object {
	t.Helper()
	var found []calstore.Object
	for _, o := range planEvents(t, w) {
		text := strings.ReplaceAll(string(o.Data), "\r\n", "\n")
		ok := true
		for _, p := range parts {
			ok = ok && strings.Contains(text, p)
		}
		if ok {
			found = append(found, o)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d plan events with %q", len(found), parts)
	}
	return found[0]
}

func (w *world) viewer(who string) visibility.Viewer {
	w.t.Helper()
	rec, err := w.srv.App.FindRecordById("users", w.ids[who])
	if err != nil {
		w.t.Fatal(err)
	}
	return visibility.ViewerOf(rec)
}

func change(t *testing.T, to any) ical.Change {
	t.Helper()
	b, err := json.Marshal(to)
	if err != nil {
		t.Fatal(err)
	}
	return ical.Change{To: b}
}

// moveOne changes one occurrence through the calendar, as the event panel does.
func moveOne(t *testing.T, w *world, o calstore.Object, rid string, changes map[string]ical.Change) {
	t.Helper()
	cur, err := calstore.New(w.srv.App).ObjectByID(context.Background(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.cal.Patch(context.Background(), w.viewer("jelle"), o.ID, calendar.PatchInput{Scope: "occurrence", RecurrenceID: rid, Changes: changes}, cur.ETag); err != nil {
		t.Fatalf("patch %s: %v", rid, err)
	}
}

// pickOf is the pick-up of a child at a time in care's day, and who does it ("" for nobody); ok false when none.
func pickOf(t *testing.T, w *world, date, child, at string) (string, bool) {
	t.Helper()
	var day dayView
	w.expect(200, "jelle", "GET", "/api/care/day?date="+date, "", &day)
	for _, h := range day.Handoffs {
		if h.Kind != "pick" || h.Time != at {
			continue
		}
		for _, c := range h.Children {
			if c == w.ids[child] {
				if h.By == nil {
					return "", true
				}
				return *h.By, true
			}
		}
	}
	return "", false
}

func instanceOn(t *testing.T, w *world, date, summary string) []calendar.InstanceJSON {
	t.Helper()
	res, err := w.cal.Range(context.Background(), w.viewer("jelle"), calendar.RangeQuery{From: date, To: string(model.Date(date).AddDays(1))})
	if err != nil {
		t.Fatal(err)
	}
	var out []calendar.InstanceJSON
	for _, in := range res.Instances {
		if in.Summary == summary {
			out = append(out, in)
		}
	}
	return out
}

func TestPlanPickUpIsAWeeklyEvent(t *testing.T) {
	w := newWorld(t)
	o := planEvent(t, w, "SUMMARY:Pick up Nina and Tim", "BYDAY=TH")
	// Unfolded: long lines are folded at 75 octets.
	text := named(w, strings.ReplaceAll(strings.ReplaceAll(string(o.Data), "\r\n", "\n"), "\n ", ""))
	for _, want := range []string{
		"DTSTART;TZID=Europe/Amsterdam:20260903T173000", "RRULE:FREQ=WEEKLY;BYDAY=TH;UNTIL=20270709T215959Z",
		"LOCATION:Het Speelhoek", "X-HARBOUR-FOR:@jelle", "X-HARBOUR-HANDOFF:PICK", "X-HARBOUR-CHILDREN:@nina,@tim",
		// Christmas at Het Speelhoek takes those Thursdays out.
		"X-HARBOUR-AUTO=CARE:20261224T173000,20261231T173000",
		// On 12 November the swimming pick-up at 16:30 ends Nina's day in care: that day's occurrence is Tim's alone.
		"RECURRENCE-ID;TZID=Europe/Amsterdam:20261112T173000", "SUMMARY:Pick up Tim", "X-HARBOUR-CHILDREN:@tim", "X-HARBOUR-CARE-PLAN;X-PART=TRUE:",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if !strings.Contains(text, "X-HARBOUR-AUTO=CARE") {
		t.Errorf("no auto EXDATE line:\n%s", text)
	}
	in := instanceOn(t, w, "2026-11-19", "Pick up Nina and Tim")
	if len(in) != 1 || in[0].Plan == nil || len(in[0].Plan.Children) != 2 || in[0].Plan.Children[0] != w.ids["nina"] || in[0].Open || in[0].Handoff != "pick" {
		t.Fatalf("Thursday's instance = %+v", in)
	}

	// The football pick-up nobody does is an open event; its plan names Tim.
	football := instanceOn(t, w, "2026-11-11", "Pick up Tim")
	open := 0
	for _, in := range football {
		if in.Open && strings.HasSuffix(in.Start, "16:45:00+01:00") {
			open++
		}
	}
	if open != 1 {
		t.Errorf("open football pick-ups = %d in %+v", open, football)
	}

	// A second run changes nothing: no write, so the collection's modseq stays.
	store := calstore.New(w.srv.App)
	fam, _ := store.CollectionBySlug(context.Background(), "", "calendar", "family")
	if err := w.svc.SyncPlanEvents(context.Background()); err != nil {
		t.Fatal(err)
	}
	after, _ := store.CollectionBySlug(context.Background(), "", "calendar", "family")
	if after.Modseq != fam.Modseq {
		t.Errorf("modseq %d -> %d on a run with nothing to do", fam.Modseq, after.Modseq)
	}
}

func TestPlanOccurrenceMovedThenPlanChanged(t *testing.T) {
	w := newWorld(t)
	o := planEvent(t, w, "SUMMARY:Pick up Nina and Tim", "BYDAY=TH")
	cet := "+01:00"
	moveOne(t, w, o, "2026-11-19T17:30:00"+cet, map[string]ical.Change{
		"start": change(t, ical.DateTime{DateTime: "2026-11-19T17:45:00", TZID: "Europe/Amsterdam"}),
		"end":   change(t, ical.DateTime{DateTime: "2026-11-19T18:00:00", TZID: "Europe/Amsterdam"}),
		"for":   change(t, []string{w.ids["mila"]}),
	})
	moveOne(t, w, planEvent(t, w, "SUMMARY:Pick up Nina and Tim", "BYDAY=TH"), "2026-12-10T17:30:00"+cet, map[string]ical.Change{"for": change(t, []string{w.ids["mila"]})})

	// Only that day changed, in the calendar and in care's day.
	if in := instanceOn(t, w, "2026-11-19", "Pick up Nina and Tim"); len(in) != 1 || !strings.HasPrefix(in[0].Start, "2026-11-19T17:45") || len(in[0].For) != 1 || in[0].For[0] != w.ids["mila"] {
		t.Fatalf("19 November = %+v", in)
	}
	if by, ok := pickOf(t, w, "2026-11-19", "nina", "17:45"); !ok || by != w.ids["mila"] {
		t.Errorf("care's 19 November: %q %v", by, ok)
	}
	if by, ok := pickOf(t, w, "2026-11-26", "nina", "17:30"); !ok || by != w.ids["jelle"] {
		t.Errorf("care's 26 November: %q %v", by, ok)
	}

	// The plan changes from next month: Thursday's pick-up at 17:15.
	rule := w.rule("nina", 4, "bso")
	w.expect(200, "jelle", "PATCH", "/api/care/rules/"+rule, jsonBody(t, obj{"from": "2026-12-01", "pick": obj{"time": "17:15", "by": w.ids["jelle"]}}), nil)

	old := named(w, string(planEvent(t, w, "SUMMARY:Pick up Nina and Tim", "BYDAY=TH;UNTIL=20261130").Data))
	if !strings.Contains(old, "RECURRENCE-ID;TZID=Europe/Amsterdam:20261119T173000") || !strings.Contains(old, "X-HARBOUR-FOR:@mila") {
		t.Errorf("the moved day is gone from the old series:\n%s", old)
	}
	if in := instanceOn(t, w, "2026-11-19", "Pick up Nina and Tim"); len(in) != 1 || !strings.HasPrefix(in[0].Start, "2026-11-19T17:45") || in[0].For[0] != w.ids["mila"] {
		t.Errorf("19 November after the plan change = %+v", in)
	}
	// From December the siblings part: Nina at 17:15, Tim still at 17:30. The one-off change of 10 December went
	// with each into the new series, keeping its person.
	if in := instanceOn(t, w, "2026-12-10", "Pick up Nina"); len(in) != 1 || !strings.HasPrefix(in[0].Start, "2026-12-10T17:15") || in[0].For[0] != w.ids["mila"] {
		t.Errorf("10 December = %+v", in)
	}
	if in := instanceOn(t, w, "2026-12-10", "Pick up Tim"); len(in) != 1 || !strings.HasPrefix(in[0].Start, "2026-12-10T17:30") || in[0].For[0] != w.ids["mila"] {
		t.Errorf("Tim on 10 December = %+v", in)
	}
	if by, ok := pickOf(t, w, "2026-12-17", "nina", "17:15"); !ok || by != w.ids["jelle"] {
		t.Errorf("care's 17 December: %q %v", by, ok)
	}
}

func TestPlanDeletedDayAndCareWrites(t *testing.T) {
	w := newWorld(t)
	o := planEvent(t, w, "SUMMARY:Pick up Nina", "BYDAY=FR")
	cur, _ := calstore.New(w.srv.App).ObjectByID(context.Background(), o.ID)
	if err := w.cal.Delete(context.Background(), w.viewer("jelle"), o.ID, "occurrence", "2026-11-20T15:00:00+01:00", cur.ETag); err != nil {
		t.Fatal(err)
	}
	if _, ok := pickOf(t, w, "2026-11-20", "nina", "15:00"); ok {
		t.Error("a deleted pick-up is still in care's day")
	}
	if _, ok := pickOf(t, w, "2026-11-27", "nina", "15:00"); !ok {
		t.Error("the next Friday lost its pick-up")
	}
	// A care write keeps the deleted day.
	w.expect(201, "jelle", "POST", "/api/care/away", jsonBody(t, obj{"helpers": []string{w.ids["oma"]}, "from": "2027-02-01", "to": "2027-02-02"}), nil)
	root, err := contentline.Parse(planEvent(t, w, "SUMMARY:Pick up Nina", "BYDAY=FR").Data)
	if err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, l := range root.Children[0].All("EXDATE") {
		if _, auto := l.Param(props.ParamAuto); !auto && strings.Contains(l.Value, "20261120T150000") {
			kept = true
		}
	}
	if !kept {
		t.Errorf("the deleted day did not survive a care write:\n%s", root.Bytes())
	}
}

func TestPlanSyncIsQuick(t *testing.T) {
	w := newWorld(t)
	start := time.Now()
	if err := w.svc.SyncPlanEvents(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Logf("a sync with nothing to do took %v", time.Since(start))
}

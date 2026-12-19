// @file ical_test.go
// @description Unit tests for the event model: conflicts, scopes, DURATION masters, automatic EXDATEs, New and Read.
package ical

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"harbour/internal/contentline"
)

var ams = func() *time.Location { l, _ := time.LoadLocation("Europe/Amsterdam"); return l }()

func parse(t *testing.T, s string) *contentline.Component {
	t.Helper()
	c, err := contentline.Parse([]byte(strings.ReplaceAll(s, "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

func change(from, to any) Change { return Change{From: raw(from), To: raw(to)} }

const weekly = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//t//EN
BEGIN:VEVENT
UID:u1
DTSTAMP:20261101T100000Z
DTSTART;TZID=Europe/Amsterdam:20261111T164500
DURATION:PT1H30M
RRULE:FREQ=WEEKLY;BYDAY=WE
EXDATE;TZID=Europe/Amsterdam;X-HARBOUR-AUTO=TERM:20261223T164500
EXDATE;TZID=Europe/Amsterdam:20261125T164500
SUMMARY:Football
END:VEVENT
BEGIN:VEVENT
UID:u1
DTSTAMP:20261101T100000Z
RECURRENCE-ID;TZID=Europe/Amsterdam:20261118T164500
DTSTART;TZID=Europe/Amsterdam:20261118T164500
DURATION:PT1H30M
SUMMARY:Football (override)
END:VEVENT
END:VCALENDAR
`

func TestStaleFromIsReportedAndStillWritten(t *testing.T) {
	root := parse(t, weekly)
	conflicts, err := Apply(root, ScopeSeries, "", map[string]Change{"summary": change("Soccer", "Football training")}, ams)
	if err != nil || len(conflicts) != 1 || conflicts[0] != "summary" {
		t.Fatalf("conflicts = %v, err = %v", conflicts, err)
	}
	if got := root.Find("VEVENT")[0].Get("SUMMARY").Text(); got != "Football training" {
		t.Errorf("summary = %q: the last writer wins", got)
	}
}

func TestOccurrenceChangesOnlyItsOverride(t *testing.T) {
	root := parse(t, weekly)
	_, err := Apply(root, ScopeOccurrence, "2026-11-18T16:45:00+01:00", map[string]Change{"summary": change("Football (override)", "Cup final")}, ams)
	if err != nil {
		t.Fatal(err)
	}
	evs := root.Find("VEVENT")
	if len(evs) != 2 || evs[0].Get("SUMMARY").Text() != "Football" || evs[1].Get("SUMMARY").Text() != "Cup final" {
		t.Errorf("summaries: %q %q", evs[0].Get("SUMMARY").Value, evs[1].Get("SUMMARY").Value)
	}
	if evs[0].Get("SEQUENCE") != nil {
		t.Error("the master must not be touched")
	}
	// An occurrence that has no override gets one, without the rule and the exceptions.
	root = parse(t, weekly)
	if _, err := Apply(root, ScopeOccurrence, "2026-12-02T16:45:00+01:00", map[string]Change{"summary": change("Football", "Away match")}, ams); err != nil {
		t.Fatal(err)
	}
	evs = root.Find("VEVENT")
	if len(evs) != 3 {
		t.Fatalf("%d components", len(evs))
	}
	ov := evs[2]
	if ov.Get("RRULE") != nil || ov.Get("EXDATE") != nil || ov.Get("DURATION").Value != "PT1H30M" || ov.Get("RECURRENCE-ID").Value != "20261202T164500" || ov.Get("DTSTART").Value != "20261202T164500" {
		t.Errorf("override lines: %s", ov.Get("RECURRENCE-ID").Value)
	}
	if v, _ := ov.Get("RECURRENCE-ID").Param("TZID"); v != "Europe/Amsterdam" {
		t.Errorf("RECURRENCE-ID keeps the zone form of DTSTART, got %q", v)
	}
	// Not recurring: no occurrence to change.
	single := parse(t, "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:s\nDTSTART:20261111T100000Z\nEND:VEVENT\nEND:VCALENDAR\n")
	if _, err := Apply(single, ScopeOccurrence, "2026-11-11T11:00:00+01:00", map[string]Change{"summary": change("", "x")}, ams); err == nil {
		t.Error("an occurrence of a single event")
	}
}

func TestDurationMastersKeepTheirDuration(t *testing.T) {
	root := parse(t, weekly)
	end := DateTime{DateTime: "2026-11-11T19:00:00", TZID: "Europe/Amsterdam"}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"end": {To: raw(end)}}, ams); err != nil {
		t.Fatal(err)
	}
	m := root.Find("VEVENT")[0]
	if m.Get("DTEND") != nil || m.Get("DURATION").Value != "PT2H15M" {
		t.Errorf("duration = %v, dtend = %v", m.Get("DURATION").Value, m.Get("DTEND"))
	}
	ev, _, _ := Read(root, ams)
	if ev.End == nil || ev.End.DateTime != "2026-11-11T19:00:00" || ev.End.TZID != "Europe/Amsterdam" {
		t.Errorf("end read back = %+v", ev.End)
	}
}

func TestAutomaticExdatesAreNeverListedOrTouched(t *testing.T) {
	root := parse(t, weekly)
	ev, _, _ := Read(root, ams)
	if len(ev.ExDates) != 1 || ev.ExDates[0].DateTime != "2026-11-25T16:45:00" {
		t.Fatalf("exdates = %+v", ev.ExDates)
	}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"exdates": {To: raw([]DateTime{})}}, ams); err != nil {
		t.Fatal(err)
	}
	lines := root.Find("VEVENT")[0].All("EXDATE")
	if len(lines) != 1 || lines[0].Value != "20261223T164500" {
		t.Errorf("the term EXDATE must stay and the person's go: %d lines", len(lines))
	}
}

func TestExdatesMatchByInstantAcrossForms(t *testing.T) {
	root := parse(t, weekly)
	// 2026-11-25 16:45 Amsterdam is 15:45 UTC: the same exception written another way keeps the existing line.
	want := []DateTime{{DateTime: "2026-11-25T15:45:00Z"}}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"exdates": {To: raw(want)}}, ams); err != nil {
		t.Fatal(err)
	}
	if got := root.Find("VEVENT")[0].All("EXDATE"); len(got) != 2 {
		t.Errorf("%d EXDATE lines", len(got))
	}
}

func TestErrors(t *testing.T) {
	root := parse(t, weekly)
	for name, ch := range map[string]map[string]Change{
		"unknown":   {"colour": change("", "red")},
		"read-only": {"uid": change("u1", "u2")},
		"bad enum":  {"status": change("", "maybe")},
		"bad time":  {"start": {To: raw(DateTime{DateTime: "tomorrow"})}},
	} {
		if _, err := Apply(root, ScopeSeries, "", ch, ams); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := Apply(root, ScopeOccurrence, "not a time", map[string]Change{"summary": change("", "x")}, ams); err == nil {
		t.Error("bad recurrenceId accepted")
	}
	if _, err := Apply(root, ScopeOccurrence, "2026-11-18T16:45:00+01:00", map[string]Change{"rrule": change("", "FREQ=DAILY")}, ams); err == nil {
		t.Error("a rule on one occurrence")
	}
}

func TestSequenceRisesOnlyWhenATimeChanges(t *testing.T) {
	old := Now
	Now = func() time.Time { return time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC) }
	defer func() { Now = old }()
	root := parse(t, weekly)
	_, _ = Apply(root, ScopeSeries, "", map[string]Change{"summary": change("Football", "Soccer")}, ams)
	m := root.Find("VEVENT")[0]
	if m.Get("SEQUENCE") != nil || m.Get("DTSTAMP").Value != "20261114T090000Z" || m.Get("LAST-MODIFIED").Value != "20261114T090000Z" {
		t.Errorf("after a rename: seq=%v stamp=%s", m.Get("SEQUENCE"), m.Get("DTSTAMP").Value)
	}
	_, _ = Apply(root, ScopeSeries, "", map[string]Change{"rrule": change("FREQ=WEEKLY;BYDAY=WE", "FREQ=WEEKLY;BYDAY=TH")}, ams)
	if m.Get("SEQUENCE").Value != "1" {
		t.Errorf("sequence after a rule change = %v", m.Get("SEQUENCE"))
	}
}

func TestNewThenReadGivesTheEventBack(t *testing.T) {
	ev := Event{
		UID: "new-1", Summary: "Football, \"training\"; again", Description: "Line one\nLine two", Location: "VV Parkland", Place: "urn:uuid:p1",
		Start: &DateTime{DateTime: "2026-11-11T16:45:00", TZID: "Europe/Amsterdam"}, End: &DateTime{DateTime: "2026-11-11T18:15:00", TZID: "Europe/Amsterdam"},
		RRule: "FREQ=WEEKLY;BYDAY=WE", ExDates: []DateTime{{DateTime: "2026-11-25T16:45:00", TZID: "Europe/Amsterdam"}},
		For:      []string{"k1", "k2"},
		TermOnly: true, Car: true, Status: "tentative", Transp: "transparent", Class: "private",
		Reminders: []Reminder{{ID: "r1", Trigger: "-PT15M", Related: "start"}, {ID: "r2", Trigger: "2026-11-11T07:00:00Z"}},
		Attendees: []Person{{Email: "a@x.org", Name: "A", Partstat: "accepted", Role: "req-participant"}}, Organizer: &Person{Email: "o@x.org", Name: "O"},
		URL: "https://example.org/x",
	}
	root, err := New(ev, "-//Harbour//EN")
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(root, "VEVENT"); err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(root.Bytes()), "\r\n") {
		if len(l) > 75 {
			t.Errorf("unfolded line of %d octets", len(l))
		}
	}
	got, ovs, err := Read(root, ams)
	if err != nil || len(ovs) != 0 {
		t.Fatal(err, ovs)
	}
	got.Created, got.LastModified, got.Sequence = "", "", 0
	// An absolute reminder has no "related".
	got.Reminders[1].Related = ""
	if !reflect.DeepEqual(got, ev) {
		a, _ := json.MarshalIndent(got, "", " ")
		b, _ := json.MarshalIndent(ev, "", " ")
		t.Errorf("read != written\n%s\n%s", a, b)
	}
	// A second New without a UID makes one.
	ev.UID = ""
	r2, _ := New(ev, "-//Harbour//EN")
	if uid := UID(r2); len(uid) != 36 {
		t.Errorf("generated uid = %q", uid)
	}
	if _, err := New(Event{Summary: "no start"}, "x"); err == nil {
		t.Error("an event without a start")
	}
}

func TestValidateAndIndexOfAWeirdRule(t *testing.T) {
	root := parse(t, "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:w\nDTSTART:20261111T100000Z\nRRULE:FREQ=SOMETIMES\nEND:VEVENT\nEND:VCALENDAR\n")
	if err := Validate(root, "VEVENT"); err != nil {
		t.Fatal(err)
	}
	ix, err := ReadIndex(root, ams)
	if err != nil || !ix.Recurs || ix.RangeEnd.Year() != 9999 {
		t.Errorf("an unreadable rule must index as endless: %+v %v", ix, err)
	}
}

// X-HARBOUR-CAR is read, set and cleared without touching the unknown lines and parameters around it, and a DAV write
// that drops it gets it back (CarryOver).
func TestCarPropertyRoundTrip(t *testing.T) {
	const src = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:car1\nDTSTART;TZID=Europe/Amsterdam:20261112T073000\nSUMMARY:Gym\nX-VENDOR-THING;X-OPT=a:keep me\nX-HARBOUR-CAR;X-UNKNOWN=1:TRUE\nX-OTHER:also\nEND:VEVENT\nEND:VCALENDAR\n"
	root := parse(t, src)
	ev, _, err := Read(root, ams)
	if err != nil || !ev.Car {
		t.Fatalf("read: car=%v err=%v", ev.Car, err)
	}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"car": change(true, false), "summary": change("Gym", "Swim")}, ams); err != nil {
		t.Fatal(err)
	}
	out := string(root.Bytes())
	if strings.Contains(out, "X-HARBOUR-CAR") || !strings.Contains(out, "X-VENDOR-THING;X-OPT=a:keep me") || !strings.Contains(out, "X-OTHER:also") {
		t.Errorf("after clearing:\n%s", out)
	}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"car": change(false, true)}, ams); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := Read(root, ams); !got.Car || !strings.Contains(string(root.Bytes()), "X-VENDOR-THING;X-OPT=a:keep me") {
		t.Errorf("after setting:\n%s", root.Bytes())
	}

	// A phone rewrites the event and drops the property: it comes back with its parameter.
	prev := parse(t, src)
	next := parse(t, strings.Replace(strings.Replace(src, "X-HARBOUR-CAR;X-UNKNOWN=1:TRUE\n", "", 1), "Gym", "Gym 2", 1))
	if !CarryOver(prev, next) || !strings.Contains(string(next.Bytes()), "X-HARBOUR-CAR;X-UNKNOWN=1:TRUE") {
		t.Errorf("carry over:\n%s", next.Bytes())
	}
}

func TestTravelPropertyRoundTrip(t *testing.T) {
	const src = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:tr1\nDTSTART;TZID=Europe/Amsterdam:20261112T090000\nSUMMARY:Dentist\nX-VENDOR-THING;X-OPT=a:keep me\nX-HARBOUR-TRAVEL;X-UNKNOWN=1:30\nEND:VEVENT\nEND:VCALENDAR\n"
	root := parse(t, src)
	ev, _, err := Read(root, ams)
	if err != nil || ev.Travel != 30 {
		t.Fatalf("read: travel=%d err=%v", ev.Travel, err)
	}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"travel": change(30, 45)}, ams); err != nil {
		t.Fatal(err)
	}
	out := string(root.Bytes())
	if !strings.Contains(out, "X-HARBOUR-TRAVEL;X-UNKNOWN=1:45") || !strings.Contains(out, "X-VENDOR-THING;X-OPT=a:keep me") {
		t.Errorf("after 45:\n%s", out)
	}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"travel": change(45, 0)}, ams); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(root.Bytes()), "X-HARBOUR-TRAVEL") || !strings.Contains(string(root.Bytes()), "X-VENDOR-THING") {
		t.Errorf("after none:\n%s", root.Bytes())
	}
	// A phone drops it on a rewrite: it comes back.
	prev := parse(t, src)
	next := parse(t, strings.Replace(strings.Replace(src, "X-HARBOUR-TRAVEL;X-UNKNOWN=1:30\n", "", 1), "Dentist", "Dentist 2", 1))
	if !CarryOver(prev, next) || !strings.Contains(string(next.Bytes()), "X-HARBOUR-TRAVEL;X-UNKNOWN=1:30") {
		t.Errorf("carry over:\n%s", next.Bytes())
	}
	// A created event writes the property.
	made, err := New(Event{Start: &DateTime{DateTime: "2026-11-12T09:00:00", TZID: "Europe/Amsterdam"}, Summary: "x", Travel: 90}, "-//t//EN")
	if err != nil || !strings.Contains(string(made.Bytes()), "X-HARBOUR-TRAVEL:90") {
		t.Errorf("new: %v\n%v", err, made)
	}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"travel": change(0, 5000)}, ams); err == nil {
		t.Error("a day and more of travel is refused")
	}
}

func TestAppleTravelDurationIsReadAndKeptInStep(t *testing.T) {
	data, err := os.ReadFile("../testdata/clients/ios/travel-duration.ics")
	if err != nil {
		t.Fatal(err)
	}
	root, err := contentline.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	ev, _, err := Read(root, ams)
	if err != nil || ev.Travel != 45 {
		t.Fatalf("apple's PT45M reads as 45: travel=%d err=%v", ev.Travel, err)
	}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"travel": change(45, 60)}, ams); err != nil {
		t.Fatal(err)
	}
	out := string(root.Bytes())
	if !strings.Contains(out, "X-HARBOUR-TRAVEL:60") || !strings.Contains(out, "X-APPLE-TRAVEL-DURATION;VALUE=DURATION:PT1H") || !strings.Contains(out, "X-APPLE-TRAVEL-ADVISORY-BEHAVIOR:AUTOMATIC") {
		t.Errorf("after 60:\n%s", out)
	}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"travel": change(60, 0)}, ams); err != nil {
		t.Fatal(err)
	}
	out = string(root.Bytes())
	if strings.Contains(out, "X-APPLE-TRAVEL-DURATION") || strings.Contains(out, "X-HARBOUR-TRAVEL") || !strings.Contains(out, "X-APPLE-STRUCTURED-LOCATION") {
		t.Errorf("after none:\n%s", out)
	}
}

func TestAnEventInAnotherZoneKeepsItsTZIDAndItsWallTime(t *testing.T) {
	ev := Event{UID: "ny-1", Summary: "Standup", Start: &DateTime{DateTime: "2026-11-13T09:00:00", TZID: "America/New_York"}, End: &DateTime{DateTime: "2026-11-13T09:30:00", TZID: "America/New_York"}}
	root, err := New(ev, "-//Harbour//EN")
	if err != nil {
		t.Fatal(err)
	}
	text := string(root.Bytes())
	if !strings.Contains(text, "DTSTART;TZID=America/New_York:20261113T090000") || !strings.Contains(text, "DTEND;TZID=America/New_York:20261113T093000") {
		t.Errorf("stored text:\n%s", text)
	}
	got, _, err := Read(root, ams)
	if err != nil || got.Start == nil || got.Start.TZID != "America/New_York" || got.Start.DateTime != "2026-11-13T09:00:00" {
		t.Errorf("read back %+v, %v", got.Start, err)
	}
}

// stored_test.go: when a mail that brings a stored event again is known, and when it is offered because it says something new.
package extract

import (
	"slices"
	"strings"
	"testing"

	"harbour/internal/calstore/ical"
)

func calendarMail(t *testing.T, method string, events ...string) Message {
	t.Helper()
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0"}
	if method != "" {
		lines = append(lines, "METHOD:"+method)
	}
	for _, e := range events {
		lines = append(lines, "BEGIN:VEVENT", "UID:u1", "ORGANIZER:mailto:koos@bakker.example", e, "END:VEVENT")
	}
	text := strings.Join(append(lines, "END:VCALENDAR", ""), "\r\n")
	m := msg("m1", "koos@bakker.example", "2026-11-10T20:00:00+01:00", "Dinner", "See the calendar file.")
	m.Calendar = &text
	return m
}

func TestAnUpdateIsKnownOnlyWhenItSaysTheSame(t *testing.T) {
	const times = "DTSTART;TZID=Europe/Amsterdam:20261121T190000\r\nDTEND;TZID=Europe/Amsterdam:20261121T210000\r\n"
	said := ical.Details(ical.Event{Summary: "Dinner", Location: "Station, hall 2", Description: "Bring\nthe keys", Status: "confirmed"})
	own := ExistingEvent{ID: "e1", UID: "u1", Summary: "Dinner", Start: "2026-11-21T19:00:00", End: "2026-11-21T21:00:00", Details: &said}
	connected := own
	connected.ID, connected.Details = "e2", nil

	same := times + "SUMMARY:Dinner\r\nLOCATION:Station\\, hall 2\r\nDESCRIPTION:Bring\\n the keys"
	for _, c := range []struct {
		name   string
		stored []ExistingEvent
		event  string
		want   string
	}{
		{"the same", []ExistingEvent{own}, same, StateKnown},
		{"another place", []ExistingEvent{own}, strings.Replace(same, "hall 2", "hall 3", 1), StateOffered},
		{"another title", []ExistingEvent{own}, strings.Replace(same, "SUMMARY:Dinner", "SUMMARY:Lunch", 1), StateOffered},
		{"another description", []ExistingEvent{own}, same + " and the car", StateOffered},
		{"another time", []ExistingEvent{own}, strings.Replace(same, "T190000", "T180000", 1), StateOffered},
		{"now repeating", []ExistingEvent{own}, same + "\r\nRRULE:FREQ=WEEKLY", StateOffered},
		{"another place, kept by its provider", []ExistingEvent{connected}, strings.Replace(same, "hall 2", "hall 3", 1), StateKnown},
		{"another time, kept by its provider", []ExistingEvent{connected}, strings.Replace(same, "T190000", "T180000", 1), StateOffered},
		{"another place, also in a calendar only seen", []ExistingEvent{connected, own}, strings.Replace(same, "hall 2", "hall 3", 1), StateOffered},
	} {
		cx := testContext(t)
		cx.Events = c.stored
		for _, method := range []string{"REQUEST", "PUBLISH", ""} {
			fs := Find(calendarMail(t, method, c.event), cx)
			if len(fs) != 1 || fs[0].State != c.want {
				t.Errorf("%s (METHOD %q): %+v, want one finding, %s", c.name, method, fs, c.want)
			}
		}
	}
}

func TestAFileThatMovesOneOccurrenceIsOffered(t *testing.T) {
	const series = "DTSTART;TZID=Europe/Amsterdam:20261121T190000\r\nDTEND;TZID=Europe/Amsterdam:20261121T210000\r\nSUMMARY:Training\r\nRRULE:FREQ=WEEKLY"
	moved := func(start string) string {
		return "RECURRENCE-ID;TZID=Europe/Amsterdam:20261128T190000\r\nDTSTART;TZID=Europe/Amsterdam:20261128T" + start + "\r\nDTEND;TZID=Europe/Amsterdam:20261128T220000\r\nSUMMARY:Training"
	}
	cx := testContext(t)
	rule := "FREQ=WEEKLY"
	said := ical.Details(ical.Event{Summary: "Training", RRule: rule})
	at := func(clock string) *ical.DateTime {
		return &ical.DateTime{DateTime: "2026-11-28T" + clock, TZID: "Europe/Amsterdam"}
	}
	cx.Events = []ExistingEvent{{ID: "e1", UID: "u1", Summary: "Training", Start: "2026-11-21T19:00:00", End: "2026-11-21T21:00:00", RRule: &rule, Details: &said,
		Occurrences: []string{ical.Occurrence("2026-11-28T19:00:00+01:00", ical.Event{Summary: "Training", Start: at("20:00:00"), End: at("22:00:00")}, cx.Location())}}}
	states := func(method string, events ...string) string {
		var out []string
		for _, f := range Find(calendarMail(t, method, events...), cx) {
			out = append(out, f.State)
		}
		return strings.Join(out, ",")
	}
	got := []string{
		states("", series, moved("200000")), states("", series, moved("203000")), states("", series), // a file holds the whole series
		states("REQUEST", moved("200000")), states("REQUEST", moved("203000")), // an invitation to one occurrence
	}
	if want := []string{"known", "offered", "offered", "known", "offered"}; !slices.Equal(got, want) {
		t.Errorf("states = %v, want %v", got, want)
	}
}

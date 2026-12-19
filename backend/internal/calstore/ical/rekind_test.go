// @file rekind_test.go
// @description A whole repeating series turned all-day and timed again keeps its exceptions on its days: the RECURRENCE-IDs, EXDATEs and RDATEs change kind, an unmoved override follows, a moved one keeps its times.
package ical

import (
	"strings"
	"testing"
)

const kindSeries = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//t//EN
BEGIN:VEVENT
UID:k1
DTSTAMP:20261101T100000Z
DTSTART;TZID=Europe/Amsterdam:20261111T164500
DTEND;TZID=Europe/Amsterdam:20261111T181500
RRULE:FREQ=WEEKLY;BYDAY=WE
EXDATE;TZID=Europe/Amsterdam:20261125T164500
SUMMARY:Football
X-APPLE-THING:keep
END:VEVENT
BEGIN:VEVENT
UID:k1
DTSTAMP:20261101T100000Z
RECURRENCE-ID;TZID=Europe/Amsterdam:20261118T164500
DTSTART;TZID=Europe/Amsterdam:20261118T164500
DTEND;TZID=Europe/Amsterdam:20261118T181500
SUMMARY:Football (unmoved)
END:VEVENT
BEGIN:VEVENT
UID:k1
DTSTAMP:20261101T100000Z
RECURRENCE-ID;TZID=Europe/Amsterdam:20261202T164500
DTSTART;TZID=Europe/Amsterdam:20261202T180000
DTEND;TZID=Europe/Amsterdam:20261202T193000
SUMMARY:Football (moved)
END:VEVENT
END:VCALENDAR
`

func TestWholeSeriesAllDayAndBackKeepsItsExceptionsOnTheirDays(t *testing.T) {
	root := parse(t, kindSeries)
	toDate := map[string]Change{
		"start": change(map[string]any{"dateTime": "2026-11-11T16:45:00", "tzid": "Europe/Amsterdam"}, map[string]any{"date": "2026-11-11"}),
		"end":   change(map[string]any{"dateTime": "2026-11-11T18:15:00", "tzid": "Europe/Amsterdam"}, map[string]any{"date": "2026-11-12"}),
	}
	if _, err := Apply(root, ScopeSeries, "", toDate, ams); err != nil {
		t.Fatal(err)
	}
	text := string(root.Bytes())
	for _, want := range []string{
		"EXDATE;VALUE=DATE:20261125",
		"RECURRENCE-ID;VALUE=DATE:20261118",
		"RECURRENCE-ID;VALUE=DATE:20261202",
		"X-APPLE-THING:keep",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("after all-day, missing %q:\n%s", want, text)
		}
	}
	evs := root.Find("VEVENT")
	if got := evs[1].Get("DTSTART").Value; got != "20261118" || evs[1].Get("DTEND").Value != "20261119" {
		t.Errorf("the unmoved override did not follow: %s %s", got, evs[1].Get("DTEND").Value)
	}
	if got := evs[2].Get("DTSTART").Value; got != "20261202T180000" {
		t.Errorf("the moved override lost its own time: %s", got)
	}
	// The series' instances: the 18th and the 2nd still replace their days (no double instance), the 25th is gone.
	if n := strings.Count(text, "RECURRENCE-ID"); n != 2 {
		t.Errorf("%d RECURRENCE-IDs", n)
	}

	toTimed := map[string]Change{
		"start": change(map[string]any{"date": "2026-11-11"}, map[string]any{"dateTime": "2026-11-11T09:30:00", "tzid": "Europe/Amsterdam"}),
		"end":   change(map[string]any{"date": "2026-11-12"}, map[string]any{"dateTime": "2026-11-11T10:30:00", "tzid": "Europe/Amsterdam"}),
	}
	if _, err := Apply(root, ScopeSeries, "", toTimed, ams); err != nil {
		t.Fatal(err)
	}
	text = string(root.Bytes())
	for _, want := range []string{
		"EXDATE;TZID=Europe/Amsterdam:20261125T093000",
		"RECURRENCE-ID;TZID=Europe/Amsterdam:20261118T093000",
		"RECURRENCE-ID;TZID=Europe/Amsterdam:20261202T093000",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("after timed again, missing %q:\n%s", want, text)
		}
	}
	evs = root.Find("VEVENT")
	if evs[1].Get("DTSTART").Value != "20261118T093000" || evs[1].Get("DTEND").Value != "20261118T103000" {
		t.Errorf("the unmoved override did not follow back: %s %s", evs[1].Get("DTSTART").Value, evs[1].Get("DTEND").Value)
	}
}

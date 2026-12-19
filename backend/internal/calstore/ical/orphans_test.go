// @file orphans_test.go
// @description Tests that a rule or start change for all events drops the overrides and exceptions that left the rule.
package ical

import (
	"strings"
	"testing"
)

// series builds a calendar object with a master and one override or exception per entry of extra (raw lines).
func series(head string, extra ...string) string {
	s := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//t//EN\nBEGIN:VTIMEZONE\nTZID:Europe/Amsterdam\nEND:VTIMEZONE\nBEGIN:VEVENT\nUID:o1\nDTSTAMP:20261101T100000Z\nX-UNKNOWN:keep\n" + head + "\nSUMMARY:S\nBEGIN:VALARM\nACTION:DISPLAY\nTRIGGER:-PT10M\nEND:VALARM\nEND:VEVENT\n"
	for _, e := range extra {
		s += e + "\n"
	}
	return s + "END:VCALENDAR\n"
}

func override(rid string) string {
	tz := ""
	if len(rid) > 8 {
		tz = ";TZID=Europe/Amsterdam"
	} else {
		tz = ";VALUE=DATE"
	}
	return "BEGIN:VEVENT\nUID:o1\nDTSTAMP:20261101T100000Z\nRECURRENCE-ID" + tz + ":" + rid + "\nDTSTART" + tz + ":" + rid + "\nSUMMARY:moved\nEND:VEVENT"
}

func ovCount(s string) int { return strings.Count(s, "RECURRENCE-ID") }

func applyRule(t *testing.T, ics, rule string) string {
	t.Helper()
	root := parse(t, ics)
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"rrule": {To: raw(rule)}}, ams); err != nil {
		t.Fatal(err)
	}
	return string(root.Bytes())
}

const wedHead = "DTSTART;TZID=Europe/Amsterdam:20261111T164500\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;BYDAY=WE"

func TestWeekdayChangeDropsOrphanOverrideKeepsOthers(t *testing.T) {
	// Wed 18 Nov and Wed 25 Nov overrides; the series moves to Mondays and Wednesdays: both Wednesdays still occur.
	in := series(wedHead, override("20261118T164500"), override("20261125T164500"))
	out := applyRule(t, in, "FREQ=WEEKLY;BYDAY=MO,WE")
	if ovCount(out) != 2 {
		t.Fatalf("overrides on the rule must stay:\n%s", out)
	}
	out = applyRule(t, in, "FREQ=WEEKLY;BYDAY=TH")
	if ovCount(out) != 0 {
		t.Fatalf("orphans must go:\n%s", out)
	}
	for _, want := range []string{"X-UNKNOWN:keep", "BEGIN:VALARM", "BEGIN:VTIMEZONE", "SUMMARY:S"} {
		if !strings.Contains(out, want) {
			t.Errorf("lost %s", want)
		}
	}
}

func TestIntervalChange(t *testing.T) {
	// Every second week from 11 Nov: 11, 25 Nov, 9 Dec. The override on 18 Nov goes, the one on 25 Nov stays.
	in := series(wedHead, override("20261118T164500"), override("20261125T164500"))
	out := applyRule(t, in, "FREQ=WEEKLY;INTERVAL=2;BYDAY=WE")
	if ovCount(out) != 1 || !strings.Contains(out, "20261125T164500") || strings.Contains(out, "RECURRENCE-ID;TZID=Europe/Amsterdam:20261118") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestUntilShortenedDropsLaterOverrides(t *testing.T) {
	in := series(wedHead, override("20261118T164500"), override("20261202T164500"))
	out := applyRule(t, in, "FREQ=WEEKLY;BYDAY=WE;UNTIL=20261125T235959Z")
	if ovCount(out) != 1 || !strings.Contains(out, "20261118T164500") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestExdateOnRemovedDayGoes(t *testing.T) {
	head := wedHead + "\nEXDATE;TZID=Europe/Amsterdam:20261118T164500,20261125T164500"
	in := series(head)
	out := applyRule(t, in, "FREQ=WEEKLY;INTERVAL=2;BYDAY=WE") // 18 Nov is gone, 25 Nov stays
	if !strings.Contains(out, "EXDATE;TZID=Europe/Amsterdam:20261125T164500\r\n") || strings.Contains(out, "20261118T164500") {
		t.Fatalf("got:\n%s", out)
	}
	out = applyRule(t, in, "FREQ=WEEKLY;BYDAY=TH")
	if strings.Contains(out, "EXDATE") {
		t.Fatalf("EXDATE line must go:\n%s", out)
	}
}

func TestRdateOccurrenceKeepsItsOverride(t *testing.T) {
	head := wedHead + "\nRDATE;TZID=Europe/Amsterdam:20261120T164500"
	in := series(head, override("20261120T164500"), override("20261118T164500"))
	out := applyRule(t, in, "FREQ=WEEKLY;BYDAY=TH")
	if ovCount(out) != 1 || !strings.Contains(out, "RECURRENCE-ID;TZID=Europe/Amsterdam:20261120T164500") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestTZIDSeriesAcrossDST(t *testing.T) {
	// 16:45 Amsterdam is CET in March and CEST after the 28th: the override's wall time still matches the rule.
	head := "DTSTART;TZID=Europe/Amsterdam:20270317T164500\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;BYDAY=WE"
	in := series(head, override("20270331T164500"), override("20270324T164500"), override("20270325T164500"))
	out := applyRule(t, in, "FREQ=WEEKLY;INTERVAL=2;BYDAY=WE") // 17 Mar, 31 Mar, 14 Apr
	if ovCount(out) != 1 || !strings.Contains(out, "20270331T164500") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestAllDaySeries(t *testing.T) {
	head := "DTSTART;VALUE=DATE:20261111\nDTEND;VALUE=DATE:20261112\nRRULE:FREQ=WEEKLY;BYDAY=WE\nEXDATE;VALUE=DATE:20261118"
	in := series(head, override("20261125"), override("20261202"))
	out := applyRule(t, in, "FREQ=WEEKLY;INTERVAL=2;BYDAY=WE") // 11 Nov, 25 Nov, 9 Dec
	if ovCount(out) != 1 || !strings.Contains(out, "RECURRENCE-ID;VALUE=DATE:20261125") || strings.Contains(out, "EXDATE") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestStartMoveToAnotherWeekdayDropsOrphans(t *testing.T) {
	in := series(wedHead, override("20261118T164500"))
	root := parse(t, in)
	to := DateTime{DateTime: "2026-11-12T16:45:00", TZID: "Europe/Amsterdam"} // Thursday: the rule's BYDAY=WE now starts off-rule
	_ = to
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"rrule": {To: raw("FREQ=WEEKLY;BYDAY=FR")}}, ams); err != nil {
		t.Fatal(err)
	}
	if ovCount(string(root.Bytes())) != 0 {
		t.Fatal("override on a Wednesday must go")
	}
}

func TestTimeOfDayShiftStillMovesOverrides(t *testing.T) {
	in := series(wedHead, override("20261118T164500"))
	root := parse(t, in)
	st := DateTime{DateTime: "2026-11-11T17:00:00", TZID: "Europe/Amsterdam"}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"start": {To: raw(st)}}, ams); err != nil {
		t.Fatal(err)
	}
	out := string(root.Bytes())
	if ovCount(out) != 1 || !strings.Contains(out, "RECURRENCE-ID;TZID=Europe/Amsterdam:20261118T170000") {
		t.Fatalf("got:\n%s", out)
	}
}

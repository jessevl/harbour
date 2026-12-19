// @file rezone_test.go
// @description Tests ReindexTimes: after the household's zone changes, floating and all-day events get the new zone's instants in the index, events with a TZID keep theirs, and the text, ETag and modseq stay.
package calstore

import (
	"context"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
)

func TestReindexTimesFollowsTheHouseholdZone(t *testing.T) {
	e := newEnv(t)
	floating := strings.Replace(strings.Replace(string(ics("float", "Dentist", "")), "DTSTART;TZID=Europe/Amsterdam:", "DTSTART:", 1), "DTEND;TZID=Europe/Amsterdam:", "DTEND:", 1)
	e.put(t, "float.ics", []byte(floating), PutOptions{})
	zoned := e.put(t, "zoned.ics", ics("zoned", "Football", ""), PutOptions{})
	allDay := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:day\r\nDTSTAMP:20261101T100000Z\r\nDTSTART;VALUE=DATE:20261112\r\nSUMMARY:Camp\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	e.put(t, "day.ics", []byte(allDay), PutOptions{})

	read := func(href string) (start, rangeStart, etag string) {
		var row struct {
			S string `db:"dtstart"`
			R string `db:"rangeStart"`
			E string `db:"etag"`
		}
		if err := e.app.DB().NewQuery("SELECT dtstart, rangeStart, etag FROM dav_objects WHERE href = {:h}").Bind(dbx.Params{"h": href}).One(&row); err != nil {
			t.Fatal(err)
		}
		return row.S, row.R, row.E
	}
	if s, _, _ := read("float.ics"); s != "2026-11-11 15:45:00.000Z" {
		t.Fatalf("floating start in Amsterdam = %q", s)
	}
	modseq := e.collModseq(t, e.family.ID)
	_, _, etag := read("float.ics")

	// Nothing changed yet: nothing is written.
	changed, err := e.store.ReindexTimes(context.Background(), nil)
	if err != nil || len(changed) != 0 {
		t.Fatalf("before the change: %v, %v", changed, err)
	}

	if _, err := e.app.DB().NewQuery("UPDATE household SET timeZone = 'America/New_York'").Execute(); err != nil {
		t.Fatal(err)
	}
	var calls, lastTotal int
	changed, err = e.store.ReindexTimes(context.Background(), func(done, total int) { calls++; lastTotal = total })
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0] != e.family.ID || calls == 0 || lastTotal != 3 {
		t.Fatalf("changed = %v, progress calls %d of %d", changed, calls, lastTotal)
	}
	if s, r, et := read("float.ics"); s != "2026-11-11 21:45:00.000Z" || r != s || et != etag {
		t.Errorf("floating event after the change: start %q range %q etag %q (was %q)", s, r, et, etag)
	}
	if s, _, _ := read("day.ics"); s != "2026-11-12 05:00:00.000Z" {
		t.Errorf("all-day event after the change: %q", s)
	}
	if s, _, et := read("zoned.ics"); s != "2026-11-11 15:45:00.000Z" || et != zoned.Object.ETag {
		t.Errorf("an event with a TZID keeps its instant and text: %q %q", s, et)
	}
	if got := e.collModseq(t, e.family.ID); got != modseq {
		t.Errorf("modseq moved from %d to %d; the text did not change", modseq, got)
	}
}

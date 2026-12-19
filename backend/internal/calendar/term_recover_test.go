// @file term_recover_test.go
// @description Term time that recovers by itself: a term calendar whose holidays are timed from midnight to midnight (with a TZID) closes those days, a timed event that covers no whole day closes none, and the rewrite goes past an event it cannot write.
// Used by: go test.
package calendar_test

import (
	"regexp"
	"strings"
	"testing"

	"harbour/internal/calstore"
)

const ams = "Europe/Amsterdam"

var uidLine = regexp.MustCompile(`UID:[^\r\n]*`)

func termEvent(uid, summary, start, end string) []byte {
	return []byte(strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//test//EN", "BEGIN:VEVENT", "UID:" + uid, "DTSTAMP:20261101T080000Z",
		"DTSTART;TZID=" + ams + ":" + start, "DTEND;TZID=" + ams + ":" + end, "SUMMARY:" + summary, "END:VEVENT", "END:VCALENDAR", ""}, "\r\n"))
}

func TestTimedWholeDaysInTheTermCalendarCloseThem(t *testing.T) {
	w := newWorld(t)
	term := w.collection("", "school-holidays").ID
	// A study day published as a timed event from midnight to midnight, and a parents' evening that closes nothing.
	if _, err := w.store.Put(t0(), term, "study.ics", termEvent("study@test", "Study day", "20261209T000000", "20261210T000000"), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.Put(t0(), term, "evening.ics", termEvent("evening@test", "Parents' evening", "20261216T100000", "20261216T230000"), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.RewriteTermEvents(t0()); err != nil {
		t.Fatal(err)
	}
	text := w.storedText(w.footballID())
	if !strings.Contains(text, "20261209T164500") {
		t.Errorf("the timed study day did not close 9 December:\n%s", text)
	}
	if strings.Contains(text, "20261216T164500") {
		t.Errorf("an evening event closed 16 December:\n%s", text)
	}
}

func TestTermRewriteGoesPastAnEventItCannotWrite(t *testing.T) {
	w := newWorld(t)
	football := w.footballID()
	// A second term-only event, then the first is made unreadable.
	other := strings.Replace(w.storedText(football), "SUMMARY:Football", "SUMMARY:Swimming", 1)
	other = uidLine.ReplaceAllString(other, "UID:swim-term@test")
	cal := w.collection("jelle", "personal").ID
	put, err := w.store.Put(t0(), cal, "swim.ics", []byte(other), calstore.PutOptions{Via: "api"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.srv.App.DB().NewQuery("UPDATE dav_objects SET data = 'BEGIN:VCALENDAR X-HARBOUR-TERM-ONLY broken' WHERE id = {:id}").Bind(map[string]any{"id": football}).Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.Put(t0(), w.collection("", "school-holidays").ID, "extra.ics", termEvent("extra@test", "Extra day", "20261209T000000", "20261210T000000"), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	n, err := w.svc.RewriteTermEvents(t0())
	if err == nil || !strings.Contains(err.Error(), "1 of 2") {
		t.Errorf("rewrite error = %v, want one of two failed", err)
	}
	if n != 1 {
		t.Errorf("rewrote %d, want the readable one", n)
	}
	if text := w.storedText(put.Object.ID); !strings.Contains(text, "20261209T164500") {
		t.Errorf("the event after the unreadable one was not rewritten:\n%s", text)
	}
}

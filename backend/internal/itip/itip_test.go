// @file itip_test.go
// @description Round trips of Request, Cancel and Reply through Read, and what a REPLY must not carry.
package itip

import (
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore/ical"
)

func event() ical.Event {
	return ical.Event{
		UID: "uid-1@harbour.test", Summary: "Play date", Location: "De Berkhof", Description: "private note",
		Start:     &ical.DateTime{DateTime: "2026-11-14T14:00:00", TZID: "Europe/Amsterdam"},
		End:       &ical.DateTime{DateTime: "2026-11-14T17:00:00", TZID: "Europe/Amsterdam"},
		Reminders: []ical.Reminder{{ID: "r", Trigger: "-PT15M"}}, Sequence: 2,
	}
}

var (
	org = ical.Person{Email: "jelle@harbour.test", Name: "Jelle"}
	wil = ical.Person{Email: "wil@example.org", Name: "Wil"}
)

func TestRequestRoundTrip(t *testing.T) {
	raw, err := Request(event(), org, []ical.Person{wil}, "-//Harbour//EN")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{"METHOD:REQUEST", "SEQUENCE:2", "RSVP=TRUE", "PARTSTAT=NEEDS-ACTION", "ORGANIZER"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, "VALARM") {
		t.Error("an alarm travelled")
	}
	inv, err := Read(raw, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Method != MethodRequest || inv.UID != "uid-1@harbour.test" || inv.Sequence != 2 || inv.Organizer.Email != "jelle@harbour.test" ||
		len(inv.Attendees) != 1 || inv.Attendees[0].Email != "wil@example.org" || inv.Attendees[0].Partstat != "needs-action" || inv.Event.Summary != "Play date" {
		t.Errorf("%+v", inv)
	}
}

func TestCancelRaisesTheSequence(t *testing.T) {
	raw, err := Cancel(event(), org, []ical.Person{wil}, "-//Harbour//EN")
	if err != nil {
		t.Fatal(err)
	}
	inv, err := Read(raw, time.UTC)
	if err != nil || inv.Method != MethodCancel || inv.Sequence != 3 || inv.Event.Status != "cancelled" {
		t.Errorf("%+v %v", inv, err)
	}
}

func TestReplyCarriesOnlyTheAnswer(t *testing.T) {
	raw, err := Reply(event(), org, wil, "Accepted", "-//Harbour//EN")
	if err != nil {
		t.Fatal(err)
	}
	if s := string(raw); strings.Contains(s, "private note") || strings.Contains(s, "De Berkhof") {
		t.Errorf("a reply gave away details:\n%s", s)
	}
	inv, err := Read(raw, time.UTC)
	if err != nil || inv.Method != MethodReply || len(inv.Attendees) != 1 || inv.Attendees[0].Partstat != "accepted" {
		t.Errorf("%+v %v", inv, err)
	}
	if _, err := Reply(event(), org, wil, "needs-action", "x"); err == nil {
		t.Error("needs-action is not an answer")
	}
}

func TestReadRejectsAnObjectWithoutAMethod(t *testing.T) {
	if _, err := Read([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:x\r\nDTSTART:20261114T140000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"), nil); err == nil {
		t.Error("no METHOD accepted")
	}
}

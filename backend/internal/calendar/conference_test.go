package calendar_test

import (
	"strings"
	"testing"

	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/itip"
)

const confICS = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//x//EN\r\nBEGIN:VEVENT\r\nUID:c1\r\nDTSTAMP:20261110T090000Z\r\nDTSTART:20261110T100000Z\r\nDTEND:20261110T110000Z\r\nSUMMARY:Sync\r\nX-CUSTOM;P=1:keep me\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestConferenceRoundTrip(t *testing.T) {
	root, err := contentline.Parse([]byte(confICS))
	if err != nil {
		t.Fatal(err)
	}
	const link = "https://meet.jit.si/harbour-9f3c2a7e41b8d065"
	res, err := ical.Apply(root, ical.ScopeSeries, "", map[string]ical.Change{"conference": {From: []byte(`""`), To: []byte(`"` + link + `"`)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 0 {
		t.Fatalf("conflicts %v", res)
	}
	text := strings.ReplaceAll(string(root.Bytes()), "\r\n ", "")
	if !strings.Contains(text, "CONFERENCE;FEATURE=VIDEO;VALUE=URI:"+link) && !strings.Contains(text, "CONFERENCE;VALUE=URI;FEATURE=VIDEO:"+link) {
		t.Fatalf("no CONFERENCE line:\n%s", text)
	}
	if !strings.Contains(text, "X-CUSTOM;P=1:keep me") {
		t.Fatalf("unknown property lost:\n%s", text)
	}
	again, err := contentline.Parse(root.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	master, _, err := ical.Read(again, nil)
	if err != nil {
		t.Fatal(err)
	}
	if master.Conference != link {
		t.Fatalf("read back %q", master.Conference)
	}
	// Removing it takes the line away and nothing else.
	if _, err := ical.Apply(root, ical.ScopeSeries, "", map[string]ical.Change{"conference": {From: []byte(`"` + link + `"`), To: []byte(`""`)}}, nil); err != nil {
		t.Fatal(err)
	}
	if text = strings.ReplaceAll(string(root.Bytes()), "\r\n ", ""); strings.Contains(text, "CONFERENCE") || !strings.Contains(text, "X-CUSTOM") {
		t.Fatalf("removal wrong:\n%s", text)
	}
}

func TestInvitationCarriesTheCall(t *testing.T) {
	start := &ical.DateTime{DateTime: "2026-11-10T10:00:00", TZID: "UTC"}
	ev := ical.Event{UID: "c2", Summary: "Sync", Start: start, Conference: "https://meet.jit.si/harbour-abc"}
	out, err := itip.Request(ev, ical.Person{Email: "a@x.test"}, []ical.Person{{Email: "b@x.test"}}, "-//t//EN")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ReplaceAll(string(out), "\r\n ", "")
	if !strings.Contains(s, "CONFERENCE") || !strings.Contains(s, "Join: https://meet.jit.si/harbour-abc") {
		t.Fatalf("invitation lacks the call:\n%s", s)
	}
}

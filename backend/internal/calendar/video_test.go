// @file video_test.go
// @description Video links on events: the range gives an instance the join address of its video call (the notes, the place, the URL or the provider's conference data, an override its own) only to a viewer who sees the event in full, and an object carries the provider's conference link for its panel.
package calendar_test

import (
	"testing"

	"harbour/internal/calstore"
)

func TestVideoLinkOnInstancesAndObjects(t *testing.T) {
	w := newWorld(t)
	personal := w.collection("jelle", "personal")
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//t//EN\r\n" +
		"BEGIN:VEVENT\r\nUID:standup@test\r\nDTSTAMP:20261101T000000Z\r\nDTSTART;TZID=Europe/Amsterdam:20261110T090000\r\nDTEND;TZID=Europe/Amsterdam:20261110T093000\r\nRRULE:FREQ=DAILY;COUNT=3\r\nSUMMARY:Stand-up\r\n" +
		"X-HARBOUR-GOOGLE;X-FIELD=hangoutLink:\"https://meet.google.com/abc-defg-hij\"\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:standup@test\r\nDTSTAMP:20261101T000000Z\r\nRECURRENCE-ID;TZID=Europe/Amsterdam:20261111T090000\r\nDTSTART;TZID=Europe/Amsterdam:20261111T100000\r\nDTEND;TZID=Europe/Amsterdam:20261111T103000\r\nSUMMARY:Stand-up\r\n" +
		"DESCRIPTION:Today on Zoom: https://zoom.us/j/42\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	res, err := w.store.Put(t0(), personal.ID, "standup.ics", []byte(ics), calstore.PutOptions{Via: "dav", Actor: w.ids["jelle"]})
	if err != nil {
		t.Fatal(err)
	}

	type inst struct {
		Summary, Start, Video, Level string
	}
	read := func(who string) []inst {
		var r struct{ Instances []inst }
		if code := w.call(who, "GET", "/api/calendar/range?from=2026-11-09&to=2026-11-16", "", &r); code != 200 {
			t.Fatalf("range as %s: %d", who, code)
		}
		var out []inst
		for _, in := range r.Instances {
			if in.Summary == "Stand-up" || (in.Summary == "Busy" && in.Start[:10] >= "2026-11-10" && in.Start[:10] <= "2026-11-12" && in.Start[11:13] <= "10") {
				out = append(out, in)
			}
		}
		return out
	}
	got := read("jelle")
	if len(got) != 3 {
		t.Fatalf("Jelle sees %d stand-ups: %+v", len(got), got)
	}
	want := map[string]string{"2026-11-10": "https://meet.google.com/abc-defg-hij", "2026-11-11": "https://zoom.us/j/42", "2026-11-12": "https://meet.google.com/abc-defg-hij"}
	for _, in := range got {
		if in.Video != want[in.Start[:10]] {
			t.Errorf("%s: video %q, want %q", in.Start, in.Video, want[in.Start[:10]])
		}
	}
	for _, in := range read("nina") {
		if in.Video != "" {
			t.Errorf("Nina sees Jelle's stand-up as %s with its video link %q", in.Level, in.Video)
		}
	}

	var obj struct{ Conference string }
	if code := w.call("jelle", "GET", "/api/calendar/objects/"+res.Object.ID, "", &obj); code != 200 {
		t.Fatalf("object: %d", code)
	}
	if obj.Conference != "https://meet.google.com/abc-defg-hij" {
		t.Errorf("conference %q", obj.Conference)
	}
	obj.Conference = ""
	if code := w.call("nina", "GET", "/api/calendar/objects/"+res.Object.ID, "", &obj); code == 200 && obj.Conference != "" {
		t.Errorf("Nina reads the conference link %q", obj.Conference)
	}
}

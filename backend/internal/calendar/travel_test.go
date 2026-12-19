// @file travel_test.go
// @description Travel time through the API: a created event stores X-HARBOUR-TRAVEL and answers `travel` on its instance, a PATCH changes and clears it, a bad value is refused, and the free-slot engine counts the travel before an event as busy.
package calendar_test

import (
	"strconv"
	"strings"
	"testing"
)

func TestTravelCreatePatchAndFreeSlots(t *testing.T) {
	w := newWorld(t)
	personal := w.collection("jelle", "personal").ID
	body := `{"collection": "` + personal + `", "event": {"summary": "Dentist", "start": {"dateTime": "2026-12-01T10:00:00"}, "end": {"dateTime": "2026-12-01T11:00:00"}, "travel": 60}}`
	var out struct {
		Object    obj
		Instances []struct{ Travel int }
	}
	if code := w.call("jelle", "POST", "/api/calendar/events", body, &out); code != 201 {
		t.Fatalf("create: %d", code)
	}
	if len(out.Instances) != 1 || out.Instances[0].Travel != 60 || !strings.Contains(w.storedText(out.Object.ID), "X-HARBOUR-TRAVEL:60") {
		t.Fatalf("travel not kept: %+v\n%s", out.Instances, w.storedText(out.Object.ID))
	}
	// The hour of travel before 10:00 is busy: no 60-minute slot starts at 09:00 or ends after 09:00.
	got := w.free("jelle", "from=2026-12-01&days=1&minutes=60&start=08:00&end=12:00")
	for _, s := range got.Slots {
		if strings.Contains(s.Start, "T08:00:00") && !strings.Contains(s.End, "T09:00:00") {
			t.Errorf("slot %v runs into the travel", s)
		}
	}
	if len(got.Slots) != 2 || !strings.Contains(got.Slots[0].Start, "T08:00:00") || !strings.Contains(got.Slots[0].End, "T09:00:00") || !strings.Contains(got.Slots[1].Start, "T11:00:00") {
		t.Errorf("slots with travel = %v", got.Slots)
	}
	patch := func(from, to int) int {
		return w.call("jelle", "PATCH", "/api/calendar/events/"+out.Object.ID, `{"changes": {"travel": {"from": `+strconv.Itoa(from)+`, "to": `+strconv.Itoa(to)+`}}}`, nil)
	}
	if code := patch(60, 30); code != 200 || !strings.Contains(w.storedText(out.Object.ID), "X-HARBOUR-TRAVEL:30") {
		t.Fatalf("patch: %d\n%s", code, w.storedText(out.Object.ID))
	}
	if code := patch(30, 5000); code != 400 {
		t.Errorf("a day of travel and more = %d, want 400", code)
	}
	if code := patch(30, 0); code != 200 || strings.Contains(w.storedText(out.Object.ID), "X-HARBOUR-TRAVEL") {
		t.Errorf("clear: %d\n%s", code, w.storedText(out.Object.ID))
	}
}

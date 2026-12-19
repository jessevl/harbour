// @file orphans_test.go
// @description A PATCH for all events that changes the rule drops the overrides that left it, writes once (one ETag change, one modseq bump) and keeps the rest of the object.
package calendar_test

import (
	"context"
	"strings"
	"testing"
)

func TestPatchRuleForAllEventsDropsOrphanOverride(t *testing.T) {
	w := newWorld(t)
	personal := w.collection("jelle", "personal")
	orig := w.put(personal.ID, "orig-3.ics", withEverything) // Thursdays, 4 times, an override on 19 Nov
	before, _ := w.store.Collection(context.Background(), personal.ID)

	body := `{"changes": {"rrule": {"from": "FREQ=WEEKLY;COUNT=4", "to": "FREQ=WEEKLY;BYDAY=FR;COUNT=4"}}}`
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+orig.ID, body, nil); code != 200 {
		t.Fatalf("patch = %d", code)
	}
	text := w.storedText(orig.ID)
	if strings.Contains(text, "RECURRENCE-ID") || strings.Contains(text, "Swim late") {
		t.Errorf("the orphan override stayed:\n%s", text)
	}
	for _, want := range []string{"X-APPLE-TRAVEL-ADVISORY-BEHAVIOR:AUTOMATIC", "BEGIN:VALARM", "BYDAY=FR", "UID:orig-1@test"} {
		if !strings.Contains(text, want) {
			t.Errorf("lost %q:\n%s", want, text)
		}
	}
	now, err := w.store.ObjectByID(context.Background(), orig.ID)
	if err != nil || now.ETag == orig.ETag {
		t.Errorf("etag %q -> %v, err %v", orig.ETag, now.ETag, err)
	}
	after, _ := w.store.Collection(context.Background(), personal.ID)
	if after.Modseq != before.Modseq+1 {
		t.Errorf("modseq %d -> %d, want one bump", before.Modseq, after.Modseq)
	}
}

// @file duplicate_test.go
// @description Tests of POST /api/calendar/objects/{id}/duplicate: the copy keeps unknown properties, alarms, X-HARBOUR-FOR and the car and drops the guests, the organizer, the sequence, the overrides and the source; it has a new UID and href; the collection's modseq goes up; no invitation is sent; a feed, a care event and a handoff answer 409.
package calendar_test

import (
	"context"
	"strings"
	"testing"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/visibility"
)

type countingInviter struct{ calls int }

func (c *countingInviter) InviteJSON(context.Context, visibility.Viewer, string, []byte) (any, error) {
	c.calls++
	return nil, nil
}

func (c *countingInviter) EventChanged(context.Context, visibility.Viewer, *calendar.ObjectJSON, *calendar.ObjectJSON, bool) {
	c.calls++
}

const withEverything = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Apple Inc.//iOS 17//EN\r\nBEGIN:VEVENT\r\nUID:orig-1@test\r\nDTSTAMP:20261101T080000Z\r\n" +
	"DTSTART;TZID=Europe/Amsterdam:20261112T160000\r\nDTEND;TZID=Europe/Amsterdam:20261112T170000\r\nRRULE:FREQ=WEEKLY;COUNT=4\r\nSEQUENCE:3\r\nSUMMARY:Swim\r\nLOCATION:De Bilt\r\n" +
	"ORGANIZER;CN=Ilse:mailto:ilse@example.org\r\nATTENDEE;PARTSTAT=ACCEPTED:mailto:jelle@harbour.test\r\n" +
	"X-APPLE-TRAVEL-ADVISORY-BEHAVIOR:AUTOMATIC\r\nX-HARBOUR-FOR:PERSON\r\nX-HARBOUR-CAR:1\r\nX-HARBOUR-SOURCE:thread-1\r\n" +
	"BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nDESCRIPTION:Swim\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:orig-1@test\r\nDTSTAMP:20261101T080000Z\r\nRECURRENCE-ID;TZID=Europe/Amsterdam:20261119T160000\r\nDTSTART;TZID=Europe/Amsterdam:20261119T170000\r\nDTEND;TZID=Europe/Amsterdam:20261119T180000\r\nSUMMARY:Swim late\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func oneEvent(uid, extra string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261101T080000Z\r\nDTSTART:20261112T070000Z\r\nDTEND:20261112T073000Z\r\nSUMMARY:Thing\r\n" + extra + "END:VEVENT\r\nEND:VCALENDAR\r\n"
}

func (w *world) put(collection, href, text string) calstore.Object {
	w.t.Helper()
	res, err := w.store.Put(context.Background(), collection, href, []byte(text), calstore.PutOptions{Via: "dav"})
	if err != nil {
		w.t.Fatal(err)
	}
	return *res.Object
}

func TestDuplicateKeepsTheTextAndDropsWhatIsPersonal(t *testing.T) {
	w := newWorld(t)
	inv := &countingInviter{}
	w.svc.SetInviter(inv)
	personal := w.collection("jelle", "personal")
	orig := w.put(personal.ID, "orig-1.ics", strings.Replace(withEverything, "X-HARBOUR-FOR:PERSON", "X-HARBOUR-FOR:"+w.ids["tim"], 1))
	before, _ := w.store.Collection(context.Background(), personal.ID)

	var out struct{ Object obj }
	if code := w.call("jelle", "POST", "/api/calendar/objects/"+orig.ID+"/duplicate", "", &out); code != 201 {
		t.Fatalf("duplicate = %d", code)
	}
	cp := out.Object
	if cp.ID == orig.ID || cp.UID == "orig-1@test" || cp.Href == "orig-1.ics" || cp.Collection != personal.ID || cp.ETag == orig.ETag {
		t.Errorf("copy = %+v", cp)
	}
	text := w.storedText(cp.ID)
	for _, want := range []string{"X-APPLE-TRAVEL-ADVISORY-BEHAVIOR:AUTOMATIC", "X-HARBOUR-FOR:" + w.ids["tim"], "X-HARBOUR-CAR:1", "BEGIN:VALARM", "TRIGGER:-PT15M", "RRULE:FREQ=WEEKLY;COUNT=4", "DTSTART;TZID=Europe/Amsterdam:20261112T160000", "SUMMARY:Swim", "UID:" + cp.UID} {
		if !strings.Contains(text, want) {
			t.Errorf("the copy lost %q:\n%s", want, text)
		}
	}
	for _, gone := range []string{"ATTENDEE", "ORGANIZER", "SEQUENCE", "X-HARBOUR-SOURCE", "RECURRENCE-ID", "Swim late", "orig-1@test"} {
		if strings.Contains(text, gone) {
			t.Errorf("the copy kept %q:\n%s", gone, text)
		}
	}
	if strings.Count(text, "BEGIN:VEVENT") != 1 {
		t.Errorf("the copy has overrides:\n%s", text)
	}
	after, _ := w.store.Collection(context.Background(), personal.ID)
	if after.Modseq <= before.Modseq {
		t.Errorf("modseq %d -> %d", before.Modseq, after.Modseq)
	}
	if again := w.storedText(orig.ID); !strings.Contains(again, "ATTENDEE") || !strings.Contains(again, "Swim late") {
		t.Errorf("the original changed:\n%s", again)
	}
	if inv.calls != 0 {
		t.Errorf("%d invitations were sent for a copy with no guests", inv.calls)
	}
}

func TestDuplicateGoesToTheChosenCalendar(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family")
	orig := w.put(w.collection("jelle", "personal").ID, "orig-2.ics", withEverything)
	var out struct{ Object obj }
	if code := w.call("jelle", "POST", "/api/calendar/objects/"+orig.ID+"/duplicate", `{"collection":"`+family.ID+`"}`, &out); code != 201 || out.Object.Collection != family.ID {
		t.Fatalf("to family = %d %+v", code, out.Object)
	}
	if code, _, _ := w.do("jelle", "POST", "/api/calendar/objects/nope/duplicate", ""); code != 404 {
		t.Errorf("missing = %d", code)
	}
}

func TestDuplicateRefusesAFeedACareEventAndAHandoff(t *testing.T) {
	w := newWorld(t)
	personal := w.collection("jelle", "personal").ID
	res, err := w.store.Put(context.Background(), w.collection("jelle", "work").ID, "work-2.ics", []byte(oneEvent("w2@test", "")), calstore.PutOptions{Via: "connector"})
	if err != nil {
		t.Fatal(err)
	}
	feed := *res.Object
	hand := w.put(personal, "hand.ics", oneEvent("h1@test", "X-HARBOUR-HANDOFF:drop\r\n"))
	care := w.put(personal, "care.ics", oneEvent("c1@test", "X-HARBOUR-CARE-PLAN:p1\r\n"))
	for name, o := range map[string]calstore.Object{"feed": feed, "handoff": hand, "care": care} {
		if code, _, _ := w.do("jelle", "POST", "/api/calendar/objects/"+o.ID+"/duplicate", ""); code != 409 {
			t.Errorf("%s = %d", name, code)
		}
	}
}

// A copy of an event that is already over is answered with its instances, so the panel can move it to the slot where it is pasted.
func TestDuplicateOfAPastEventAnswersItsInstances(t *testing.T) {
	w := newWorld(t)
	past := strings.Replace(strings.Replace(oneEvent("past-1@test", ""), "20261112T070000Z", "20260302T070000Z", 1), "20261112T073000Z", "20260302T073000Z", 1)
	orig := w.put(w.collection("jelle", "personal").ID, "past-1.ics", past)
	var out struct {
		Instances []struct {
			Start string `json:"start"`
		} `json:"instances"`
	}
	if code := w.call("jelle", "POST", "/api/calendar/objects/"+orig.ID+"/duplicate", "", &out); code != 201 {
		t.Fatalf("duplicate = %d", code)
	}
	if len(out.Instances) != 1 || !strings.HasPrefix(out.Instances[0].Start, "2026-03-02") {
		t.Errorf("instances = %+v", out.Instances)
	}
}

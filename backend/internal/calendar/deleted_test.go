// @file deleted_test.go
// @description Handler tests of Recently deleted: a whole delete is listed for the people who could change the event (newest first, with who and through what), an occurrence delete is not; Undo by the event's id and Restore by the copy's id put it back with the same id, UID and text and a new ETag; a second restore is 409 or 404; Delete for good removes it; nobody else sees, restores or forgets a copy (another adult's personal calendar, a kid, a private Family event); restoring never mails the guests.
package calendar_test

import (
	"context"
	"strings"
	"testing"

	"harbour/internal/calstore"
)

type deletedRow struct {
	ID, Object, Collection, Summary, DeletedBy, Via, DeletedAt string
	Repeats                                                    bool
	Guests                                                     int
	Start                                                      map[string]string
}

func (w *world) deleted(who string) []deletedRow {
	w.t.Helper()
	var out struct{ Events []deletedRow }
	if code := w.call(who, "GET", "/api/calendar/deleted", "", &out); code != 200 {
		w.t.Fatalf("deleted as %s: %d", who, code)
	}
	return out.Events
}

func (w *world) deleteWhole(who, id string) {
	w.t.Helper()
	cur := w.object(who, id)
	if code, b, _ := w.do(who, "DELETE", "/api/calendar/events/"+id+"?notify=0", "", "If-Match", cur.ETag); code != 204 {
		w.t.Fatalf("delete %s: %d %s", id, code, b)
	}
}

func TestDeleteWithoutKeepingLeavesNothingInRecentlyDeleted(t *testing.T) {
	w := newWorld(t)
	id := w.footballID()
	cur := w.object("jelle", id)
	if code, b, _ := w.do("jelle", "DELETE", "/api/calendar/events/"+id+"?notify=0&keep=0", "", "If-Match", cur.ETag); code != 204 {
		t.Fatalf("delete: %d %s", code, b)
	}
	if got := w.deleted("jelle"); len(got) != 0 {
		t.Errorf("a delete with keep=0 was kept: %+v", got)
	}
	if code := w.call("jelle", "POST", "/api/calendar/events/"+id+"/restore", "", nil); code != 404 {
		t.Errorf("restore of a copy that was not kept = %d", code)
	}
}

func TestADeletedEventIsListedAndUndone(t *testing.T) {
	w := newWorld(t)
	id := w.footballID()
	// An occurrence is an edit of the series, not a delete.
	if code, _, _ := w.do("jelle", "DELETE", "/api/calendar/events/"+id+"?scope=occurrence&recurrenceId=2026-11-18T16:45:00%2B01:00", ""); code != 204 {
		t.Fatalf("delete occurrence: %d", code)
	}
	if got := w.deleted("jelle"); len(got) != 0 {
		t.Fatalf("an occurrence delete was listed: %+v", got)
	}
	before := w.object("jelle", id)
	text := w.storedText(id)
	w.deleteWhole("jelle", id)

	rows := w.deleted("jelle")
	if len(rows) != 1 {
		t.Fatalf("listed: %+v", rows)
	}
	r := rows[0]
	if r.Object != id || !strings.HasPrefix(r.Summary, "Football") || !r.Repeats || r.DeletedBy != w.ids["jelle"] || r.Via != "app" || r.DeletedAt == "" || r.Start["tzid"] == "" {
		t.Errorf("row = %+v", r)
	}
	if r.Collection != w.collection("", "family").ID {
		t.Errorf("collection = %s", r.Collection)
	}
	// Mila writes the Family calendar too: she sees it. Nina does not.
	if got := w.deleted("mila"); len(got) != 1 {
		t.Errorf("mila: %+v", got)
	}
	if got := w.deleted("nina"); len(got) != 0 {
		t.Errorf("a kid sees the Family's deleted events: %+v", got)
	}
	if code := w.call("nina", "POST", "/api/calendar/events/"+id+"/restore", "", nil); code != 404 {
		t.Errorf("a kid restores: %d", code)
	}

	var out struct{ Object obj }
	if code := w.call("jelle", "POST", "/api/calendar/events/"+id+"/restore", "", &out); code != 200 {
		t.Fatalf("undo: %d", code)
	}
	if out.Object.ID != id || out.Object.UID != before.UID || out.Object.ETag == before.ETag {
		t.Errorf("restored = %+v (was %s %s)", out.Object, before.UID, before.ETag)
	}
	after := w.storedText(id)
	strip := func(s string) string {
		var keep []string
		for _, l := range strings.Split(s, "\r\n") {
			if !strings.HasPrefix(l, "DTSTAMP") && !strings.HasPrefix(l, "LAST-MODIFIED") && !strings.HasPrefix(l, "SEQUENCE") {
				keep = append(keep, l)
			}
		}
		return strings.Join(keep, "\r\n")
	}
	if strip(after) != strip(text) {
		t.Errorf("the text changed beyond its stamps:\n%s\nwas\n%s", after, text)
	}
	if got := w.deleted("jelle"); len(got) != 0 {
		t.Errorf("still listed after the restore: %+v", got)
	}
	if code := w.call("jelle", "POST", "/api/calendar/events/"+id+"/restore", "", nil); code != 404 {
		t.Errorf("undo twice: %d", code)
	}
	if code := w.call("jelle", "POST", "/api/calendar/deleted/"+r.ID+"/restore", "", nil); code != 404 {
		t.Errorf("restore a restored copy: %d", code)
	}
}

func TestRestoreFromTheListAndDeleteForGood(t *testing.T) {
	w := newWorld(t)
	personal := w.collection("jelle", "personal")
	a := w.put(personal.ID, "a.ics", oneEvent("a@test", ""))
	b := w.put(personal.ID, "b.ics", oneEvent("b@test", ""))
	w.deleteWhole("jelle", a.ID)
	w.deleteWhole("jelle", b.ID)
	rows := w.deleted("jelle")
	if len(rows) != 2 || rows[0].Object != b.ID {
		t.Fatalf("newest first: %+v", rows)
	}
	// Mila sees Jelle's personal calendar at most, never writes it: nothing of it is listed or restorable for her.
	if got := w.deleted("mila"); len(got) != 0 {
		t.Errorf("mila sees Jelle's deleted events: %+v", got)
	}
	for _, m := range []string{"POST /api/calendar/deleted/" + rows[0].ID + "/restore", "DELETE /api/calendar/deleted/" + rows[0].ID} {
		parts := strings.SplitN(m, " ", 2)
		if code := w.call("mila", parts[0], parts[1], "", nil); code != 404 {
			t.Errorf("mila %s: %d", m, code)
		}
	}
	// A new event took b's UID back meanwhile: 409, the copy stays.
	w.put(personal.ID, "b2.ics", oneEvent("b@test", ""))
	if code := w.call("jelle", "POST", "/api/calendar/deleted/"+rows[0].ID+"/restore", "", nil); code != 409 {
		t.Errorf("live UID: %d", code)
	}
	var out struct{ Object obj }
	if code := w.call("jelle", "POST", "/api/calendar/deleted/"+rows[1].ID+"/restore", "", &out); code != 200 || out.Object.ID != a.ID || out.Object.Href != "a.ics" {
		t.Errorf("restore a: %d %+v", code, out.Object)
	}
	if code := w.call("jelle", "DELETE", "/api/calendar/deleted/"+rows[0].ID, "", nil); code != 204 {
		t.Errorf("delete for good: %d", code)
	}
	if code := w.call("jelle", "DELETE", "/api/calendar/deleted/"+rows[0].ID, "", nil); code != 404 {
		t.Errorf("delete for good twice: %d", code)
	}
	if got := w.deleted("jelle"); len(got) != 0 {
		t.Errorf("left: %+v", got)
	}
}

func TestAPrivateFamilyEventIsOnlyItsWritersAtEverything(t *testing.T) {
	w := newWorld(t)
	fam := w.collection("", "family")
	o := w.put(fam.ID, "p.ics", oneEvent("p@test", "CLASS:PRIVATE\r\n"))
	if err := w.store.DeleteKeeping(context.Background(), fam.ID, o.Href, "", calstore.Deleter{Person: w.ids["mila"], Via: "dav"}); err != nil {
		t.Fatal(err)
	}
	// Private caps Family at Busy for everyone (the Family calendar has no owner): it cannot be restored from the app.
	for _, who := range []string{"jelle", "mila"} {
		if got := w.deleted(who); len(got) != 0 {
			t.Errorf("%s sees a private event's copy: %+v", who, got)
		}
	}
}

func TestRestoringAnEventWithGuestsSendsNothing(t *testing.T) {
	w := newWorld(t)
	inv := &countingInviter{}
	w.svc.SetInviter(inv)
	personal := w.collection("jelle", "personal")
	o := w.put(personal.ID, "g.ics", oneEvent("g@test", "ORGANIZER:mailto:jelle@example.org\r\nATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:wil@example.org\r\n"))
	cur := w.object("jelle", o.ID)
	if code, _, _ := w.do("jelle", "DELETE", "/api/calendar/events/"+o.ID, "", "If-Match", cur.ETag); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	sent := inv.calls
	rows := w.deleted("jelle")
	if len(rows) != 1 || rows[0].Guests != 1 {
		t.Fatalf("rows: %+v", rows)
	}
	if code := w.call("jelle", "POST", "/api/calendar/events/"+o.ID+"/restore", "", nil); code != 200 {
		t.Fatalf("undo: %d", code)
	}
	if inv.calls != sent {
		t.Errorf("a restore mailed the guests (%d, was %d)", inv.calls, sent)
	}
}

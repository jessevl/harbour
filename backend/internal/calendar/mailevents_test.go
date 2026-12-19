// @file mailevents_test.go
// @description The events of a thread's mails (mail.md, `events`): found by their X-HARBOUR-SOURCE in either form, by start, following every write (create, patch, delete), and only those the viewer sees at Everything: a private event in Jelle's own calendar is listed for Jelle and left out for Mila, who sees it as busy.
package calendar_test

import (
	"testing"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/visibility"
)

func (w *world) mailEvents(who string, ids ...string) []calendar.MailEventJSON {
	w.t.Helper()
	u, err := w.srv.App.FindRecordById("users", w.ids[who])
	if err != nil {
		w.t.Fatal(err)
	}
	evs, err := w.svc.EventsFromMessages(t0(), visibility.ViewerOf(u), ids)
	if err != nil {
		w.t.Fatal(err)
	}
	return evs
}

func TestEventsFromMessagesFollowWritesAndVisibility(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family").ID
	var made struct{ Object obj }
	body := `{"collection": "` + family + `", "event": {"summary": "Parents' evening", "start": {"dateTime": "2026-11-24T19:00:00"}, "source": "<letter@berkhof.example>"}}`
	if code := w.call("jelle", "POST", "/api/calendar/events", body, &made); code != 201 {
		t.Fatalf("create: %d", code)
	}
	private := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:dentist-1\r\nDTSTAMP:20261101T100000Z\r\n" +
		"DTSTART;VALUE=DATE:20261112\r\nSUMMARY:Dentist\r\nCLASS:PRIVATE\r\nX-HARBOUR-SOURCE:dentist@praktijk.example\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if _, err := w.store.Put(t0(), w.collection("jelle", "personal").ID, "dentist-1.ics", []byte(private), calstore.PutOptions{Via: "dav"}); err != nil {
		t.Fatal(err)
	}
	ids := []string{"letter@berkhof.example", "<dentist@praktijk.example>", "<other@x>"}

	jelle := w.mailEvents("jelle", ids...)
	if len(jelle) != 2 || jelle[0].Title != "Dentist" || !jelle[0].AllDay || jelle[0].Start[:10] != "2026-11-12" {
		t.Fatalf("Jelle: %+v, want Dentist (all day) then Parents' evening", jelle)
	}
	if p := jelle[1]; p.Object != made.Object.ID || p.Collection != family || p.Title != "Parents' evening" || p.Start != "2026-11-24T19:00:00+01:00" || p.AllDay {
		t.Errorf("Jelle's Parents' evening: %+v", p)
	}
	mila := w.mailEvents("mila", ids...)
	if len(mila) != 1 || mila[0].Title != "Parents' evening" {
		t.Errorf("Mila: %+v, want only Parents' evening (the dentist is private to her)", mila)
	}

	// A patch is a write: the answer follows the text.
	patch := `{"changes": {"summary": {"from": "Parents' evening", "to": "Parents' evening (Nina)"}}}`
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+made.Object.ID, patch, nil); code != 200 {
		t.Fatalf("patch: %d", code)
	}
	if got := w.mailEvents("mila", ids...); len(got) != 1 || got[0].Title != "Parents' evening (Nina)" {
		t.Errorf("after the patch: %+v", got)
	}
	cur := w.object("jelle", made.Object.ID)
	if code, _, _ := w.do("jelle", "DELETE", "/api/calendar/events/"+made.Object.ID, "", "If-Match", cur.ETag); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if got := w.mailEvents("mila", ids...); len(got) != 0 {
		t.Errorf("after the delete: %+v", got)
	}
	if got := w.mailEvents("jelle"); got == nil || len(got) != 0 {
		t.Errorf("no messages: %#v, want an empty list", got)
	}
}

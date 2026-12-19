// @file ics_findings_test.go
// @description End to end against the seed: the school-year letter carries a plain calendar file and gives one `ics` finding with the events not yet over; nothing is created until a person picks; a pick is stored as the file wrote it (unknown property, alarm, METHOD left out, source set) in Family or the calendar asked for; an event already stored under the UID is updated and not doubled; Undo takes back what the accept created.
// Used by: go test. The fake household, calendars and mailboxes are the seed's.
package mail_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"harbour/internal/calstore"
)

const (
	parentsUID   = "parents-evening-2026@rozenhoek.example"
	christmasUID = "christmas-break-2026@rozenhoek.example"
)

func icsFindingOf(e *e2e) jm {
	e.t.Helper()
	thread := e.threadOf("School year 2026-2027: holidays and evenings")
	f := kindOf(e.findings(thread, 1), "ics")
	if f == nil {
		e.t.Fatal("no ics finding")
	}
	return f
}

func objectsByUID(t *testing.T, e *e2e, uid string) []calstore.Object {
	t.Helper()
	objs, err := calstore.New(e.srv.App).ObjectsByUID(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	return objs
}

func TestIcsLetterOffersItsEventsAndCreatesNothing(t *testing.T) {
	e := newE2E(t)
	f := icsFindingOf(e)
	if f["state"] != "offered" || f["evidence"] != "" {
		t.Errorf("state %v evidence %v", f["state"], f["evidence"])
	}
	ics, _ := f["ics"].(jm)
	if ics["name"] != "School year 2026-2027" {
		t.Errorf("name = %v", ics["name"])
	}
	var uids []string
	for _, ev := range ics["events"].([]any) {
		uids = append(uids, ev.(jm)["uid"].(string))
	}
	if got := strings.Join(uids, ","); got != parentsUID+","+christmasUID+",spring-break-2027@rozenhoek.example" {
		t.Errorf("events = %s (autumn break is over and not offered)", got)
	}
	for _, uid := range uids {
		if n := len(objectsByUID(t, e, uid)); n != 0 {
			t.Errorf("%s: %d objects before anyone acted", uid, n)
		}
	}
}

func TestIcsAcceptStoresThePickAsTheFileWroteIt(t *testing.T) {
	e := newE2E(t)
	f := icsFindingOf(e)
	path := "/api/mail/findings/" + f["id"].(string) + "/accept"
	for _, body := range []string{`{}`, `{"picks":[]}`, `{"picks":["autumn-break-2026@rozenhoek.example"]}`, `{"picks":["nothing"]}`} {
		if code, out := e.call("POST", path, body); code != http.StatusBadRequest {
			t.Errorf("accept %s = %d %v, want 400", body, code, out)
		}
	}
	acc := e.must("POST", path, `{"picks":["`+parentsUID+`","`+christmasUID+`"]}`)
	if acc["state"] != "accepted" || len(objectsOf(acc)) != 2 {
		t.Fatalf("accepted = %v", acc)
	}
	if n := len(objectsByUID(t, e, "spring-break-2027@rozenhoek.example")); n != 0 {
		t.Errorf("an event nobody picked was stored (%d)", n)
	}
	objs := objectsByUID(t, e, parentsUID)
	if len(objs) != 1 {
		t.Fatalf("parents' evening objects = %d", len(objs))
	}
	text := string(objs[0].Data)
	for _, want := range []string{"X-SCHOOL-CODE:PE1", "BEGIN:VALARM", "TRIGGER:-PT1H", `LOCATION:De Rozenhoek\, hall`, "DTSTART;TZID=Europe/Amsterdam:20261124T193000", "X-HARBOUR-SOURCE:school-year-2026@rozenhoek.example", "X-WR-CALNAME:School year 2026-2027"} {
		if !strings.Contains(text, want) {
			t.Errorf("stored text lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "METHOD") || strings.Contains(text, christmasUID) {
		t.Errorf("stored text has METHOD or another event:\n%s", text)
	}
	if objs[0].Href != parentsUID+".ics" {
		t.Errorf("href = %s", objs[0].Href)
	}

	// Undo removes what was created.
	e.must("POST", "/api/mail/findings/"+f["id"].(string)+"/undo", "")
	if n := len(objectsByUID(t, e, parentsUID)); n != 0 {
		t.Errorf("after undo %d objects", n)
	}
}

func TestIcsEventAlreadyStoredIsUpdatedNotDoubled(t *testing.T) {
	e := newE2E(t)
	f := icsFindingOf(e)
	store := calstore.New(e.srv.App)
	fam, err := store.CollectionBySlug(context.Background(), "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	old := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Other//EN\r\nBEGIN:VEVENT\r\nUID:" + parentsUID + "\r\nDTSTAMP:20260901T080000Z\r\nDTSTART;TZID=Europe/Amsterdam:20261124T180000\r\nDTEND;TZID=Europe/Amsterdam:20261124T190000\r\nSUMMARY:Parents evening (old)\r\nX-HARBOUR-FOR:nina\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if _, err := store.Put(context.Background(), fam.ID, parentsUID+".ics", []byte(old), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	acc := e.must("POST", "/api/mail/findings/"+f["id"].(string)+"/accept", `{"picks":["`+parentsUID+`"]}`)
	if o := objectsOf(acc); len(o) != 1 || o[0]["created"] == true {
		t.Errorf("objects = %v, want the stored one, not created", o)
	}
	objs := objectsByUID(t, e, parentsUID)
	if len(objs) != 1 {
		t.Fatalf("%d objects with the UID, want 1", len(objs))
	}
	text := string(objs[0].Data)
	if !strings.Contains(text, "SUMMARY:Parents' evening") || !strings.Contains(text, "DTSTART;TZID=Europe/Amsterdam:20261124T193000") || !strings.Contains(text, "X-SCHOOL-CODE:PE1") {
		t.Errorf("not updated to the file's text:\n%s", text)
	}
	if !strings.Contains(text, "X-HARBOUR-FOR:nina") {
		t.Errorf("the household's own property was lost:\n%s", text)
	}
}

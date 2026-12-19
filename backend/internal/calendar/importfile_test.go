// @file importfile_test.go
// @description Importing a calendar file: the preview splits the events not yet over from the past ones and marks those already stored; an import stores each pick as the file wrote it (its time zone, its override, no X-HARBOUR-* line from the file) into the person's own calendar or, for an adult, the Family calendar, updates an event already stored under its UID, and Undo deletes what it made unless it changed since. Files that are not calendars, answers to invitations and picks that are not in the file are refused.
package calendar_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"strings"
	"testing"
)

const clubFile = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Club//Season//EN\r\nX-WR-CALNAME:VV Parkland\r\nMETHOD:PUBLISH\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:Europe/Amsterdam\r\nBEGIN:STANDARD\r\nDTSTART:19701025T030000\r\nTZOFFSETFROM:+0200\r\nTZOFFSETTO:+0100\r\nRRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU\r\nEND:STANDARD\r\nBEGIN:DAYLIGHT\r\nDTSTART:19700329T020000\r\nTZOFFSETFROM:+0100\r\nTZOFFSETTO:+0200\r\nRRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU\r\nEND:DAYLIGHT\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:America/New_York\r\nBEGIN:STANDARD\r\nDTSTART:19701101T020000\r\nTZOFFSETFROM:-0400\r\nTZOFFSETTO:-0500\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\nUID:training@club.example\r\nDTSTAMP:20260801T000000Z\r\nDTSTART;TZID=Europe/Amsterdam:20261111T164500\r\nDTEND;TZID=Europe/Amsterdam:20261111T181500\r\nRRULE:FREQ=WEEKLY;BYDAY=WE;COUNT=10\r\nSUMMARY:Training\r\nLOCATION:Sportpark\r\nX-HARBOUR-FOR:someone\r\nX-CLUB-TEAM:JO11-2\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:training@club.example\r\nDTSTAMP:20260801T000000Z\r\nRECURRENCE-ID;TZID=Europe/Amsterdam:20261118T164500\r\nDTSTART;TZID=Europe/Amsterdam:20261118T170000\r\nDTEND;TZID=Europe/Amsterdam:20261118T183000\r\nSUMMARY:Training (late)\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:match@club.example\r\nDTSTAMP:20260801T000000Z\r\nDTSTART;VALUE=DATE:20261121\r\nDTEND;VALUE=DATE:20261122\r\nSUMMARY:Tournament\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:kickoff@club.example\r\nDTSTAMP:20260801T000000Z\r\nDTSTART:20260901T170000Z\r\nDTEND:20260901T190000Z\r\nSUMMARY:Season kick-off\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:gone@club.example\r\nDTSTAMP:20260801T000000Z\r\nDTSTART:20261201T170000Z\r\nSTATUS:CANCELLED\r\nSUMMARY:Cancelled\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func multipartBody(t *testing.T, fields map[string]string, file string) (string, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if file != "" {
		fw, err := mw.CreateFormFile("file", "season.ics")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte(file))
	}
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	_ = mw.Close()
	return buf.String(), mw.FormDataContentType()
}

type previewAnswer struct {
	Name   string
	Events []struct {
		UID, Summary string
		Start        struct{ Date, DateTime, TZID string }
		AllDay       bool
		RRule        *string
		Known        bool
	}
	Past        []struct{ UID string }
	LeftOut     int
	PastLeftOut int
}

type importAnswer struct {
	Objects []struct {
		ID, ETag, Collection string
		Created              bool
	}
	Added, Updated int
}

func (w *world) upload(who, url, file string, fields map[string]string, out any) int {
	w.t.Helper()
	body, ct := multipartBody(w.t.(*testing.T), fields, file)
	return w.call(who, "POST", url, body, out, "Content-Type", ct)
}

func TestImportPreview(t *testing.T) {
	w := newWorld(t)
	var p previewAnswer
	if code := w.upload("jelle", "/api/calendar/import/preview", clubFile, nil, &p); code != 200 {
		t.Fatalf("preview: %d", code)
	}
	if p.Name != "VV Parkland" || len(p.Events) != 2 || len(p.Past) != 1 || p.LeftOut != 0 {
		t.Fatalf("preview: %+v", p)
	}
	if p.Events[0].UID != "training@club.example" || p.Events[0].Start.DateTime != "2026-11-11T16:45:00" || p.Events[0].RRule == nil || p.Events[0].Known {
		t.Errorf("first event: %+v", p.Events[0])
	}
	if p.Events[1].Start.Date != "2026-11-21" || !p.Events[1].AllDay {
		t.Errorf("second event: %+v", p.Events[1])
	}
	if p.Past[0].UID != "kickoff@club.example" {
		t.Errorf("past: %+v", p.Past)
	}

	for _, bad := range []struct{ name, file string }{
		{"not a calendar", "hello"},
		{"a vCard", "BEGIN:VCARD\r\nVERSION:4.0\r\nFN:X\r\nEND:VCARD\r\n"},
		{"a reply", strings.Replace(clubFile, "METHOD:PUBLISH", "METHOD:REPLY", 1)},
	} {
		if code := w.upload("jelle", "/api/calendar/import/preview", bad.file, nil, nil); code != 422 {
			t.Errorf("%s: %d, want 422", bad.name, code)
		}
	}
	if code := w.upload("jelle", "/api/calendar/import/preview", "", nil, nil); code != 400 {
		t.Errorf("no file: %d", code)
	}
}

func TestImportStoresTheFileAndUndoes(t *testing.T) {
	w := newWorld(t)
	personal := w.collection("jelle", "personal")
	family := w.collection("", "family")
	picks := `["training@club.example","match@club.example"]`

	var res importAnswer
	if code := w.upload("jelle", "/api/calendar/import", clubFile, map[string]string{"calendar": personal.ID, "picks": picks}, &res); code != 200 {
		t.Fatalf("import: %d", code)
	}
	if res.Added != 2 || res.Updated != 0 || len(res.Objects) != 2 || !res.Objects[0].Created {
		t.Fatalf("import: %+v", res)
	}
	obj, err := w.store.Object(t0(), personal.ID, "training@club.example.ics")
	if err != nil {
		t.Fatal(err)
	}
	text := string(obj.Data)
	for _, want := range []string{"TZID:Europe/Amsterdam", "DTSTART;TZID=Europe/Amsterdam:20261111T164500", "RECURRENCE-ID;TZID=Europe/Amsterdam:20261118T164500", "X-CLUB-TEAM:JO11-2", "SUMMARY:Training (late)"} {
		if !strings.Contains(text, want) {
			t.Errorf("stored text lacks %q:\n%s", want, text)
		}
	}
	for _, not := range []string{"METHOD", "X-HARBOUR-FOR", "America/New_York", "match@club.example"} {
		if strings.Contains(text, not) {
			t.Errorf("stored text has %q:\n%s", not, text)
		}
	}

	// The preview now knows them, and a second import updates instead of doubling.
	var p previewAnswer
	w.upload("jelle", "/api/calendar/import/preview", clubFile, nil, &p)
	if !p.Events[0].Known || !p.Events[1].Known {
		t.Errorf("known: %+v", p.Events)
	}
	var again importAnswer
	if code := w.upload("jelle", "/api/calendar/import", strings.Replace(clubFile, "SUMMARY:Tournament", "SUMMARY:Tournament (moved)", 1), map[string]string{"calendar": family.ID, "picks": `["match@club.example"]`}, &again); code != 200 {
		t.Fatalf("second import: %d", code)
	}
	if again.Added != 0 || again.Updated != 1 || again.Objects[0].Collection != personal.ID {
		t.Errorf("second import: %+v", again)
	}

	// Undo refuses once an event changed (the tournament was updated since the first import), and deletes nothing.
	undo := func(objs any) int {
		b, _ := json.Marshal(map[string]any{"objects": objs})
		return w.call("jelle", "POST", "/api/calendar/import/undo", string(b), nil)
	}
	first := []map[string]string{{"id": res.Objects[0].ID, "etag": res.Objects[0].ETag}, {"id": res.Objects[1].ID, "etag": res.Objects[1].ETag}}
	if code := undo(first); code != 409 {
		t.Errorf("undo after a change: %d, want 409", code)
	}
	if _, err := w.store.Object(t0(), personal.ID, "training@club.example.ics"); err != nil {
		t.Errorf("a refused undo deleted the training: %v", err)
	}
	if code := undo(first[:1]); code != 204 {
		t.Errorf("undo: %d, want 204", code)
	}
	if _, err := w.store.Object(t0(), personal.ID, "training@club.example.ics"); err == nil {
		t.Error("undo left the training")
	}
}

func TestImportRefusals(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family")
	mila := w.collection("mila", "personal")
	nina := w.collection("nina", "personal")
	pick := map[string]string{"calendar": family.ID, "picks": `["training@club.example"]`}
	if code := w.upload("nina", "/api/calendar/import", clubFile, pick, nil); code != 403 {
		t.Errorf("a kid into Family: %d, want 403", code)
	}
	if code := w.upload("nina", "/api/calendar/import", clubFile, map[string]string{"calendar": nina.ID, "picks": `["training@club.example"]`}, nil); code != 200 {
		t.Errorf("a kid into her own: %d, want 200", code)
	}
	if code := w.upload("jelle", "/api/calendar/import", clubFile, map[string]string{"calendar": mila.ID, "picks": `["match@club.example"]`}, nil); code != 403 && code != 404 {
		t.Errorf("into Mila's calendar: %d", code)
	}
	for name, picks := range map[string]string{"not in the file": `["nope"]`, "cancelled": `["gone@club.example"]`, "none": `[]`, "not JSON": `x`} {
		if code := w.upload("jelle", "/api/calendar/import", clubFile, map[string]string{"calendar": family.ID, "picks": picks}, nil); code != 400 {
			t.Errorf("%s: %d, want 400", name, code)
		}
	}
}

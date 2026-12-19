// @file homeversion_test.go
// @description The home page's version comes from its inputs (homeversion.go): it holds still while nothing is written and within a minute, and it moves with a dinner, an event, a person and the minute; the 304 and the 200 carry the same version.
// Used by: go test.
package family_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
)

func TestHomeVersionMovesWithItsInputs(t *testing.T) {
	w := newWorld(t)
	const url = "/api/home?date=2026-11-09"
	etag := func() string {
		t.Helper()
		code, body, h := w.do("jelle", "GET", url, "")
		if code != 200 {
			t.Fatalf("home: %d", code)
		}
		var out struct{ Version string }
		if err := json.Unmarshal(body, &out); err != nil || h.Get("ETag") != `"`+out.Version+`"` {
			t.Fatalf("ETag %q, body version %q (%v)", h.Get("ETag"), out.Version, err)
		}
		return h.Get("ETag")
	}
	e0 := etag()
	if e1 := etag(); e1 != e0 {
		t.Fatalf("nothing was written: %s then %s", e0, e1)
	}
	if code, body, _ := w.do("jelle", "GET", url, "", "If-None-Match", e0); code != 304 || len(body) != 0 {
		t.Fatalf("304: %d %q", code, body)
	}

	prev := e0
	moved := func(what string) {
		t.Helper()
		e := etag()
		if e == prev {
			t.Errorf("%s left the home page's ETag as it was", what)
		}
		prev = e
	}
	w.saveMeal("mila", "PATCH", "/api/collections/meals/records/"+w.mealID("2026-11-09"), `{"dish": "Stew"}`)
	moved("a dinner")

	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:home-1\r\nDTSTAMP:20261101T000000Z\r\nDTSTART:20261109T150000Z\r\nDTEND:20261109T160000Z\r\nSUMMARY:Dentist\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if _, err := w.store.Put(context.Background(), w.collectionID("", "family"), "dentist.ics", []byte(ics), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	moved("an event")

	rec, err := w.srv.App.FindRecordById("users", w.ids["nina"])
	if err != nil {
		t.Fatal(err)
	}
	rec.Set("name", "Nina B.")
	if err := w.srv.App.Save(rec); err != nil {
		t.Fatal(err)
	}
	moved("a person")

	// The page says where each person is to the minute, so a later minute is a new version.
	calendar.Now = func() time.Time { return time.Date(2026, 11, 9, 7, 43, 0, 0, time.FixedZone("CET", 3600)) }
	moved("the minute")
}

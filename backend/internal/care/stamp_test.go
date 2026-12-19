// @file stamp_test.go
// @description Tests of the cheap versions (stamp.go): they hold still when nothing is written, and every kind of write that can change the Care calendar or the Care week moves them: a rule, a place, a closure, an override, a handoff, a check-in, the settings, a person, the Family calendar, the Family book and the day. The week's 304 comes from the stamp and its body is the one the full load built.
package care_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"harbour/internal/calstore"
)

const planICS = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:stamp-test-1\r\nDTSTAMP:20261101T000000Z\r\nDTSTART:20261112T100000Z\r\nDTEND:20261112T110000Z\r\nSUMMARY:Dentist\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestStampMovesWithEveryInput(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	store := calstore.New(w.srv.App)
	p := w.svc.Projection()
	tim, school := w.ids["tim"], w.place("De Rozenhoek")
	place := w.place("De Berkhof")

	read := func() (calVersion, week string) {
		t.Helper()
		v, err := p.Version(ctx, w.ids["jelle"], nil)
		if err != nil {
			t.Fatal(err)
		}
		code, _, h := w.do("jelle", "GET", "/api/care/week?from=2026-11-09", "")
		if code != 200 {
			t.Fatalf("week: %d", code)
		}
		return v, h.Get("ETag")
	}
	v0, e0 := read()
	if v1, e1 := read(); v1 != v0 || e1 != e0 {
		t.Fatalf("nothing was written, yet the versions moved: %s %s, %s %s", v0, v1, e0, e1)
	}
	if code, _, _ := w.do("jelle", "GET", "/api/care/week?from=2026-11-09", "", "If-None-Match", e0); code != 304 {
		t.Fatalf("same stamp: %d, want 304", code)
	}

	famCal, err := store.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	book, err := store.CollectionBySlug(ctx, "", "addressbook", "family-book")
	if err != nil {
		t.Fatal(err)
	}
	var ov struct{ ID string }
	steps := []struct {
		name string
		do   func()
	}{
		{"a rule", func() {
			w.expect(200, "jelle", "PATCH", "/api/care/rules/"+w.rule("pip", 3, "day"), `{"to":"17:30"}`, nil)
		}},
		{"a place", func() {
			w.expect(200, "mila", "PATCH", "/api/care/places/"+place, `{"pickupNote":"the red door"}`, nil)
		}},
		{"a closure", func() {
			w.expect(201, "jelle", "POST", "/api/care/closures", `{"place":"`+school+`","from":"2026-11-20","to":"2026-11-20","label":"Study day","allGroups":true}`, nil)
		}},
		{"an override", func() {
			w.expect(201, "jelle", "POST", "/api/care/overrides", jsonBody(t, obj{"date": "2026-11-20", "child": tim, "reason": "extra", "allowClash": true, "block": obj{"kind": "helper-ours", "people": []string{w.ids["oma"]}, "from": "10:00", "to": "12:00"}}), &ov)
		}},
		{"an override removed", func() { w.expect(204, "jelle", "DELETE", "/api/care/overrides/"+ov.ID, "", nil) }},
		{"a handoff", func() {
			w.expect(201, "jelle", "POST", "/api/care/handoffs", `{"date":"2026-11-12","time":"17:00","kind":"pick","children":["`+tim+`"],"by":"`+w.ids["mila"]+`"}`, nil)
		}},
		{"a check-in", func() {
			w.expect(200, "jelle", "POST", "/api/care/handoffs/done", jsonBody(t, obj{"legs": legsAt(t, w, "2026-11-11", "08:15", "drop")}), nil)
		}},
		{"the settings", func() {
			w.expect(200, "mila", "PUT", "/api/care/settings", `{"day":{"start":"07:30","midday":"12:30","end":"18:30","weekdays":[1,2,3,4,5]},"children":["`+w.ids["nina"]+`"]}`, nil)
		}},
		{"a person", func() {
			rec, err := w.srv.App.FindRecordById("users", w.ids["mila"])
			if err != nil {
				t.Fatal(err)
			}
			rec.Set("name", "Mila B.")
			if err := w.srv.App.Save(rec); err != nil {
				t.Fatal(err)
			}
		}},
		{"the Family calendar", func() {
			if _, err := store.Put(ctx, famCal.ID, "dentist.ics", []byte(planICS), calstore.PutOptions{Via: "api"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"the Family book", func() {
			if _, err := store.Put(ctx, book.ID, "hans.vcf", []byte("BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:5a1d7c10-0000-4000-8000-0000000000a1\r\nFN:Opa Hans\r\nN:Hans;Opa;;;\r\nEMAIL;TYPE=home:hans@example.org\r\nEND:VCARD\r\n"), calstore.PutOptions{Via: "api"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"the day", func() { w.now = w.now.Add(24 * time.Hour) }},
	}
	prevV, prevE := v0, e0
	for _, s := range steps {
		s.do()
		v, e := read()
		if v == prevV {
			t.Errorf("%s left the Care calendar's version as it was", s.name)
		}
		if e == prevE {
			t.Errorf("%s left the Care week's ETag as it was", s.name)
		}
		prevV, prevE = v, e
	}
}

// The ETag of a 304 and the version in the 200's body are the same string, and the body is what the engine builds.
func TestWeekVersionIsTheETag(t *testing.T) {
	w := newWorld(t)
	code, body, h := w.do("jelle", "GET", "/api/care/week?from=2026-11-09", "")
	var wk struct{ Version string }
	if err := json.Unmarshal(body, &wk); err != nil || code != 200 {
		t.Fatal(code, err)
	}
	if h.Get("ETag") != `"`+wk.Version+`"` {
		t.Errorf("ETag %s, body version %s", h.Get("ETag"), wk.Version)
	}
	if code, b, h2 := w.do("jelle", "GET", "/api/care/week?from=2026-11-09", "", "If-None-Match", h.Get("ETag")); code != 304 || len(b) != 0 || h2.Get("ETag") != h.Get("ETag") || h2.Get("Cache-Control") != "private, no-cache" {
		t.Errorf("304: %d, %d bytes, %v", code, len(b), h2)
	}
	// Another viewer, another week, another version.
	_, _, hm := w.do("mila", "GET", "/api/care/week?from=2026-11-09", "")
	_, _, hn := w.do("jelle", "GET", "/api/care/week?from=2026-11-16", "")
	if hm.Get("ETag") == h.Get("ETag") || hn.Get("ETag") == h.Get("ETag") {
		t.Error("two answers share an ETag")
	}
}

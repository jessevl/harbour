// @file origin_test.go
// @description The origin line for every kind of source: a calendar's `origin` (your own, Family, someone else's, a work calendar, a connected provider, the seeded Outlook work feed, Dinners and Birthdays) as each viewer reads it; an event made from a mail ("From a mail from De Berkhof", the thread only for a viewer who reads it, "From a mail" when the cache lost it); an event the care plan wrote (`plan`), and a drop-off nobody does yet (`open`).
package calendar_test

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/visibility"
)

type originColl struct {
	ID, Slug, Owner, Origin, Computed string
}

func (w *world) origins(who string) map[string]string {
	w.t.Helper()
	var cs []originColl
	if code := w.call(who, "GET", "/api/calendar/collections", "", &cs); code != 200 {
		w.t.Fatalf("collections: %d", code)
	}
	out := map[string]string{}
	for _, c := range cs {
		key := c.Slug
		if c.Owner != "" && c.Owner != w.ids[who] {
			key = w.names[c.Owner] + "/" + c.Slug
		}
		out[key] = c.Origin
	}
	return out
}

func TestOriginOfEachCalendar(t *testing.T) {
	w := newWorld(t)
	// Mila keeps a work calendar in Harbour and has a Google calendar connected.
	var made struct{ ID string }
	if code := w.call("mila", "POST", "/api/calendar/collections", `{"name": "Clinic", "hue": "green", "work": true}`, &made); code != 201 {
		t.Fatalf("create Mila's work calendar: %d", code)
	}
	col, err := w.srv.App.FindCollectionByNameOrId("connectors")
	if err != nil {
		t.Fatal(err)
	}
	rec := newRecord(col, map[string]any{"user": w.ids["mila"], "provider": "google", "account": "mila@gmail.example", "label": "Google", "state": "ok"})
	if err := w.srv.App.SaveNoValidate(rec); err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.CreateCollection(t0(), calstore.Collection{Owner: w.ids["mila"], Kind: "calendar", Component: "VEVENT", Slug: "google", Name: "mila@gmail.example", Hue: "red", Source: "google", Connector: rec.Id, Remote: "primary"}); err != nil {
		t.Fatal(err)
	}

	// A feed from a link: one of Mila's own, and one for the family.
	for _, f := range []struct{ owner, slug, name string }{{w.ids["mila"], "club", "Club matches"}, {"", "school", "School closed"}} {
		frec := newRecord(col, map[string]any{"user": w.ids["mila"], "provider": "ics", "account": f.slug + ".example#1", "label": f.name, "state": "ok"})
		if err := w.srv.App.SaveNoValidate(frec); err != nil {
			t.Fatal(err)
		}
		if _, err := w.store.CreateCollection(t0(), calstore.Collection{Owner: f.owner, Kind: "calendar", Component: "VEVENT", Slug: f.slug, Name: f.name, Hue: "green", Source: "ics", Connector: frec.Id, Remote: "feed"}); err != nil {
			t.Fatal(err)
		}
	}

	jelle := w.origins("jelle")
	want := map[string]string{
		"personal":      "Your calendar",
		"family":        "Family calendar",
		"work":          "Outlook (work) · read-only",
		"meals":         "Dinners",
		"birthdays":     "Birthdays from Contacts",
		"Mila/personal": "Mila’s calendar · read-only",
		"Mila/clinic":   "Mila’s work calendar · read-only",
		"Mila/google":   "Mila’s Google · read-only",
		"Mila/club":     "Club matches · from a link · read-only",
		"school":        "School closed · from a link · read-only",
	}
	for key, line := range want {
		if jelle[key] != line {
			t.Errorf("Jelle’s line for %s = %q, want %q (all: %v)", key, jelle[key], line, jelle)
		}
	}
	if !strings.HasPrefix(jelle["Nina/personal"], "Nina’s calendar") {
		t.Errorf("Nina’s calendar for Jelle = %q", jelle["Nina/personal"])
	}

	mila := w.origins("mila")
	for key, line := range map[string]string{"clinic": "Your work calendar", "google": "Google", "Jelle/work": "Jelle’s Outlook (work) · read-only"} {
		if mila[key] != line {
			t.Errorf("Mila’s line for %s = %q, want %q (all: %v)", key, mila[key], line, mila)
		}
	}
}

type originInstance struct {
	Summary string
	Source  *struct{ MessageID, Thread, Label string }
	Plan    *struct{ Children []string }
	Open    bool
}

func (w *world) instancesOn(who, day, next string) []originInstance {
	w.t.Helper()
	var r struct{ Instances []originInstance }
	if code := w.call(who, "GET", "/api/calendar/range?from="+day+"&to="+next, "", &r); code != 200 {
		w.t.Fatalf("range: %d", code)
	}
	return r.Instances
}

func find(in []originInstance, summary string) *originInstance {
	for i := range in {
		if in[i].Summary == summary {
			return &in[i]
		}
	}
	return nil
}

func TestOriginOfAnEventFromMail(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family").ID
	body := `{"collection": "` + family + `", "event": {"summary": "Parents' evening", "start": {"dateTime": "2026-11-24T19:00:00"}, "source": "<letter@berkhof.example>"}}`
	if code := w.call("jelle", "POST", "/api/calendar/events", body, nil); code != 201 {
		t.Fatalf("create: %d", code)
	}
	gone := `{"collection": "` + family + `", "event": {"summary": "Old letter", "start": {"dateTime": "2026-11-24T08:00:00"}, "source": "<gone@berkhof.example>"}}`
	if code := w.call("jelle", "POST", "/api/calendar/events", gone, nil); code != 201 {
		t.Fatalf("create: %d", code)
	}
	// Jelle reads the letter; Mila does not. Neither finds the other message any more.
	w.svc.SetSourceResolver(func(v visibility.Viewer, id string) (string, string) {
		if id != "<letter@berkhof.example>" {
			return "", ""
		}
		if v.User == w.ids["jelle"] {
			return "thr1", "De Berkhof"
		}
		return "", "De Berkhof"
	})
	for who, thread := range map[string]string{"jelle": "thr1", "mila": ""} {
		in := find(w.instancesOn(who, "2026-11-24", "2026-11-25"), "Parents' evening")
		if in == nil || in.Source == nil || in.Source.Label != "From a mail from De Berkhof" || in.Source.Thread != thread {
			t.Errorf("%s sees source %+v, want the line with thread %q", who, in, thread)
		}
	}
	if in := find(w.instancesOn("jelle", "2026-11-24", "2026-11-25"), "Old letter"); in == nil || in.Source == nil || in.Source.Label != "From a mail" || in.Source.Thread != "" {
		t.Errorf("a message gone from the cache: %+v", in)
	}
}

func TestPlanAndOpenOfACarePlanEvent(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family").ID
	// A drop-off as the care plan would write it: marked as a handoff, with nobody yet.
	text := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\nBEGIN:VEVENT\r\nUID:handoff-1\r\nDTSTAMP:20261101T000000Z\r\n" +
		"DTSTART;TZID=Europe/Amsterdam:20261124T082500\r\nDURATION:PT15M\r\nSUMMARY:Drop off Nina at the gate\r\n" + props.PropHandoff + ":DROP\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if _, err := w.store.Put(t0(), family, "handoff-1.ics", []byte(text), calstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	plain := `{"collection": "` + family + `", "event": {"summary": "Bins", "start": {"dateTime": "2026-11-24T07:00:00"}}}`
	if code := w.call("jelle", "POST", "/api/calendar/events", plain, nil); code != 201 {
		t.Fatalf("create: %d", code)
	}
	w.svc.SetPlanResolver(func(c *contentline.Component, _ string) ([]string, []string, bool) {
		if c.Get(props.PropHandoff) == nil {
			return nil, nil, false
		}
		return []string{w.ids["nina"]}, nil, true
	})
	all := w.instancesOn("jelle", "2026-11-24", "2026-11-25")
	drop, bins := find(all, "Drop off Nina at the gate"), find(all, "Bins")
	if drop == nil || !drop.Open || drop.Plan == nil || len(drop.Plan.Children) != 1 || drop.Plan.Children[0] != w.ids["nina"] {
		t.Errorf("the drop-off = %+v, want open and from Nina's plan", drop)
	}
	if bins == nil || bins.Open || bins.Plan != nil {
		t.Errorf("an ordinary event = %+v, want neither open nor from a plan", bins)
	}
	// With a person it is no longer open.
	given := strings.Replace(text, "SUMMARY:Drop off Nina at the gate\r\n", "SUMMARY:Drop off Nina at the gate\r\nX-HARBOUR-FOR:"+w.ids["jelle"]+"\r\n", 1)
	if _, err := w.store.Put(t0(), family, "handoff-1.ics", []byte(given), calstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if drop := find(w.instancesOn("jelle", "2026-11-24", "2026-11-25"), "Drop off Nina at the gate"); drop == nil || drop.Open {
		t.Errorf("a drop-off with a person = %+v, want not open", drop)
	}
}

// A drop-off or pick-up given to a person card of the Family book (a grandparent who holds care) has a person:
// it is not open, and the status line does not count it. A name that is neither a member nor a card (someone who left
// the household, a card since deleted) leaves it open.
func TestAHandoffForAFamilyBookCardIsNotOpen(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family").ID
	book, err := w.store.CollectionBySlug(t0(), "", "addressbook", "family-book")
	if err != nil {
		t.Fatal(err)
	}
	card := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:7A1D2E3F-0000-4000-8000-0000000000AA\r\nFN:Tante Els\r\nEND:VCARD\r\n"
	if _, err := w.store.Put(t0(), book.ID, "rie.vcf", []byte(card), calstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	pickUp := func(for_ string) {
		t.Helper()
		text := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\nBEGIN:VEVENT\r\nUID:handoff-2\r\nDTSTAMP:20261101T000000Z\r\n" +
			"DTSTART;TZID=Europe/Amsterdam:20261124T120000\r\nDURATION:PT15M\r\nSUMMARY:Pick up Pip from the test\r\n" + props.PropHandoff + ":PICK\r\n" +
			"X-HARBOUR-FOR:" + for_ + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		if _, err := w.store.Put(t0(), family, "handoff-2.ics", []byte(text), calstore.PutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	open := func() bool {
		t.Helper()
		in := find(w.instancesOn("jelle", "2026-11-24", "2026-11-25"), "Pick up Pip from the test")
		if in == nil {
			t.Fatal("the pick-up is missing")
		}
		return in.Open
	}
	// The plan names the card by its bare UUID, lower case; the card carries urn:uuid: in upper case.
	pickUp("7a1d2e3f-0000-4000-8000-0000000000aa")
	if open() {
		t.Error("a pick-up for a Family-book card is open, want it to have a person")
	}
	pickUp("gone00000000001")
	if !open() {
		t.Error("a pick-up for someone who is neither a member nor a card is not open")
	}
	pickUp("7a1d2e3f-0000-4000-8000-0000000000aa")
	if err := w.store.Delete(t0(), book.ID, "rie.vcf", ""); err != nil {
		t.Fatal(err)
	}
	if !open() {
		t.Error("a pick-up for a deleted card is not open")
	}
}

func newRecord(col *core.Collection, fields map[string]any) *core.Record {
	rec := core.NewRecord(col)
	for k, v := range fields {
		rec.Set(k, v)
	}
	return rec
}

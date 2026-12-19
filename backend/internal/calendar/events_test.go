// @file events_test.go
// @description Handler tests of the event endpoints: typed entry, per-property merge, a timed event made all-day and back, scopes (occurrence, following with COUNT and with UNTIL, series), term time, deletes, moves and their errors.
package calendar_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

type obj struct {
	ID, UID, ETag, Collection, Href, Level string
	ReadOnly                               bool
	Master                                 map[string]any
	Overrides                              []map[string]any
}

type patchAnswer struct {
	Object    obj
	Conflicts []string
	Previous  *obj
}

func (w *world) footballID() string {
	w.t.Helper()
	for _, o := range w.h3("jelle").Objects {
		if o.Master.Summary == "Football" {
			return o.ID
		}
	}
	w.t.Fatal("no football")
	return ""
}

func (w *world) object(who, id string) obj {
	w.t.Helper()
	var o obj
	if code := w.call(who, "GET", "/api/calendar/objects/"+id, "", &o); code != 200 {
		w.t.Fatalf("object %s: %d", id, code)
	}
	return o
}

func (w *world) storedText(id string) string {
	w.t.Helper()
	o, err := w.store.ObjectByID(t0(), id)
	if err != nil {
		w.t.Fatal(err)
	}
	return strings.ReplaceAll(string(o.Data), "\r\n ", "")
}

func TestTypedEntryCreatesTheWeeklyFootball(t *testing.T) {
	w := newWorld(t)
	body := `{"entry": {"text": "Football Tim every wed 16:45 to 18:15 at VV Parkland", "now": "2026-11-09T08:00:12+01:00"}}`
	var out struct {
		Object    obj
		Instances []struct{ Start, Summary string }
	}
	if code := w.call("jelle", "POST", "/api/calendar/events", body, &out); code != 201 {
		t.Fatalf("create: %d", code)
	}
	m := out.Object.Master
	if out.Object.Collection != w.collection("", "family").ID {
		t.Errorf("collection = %s, want Family", out.Object.Collection)
	}
	if m["rrule"] != "FREQ=WEEKLY;BYDAY=WE" || m["location"] != "VV Parkland" || !strings.HasPrefix(m["summary"].(string), "Football") {
		t.Errorf("master = %v", m)
	}
	if m["place"] != "urn:uuid:5f0b6c1e-0000-4000-8000-00000000a001" {
		t.Errorf("place = %v, want the VV Parkland card", m["place"])
	}
	if len(out.Instances) < 8 {
		t.Errorf("%d instances in the next 62 days", len(out.Instances))
	}
}

func TestTypedEntryInAnotherZoneStoresItsTZID(t *testing.T) {
	w := newWorld(t)
	body := `{"entry": {"text": "Standup Fri 9:00 to 9:30 New York time", "now": "2026-11-09T08:00:12+01:00"}}`
	var out struct {
		Object    obj
		Instances []struct{ Start, Summary string }
	}
	if code := w.call("jelle", "POST", "/api/calendar/events", body, &out); code != 201 {
		t.Fatalf("create: %d", code)
	}
	m := out.Object.Master
	start, _ := m["start"].(map[string]any)
	if start["tzid"] != "America/New_York" || start["dateTime"] != "2026-11-13T09:00:00" || m["summary"] != "Standup" {
		t.Errorf("master = %v", m)
	}
	if len(out.Instances) == 0 {
		t.Fatal("no instance")
	}
	if out.Instances[0].Start != "2026-11-13T15:00:00+01:00" {
		t.Errorf("the grid shows %s, want 15:00 on the household clock", out.Instances[0].Start)
	}
}

func TestTypedEntryTurnsAnAddressIntoAGuest(t *testing.T) {
	w := newWorld(t)
	body := `{"entry": {"text": "Sprint review Wed 11:00 to 12:00 with anna@example.test", "now": "2026-11-09T08:00:12+01:00"}}`
	var out struct{ Object obj }
	if code := w.call("jelle", "POST", "/api/calendar/events", body, &out); code != 201 {
		t.Fatalf("create: %d", code)
	}
	m := out.Object.Master
	if m["summary"] != "Sprint review" || m["location"] != nil {
		t.Errorf("the address leaked into the title or place: %v", m)
	}
	guests, _ := m["attendees"].([]any)
	if len(guests) != 1 || guests[0].(map[string]any)["email"] != "anna@example.test" {
		t.Errorf("attendees = %v", m["attendees"])
	}
}

func TestCreateFromPanelAndErrors(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family").ID
	ok := `{"collection": "` + family + `", "event": {"summary": "Picnic", "start": {"dateTime": "2026-11-21T12:00:00"}}}`
	var out struct{ Object obj }
	if code := w.call("mila", "POST", "/api/calendar/events", ok, &out); code != 201 {
		t.Fatalf("create: %d", code)
	}
	st := out.Object.Master["start"].(map[string]any)
	en := out.Object.Master["end"].(map[string]any)
	if st["tzid"] != "Europe/Amsterdam" || en["dateTime"] != "2026-11-21T13:00:00" {
		t.Errorf("defaults: start %v end %v", st, en)
	}
	ev := func(inner string) string { return `{"collection": "` + family + `", "event": {` + inner + `}}` }
	for name, c := range map[string]struct {
		who, body string
		want      int
	}{
		"end before start": {"mila", ev(`"summary": "x", "start": {"dateTime": "2026-11-21T12:00:00"}, "end": {"dateTime": "2026-11-21T11:00:00"}`), 400},
		"unknown person":   {"mila", ev(`"summary": "x", "start": {"date": "2026-11-21"}, "for": ["nobody0000000000"]`), 400},
		"bad rule":         {"mila", ev(`"summary": "x", "start": {"date": "2026-11-21"}, "rrule": "FREQ=SOMETIMES"`), 400},
		"nothing":          {"mila", `{}`, 400},
		"a kid in Family":  {"nina", ev(`"summary": "x", "start": {"date": "2026-11-21"}`), 403},
		"no collection":    {"mila", `{"event": {"summary": "x", "start": {"date": "2026-11-21"}}}`, 400},
		"unknown calendar": {"mila", `{"collection": "nope00000000000", "event": {"summary": "x", "start": {"date": "2026-11-21"}}}`, 404},
	} {
		var e struct {
			Data struct{ Fields map[string]string }
		}
		code := w.call(c.who, "POST", "/api/calendar/events", c.body, &e)
		if code != c.want {
			t.Errorf("%s: %d, want %d", name, code, c.want)
		}
		if c.want == 400 && name != "nothing" && name != "no collection" && len(e.Data.Fields) == 0 {
			t.Errorf("%s: no data.fields", name)
		}
	}
	// The kid writes to their own calendar.
	ninaPersonal := w.collection("nina", "personal").ID
	if code := w.call("nina", "POST", "/api/calendar/events", `{"collection": "`+ninaPersonal+`", "event": {"summary": "Piano", "start": {"date": "2026-11-21"}}}`, nil); code != 201 {
		t.Errorf("kid in own calendar: %d", code)
	}
}

func TestTermOnlyNeedsATermCalendar(t *testing.T) {
	w := newWorld(t)
	if _, err := w.srv.App.DB().NewQuery("UPDATE household SET settings = '{}'").Execute(); err != nil {
		t.Fatal(err)
	}
	family := w.collection("", "family").ID
	var e struct{ Message string }
	code := w.call("mila", "POST", "/api/calendar/events", `{"collection": "`+family+`", "event": {"summary": "x", "start": {"dateTime": "2026-11-21T12:00:00"}, "rrule": "FREQ=WEEKLY", "termOnly": true}}`, &e)
	if code != 409 || !strings.Contains(e.Message, "school holidays") {
		t.Errorf("post: %d %q", code, e.Message)
	}
	id := w.footballID()
	code = w.call("mila", "PATCH", "/api/calendar/events/"+id, `{"changes": {"termOnly": {"from": false, "to": true}}}`, &e)
	if code != 409 {
		t.Errorf("patch: %d", code)
	}
}

func TestPerPropertyMerge(t *testing.T) {
	w := newWorld(t)
	id := w.footballID()
	// Jelle changes the title while Mila adds a description: both are kept.
	jelle := `{"scope": "series", "changes": {"summary": {"from": "Football", "to": "Football training"}}}`
	mila := `{"scope": "series", "changes": {"description": {"from": "", "to": "Bring boots"}}}`
	var a patchAnswer
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, jelle, &a); code != 200 || len(a.Conflicts) != 0 {
		t.Fatalf("jelle: %d %v", code, a.Conflicts)
	}
	if code := w.call("mila", "PATCH", "/api/calendar/events/"+id, mila, &a); code != 200 || len(a.Conflicts) != 0 {
		t.Fatalf("mila: %d %v", code, a.Conflicts)
	}
	o := w.object("jelle", id)
	if o.Master["summary"] != "Football training" || o.Master["description"] != "Bring boots" {
		t.Errorf("master = %v", o.Master)
	}
	// The same field: the last writer wins and the field is a conflict.
	w.call("jelle", "PATCH", "/api/calendar/events/"+id, `{"changes": {"summary": {"from": "Football training", "to": "Soccer"}}}`, &a)
	w.call("mila", "PATCH", "/api/calendar/events/"+id, `{"changes": {"summary": {"from": "Football training", "to": "Footy"}}}`, &a)
	if len(a.Conflicts) != 1 || a.Conflicts[0] != "summary" || a.Object.Master["summary"] != "Footy" {
		t.Errorf("race: conflicts %v summary %v", a.Conflicts, a.Object.Master["summary"])
	}
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, `{"changes": {"nope": {"from": 1, "to": 2}}}`, nil); code != 400 {
		t.Errorf("unknown field: %d", code)
	}
	if code := w.call("jelle", "PATCH", "/api/calendar/events/unknown00000000", `{"changes": {}}`, nil); code != 404 {
		t.Errorf("unknown event: %d", code)
	}
	if code := w.call("nina", "PATCH", "/api/calendar/events/"+id, `{"changes": {"summary": {"from": "x", "to": "y"}}}`, nil); code != 403 {
		t.Errorf("a kid changing a Family event: %d", code)
	}
}

func TestScopes(t *testing.T) {
	w := newWorld(t)
	id := w.footballID()

	// occurrence: a new title for one week makes an override.
	rid := "2026-11-25T16:45:00+01:00"
	var a patchAnswer
	body := `{"scope": "occurrence", "recurrenceId": "` + rid + `", "changes": {"summary": {"from": "Football", "to": "Football indoors"}}}`
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, body, &a); code != 200 {
		t.Fatalf("occurrence: %d", code)
	}
	found := false
	for _, ov := range a.Object.Overrides {
		found = found || ov["recurrenceId"] == rid
	}
	if !found {
		t.Errorf("no override for %s in %v", rid, a.Object.Overrides)
	}
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, `{"scope": "occurrence", "changes": {}}`, nil); code != 400 {
		t.Errorf("occurrence without recurrenceId: %d", code)
	}

	// series: a new time of day re-keys the overrides.
	body = `{"scope": "series", "changes": {"start": {"from": {"dateTime": "2026-11-11T16:45:00", "tzid": "Europe/Amsterdam"}, "to": {"dateTime": "2026-11-11T17:00:00", "tzid": "Europe/Amsterdam"}}}}`
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, body, &a); code != 200 {
		t.Fatalf("series: %d", code)
	}
	keys := map[string]bool{}
	for _, ov := range a.Object.Overrides {
		keys[ov["recurrenceId"].(string)] = true
	}
	if !keys["2026-11-25T17:00:00+01:00"] || !keys["2026-11-18T17:00:00+01:00"] {
		t.Errorf("overrides not re-keyed: %v", keys)
	}

	// following needs If-Match.
	body = `{"scope": "following", "recurrenceId": "2026-11-25T17:00:00+01:00", "changes": {"summary": {"from": "Football", "to": "Winter football"}}}`
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, body, nil); code != 428 {
		t.Errorf("following without If-Match: %d", code)
	}
	var stale struct{ Data struct{ Object obj } }
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, body, &stale, "If-Match", `"stale"`); code != 412 || stale.Data.Object.ID != id {
		t.Errorf("stale If-Match: %d %v", code, stale.Data.Object.ID)
	}
	cur := w.object("jelle", id)
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, body, &a, "If-Match", cur.ETag); code != 200 {
		t.Fatalf("following: %d", code)
	}
	if a.Previous == nil || a.Object.ID == id || a.Object.Master["summary"] != "Winter football" || a.Object.UID == cur.UID {
		t.Fatalf("split: new %v previous %v", a.Object.ID, a.Previous)
	}
	prevRule, _ := a.Previous.Master["rrule"].(string)
	if !strings.Contains(prevRule, "UNTIL=") {
		t.Errorf("the old series should end with UNTIL: %s", prevRule)
	}
	if st := a.Object.Master["start"].(map[string]any)["dateTime"]; st != "2026-11-25T17:00:00" {
		t.Errorf("new series starts %v", st)
	}
	if len(a.Object.Overrides) != 1 || len(a.Previous.Overrides) != 1 {
		t.Errorf("overrides: new %d old %d", len(a.Object.Overrides), len(a.Previous.Overrides))
	}
}

// The panel's repeat change for this and following: the old series stops before the occurrence, the new one starts there
// with the rule that was sent and a UID of its own.
func TestFollowingSplitWithANewRule(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family").ID
	var made struct{ Object obj }
	w.call("jelle", "POST", "/api/calendar/events", `{"collection": "`+family+`", "event": {"summary": "Lessons", "start": {"dateTime": "2027-02-02T10:00:00", "tzid": "Europe/Amsterdam"}, "rrule": "FREQ=WEEKLY;COUNT=6"}}`, &made)
	var a patchAnswer
	body := `{"scope": "following", "recurrenceId": "2027-02-16T10:00:00+01:00", "changes": {"rrule": {"from": "FREQ=WEEKLY;COUNT=6", "to": "FREQ=WEEKLY;INTERVAL=2;COUNT=3"}}}`
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+made.Object.ID, body, &a, "If-Match", made.Object.ETag); code != 200 || len(a.Conflicts) != 0 {
		t.Fatalf("split: %d %v", code, a.Conflicts)
	}
	if a.Previous == nil || a.Previous.Master["rrule"] != "FREQ=WEEKLY;COUNT=2" || a.Object.Master["rrule"] != "FREQ=WEEKLY;INTERVAL=2;COUNT=3" {
		t.Fatalf("rules: %+v / %v", a.Previous, a.Object.Master["rrule"])
	}
	if a.Object.UID == made.Object.UID || a.Previous.UID != made.Object.UID {
		t.Errorf("the old series keeps its UID, the new one has its own: new %s old %s was %s", a.Object.UID, a.Previous.UID, made.Object.UID)
	}
	if st := a.Object.Master["start"].(map[string]any)["dateTime"]; st != "2027-02-16T10:00:00" {
		t.Errorf("new series starts %v", st)
	}
}

func TestFollowingSplitWithCount(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family").ID
	var made struct{ Object obj }
	w.call("jelle", "POST", "/api/calendar/events", `{"collection": "`+family+`", "event": {"summary": "Lessons", "start": {"dateTime": "2027-02-02T10:00:00", "tzid": "Europe/Amsterdam"}, "rrule": "FREQ=WEEKLY;COUNT=6"}}`, &made)
	var a patchAnswer
	body := `{"scope": "following", "recurrenceId": "2027-02-16T10:00:00+01:00", "changes": {"summary": {"from": "Lessons", "to": "Advanced lessons"}}}`
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+made.Object.ID, body, &a, "If-Match", made.Object.ETag); code != 200 {
		t.Fatalf("split: %d", code)
	}
	if a.Previous.Master["rrule"] != "FREQ=WEEKLY;COUNT=2" || a.Object.Master["rrule"] != "FREQ=WEEKLY;COUNT=4" {
		t.Errorf("rules: old %v new %v", a.Previous.Master["rrule"], a.Object.Master["rrule"])
	}
	// Deleting from an instance on cuts the rule.
	cur := w.object("jelle", a.Object.ID)
	if code, _, _ := w.do("jelle", "DELETE", "/api/calendar/events/"+a.Object.ID+"?scope=following&recurrenceId=2027-03-02T10:00:00%2B01:00", "", "If-Match", cur.ETag); code != 204 {
		t.Errorf("delete following: %d", code)
	}
	if o := w.object("jelle", a.Object.ID); o.Master["rrule"] != "FREQ=WEEKLY;COUNT=2" {
		t.Errorf("after delete following: %v", o.Master["rrule"])
	}
}

func TestDeleteScopes(t *testing.T) {
	w := newWorld(t)
	id := w.footballID()
	if code, _, _ := w.do("jelle", "DELETE", "/api/calendar/events/"+id+"?scope=occurrence&recurrenceId=2026-11-18T16:45:00%2B01:00", ""); code != 204 {
		t.Fatalf("delete occurrence: %d", code)
	}
	o := w.object("jelle", id)
	if len(o.Overrides) != 0 {
		t.Errorf("the override of 18 November should be gone: %v", o.Overrides)
	}
	if ex, _ := o.Master["exdates"].([]any); len(ex) != 1 {
		t.Errorf("exdates = %v", o.Master["exdates"])
	}
	if code, _, _ := w.do("jelle", "DELETE", "/api/calendar/events/"+id, ""); code != 428 {
		t.Errorf("series without If-Match: %d", code)
	}
	if code, _, _ := w.do("jelle", "DELETE", "/api/calendar/events/"+id, "", "If-Match", `"old"`); code != 412 {
		t.Errorf("stale: %d", code)
	}
	cur := w.object("jelle", id)
	if code, _, _ := w.do("jelle", "DELETE", "/api/calendar/events/"+id, "", "If-Match", cur.ETag); code != 204 {
		t.Errorf("series: %d", code)
	}
	if code := w.call("jelle", "GET", "/api/calendar/objects/"+id, "", nil); code != 404 {
		t.Errorf("deleted object: %d", code)
	}
	if code, _, _ := w.do("nina", "DELETE", "/api/calendar/events/"+w.h3("nina").Instances[0].Object, "", "If-Match", "*"); code != 403 && code != 404 {
		t.Errorf("kid deleting: %d", code)
	}
}

func TestMoveToAnotherCalendar(t *testing.T) {
	w := newWorld(t)
	id := w.footballID()
	cur := w.object("jelle", id)
	dest := w.collection("jelle", "personal").ID
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, `{"collection": "`+dest+`", "changes": {}}`, nil); code != 428 {
		t.Errorf("move without If-Match: %d", code)
	}
	var a patchAnswer
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, `{"collection": "`+dest+`", "changes": {}}`, &a, "If-Match", cur.ETag); code != 200 || a.Object.Collection != dest || a.Object.UID != cur.UID {
		t.Errorf("move: %d %v", code, a.Object.Collection)
	}
}

func TestTermTimeExpansionAndRewrite(t *testing.T) {
	w := newWorld(t)
	// The football is term-only: the Christmas break (19 December to 3 January) skips 23 and 30 December.
	var r struct {
		Instances []struct{ Start, Summary string }
	}
	w.call("jelle", "GET", "/api/calendar/range?from=2026-12-14&to=2027-01-11", "", &r)
	var days []string
	for _, in := range r.Instances {
		if in.Summary == "Football" {
			days = append(days, in.Start[:10])
		}
	}
	if got := strings.Join(days, ","); got != "2026-12-16,2027-01-06" {
		t.Errorf("football days = %s", got)
	}
	id := w.footballID()
	text := w.storedText(id)
	if !strings.Contains(text, "X-HARBOUR-AUTO=TERM") || !strings.Contains(text, "20261223T164500") || !strings.Contains(text, "20261230T164500") {
		t.Errorf("no auto EXDATE lines:\n%s", text)
	}
	// A person's own EXDATE is never touched by the rewrite.
	w.call("jelle", "DELETE", "/api/calendar/events/"+id+"?scope=occurrence&recurrenceId=2026-12-02T16:45:00%2B01:00", "", nil)
	// The term calendar gets a closed day, then the job rewrites.
	body := `{"collection": "` + w.collection("", "school-holidays").ID + `", "event": {"summary": "Extra day", "start": {"date": "2026-12-09"}}}`
	if code := w.call("jelle", "POST", "/api/calendar/events", body, nil); code != 201 {
		t.Fatalf("add closed day: %d", code)
	}
	n, err := w.svc.RewriteTermEvents(t0())
	if err != nil || n > 1 {
		t.Fatalf("rewrite: %d %v", n, err)
	}
	text = w.storedText(id)
	if !strings.Contains(text, "20261209T164500") || !strings.Contains(text, "20261202T164500") {
		t.Errorf("after the change:\n%s", text)
	}
	if n, _ := w.svc.RewriteTermEvents(t0()); n != 0 {
		t.Errorf("a second rewrite changed %d objects", n)
	}
}

// A timed event made all-day writes DATE values (a DATE start and the next day's DATE end), and a time coming back
// writes the zone again; nothing else in the stored text changes.
func TestTimedAndAllDayBothWays(t *testing.T) {
	w := newWorld(t)
	id := w.footballID()
	before := w.storedText(id)
	var a patchAnswer
	start, end := w.object("jelle", id).Master["start"].(map[string]any), w.object("jelle", id).Master["end"].(map[string]any)
	day := start["dateTime"].(string)[:10]
	next := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if d, err := time.Parse("2006-01-02", day); err == nil {
		next = d.AddDate(0, 0, 1)
	}
	toDate := fmt.Sprintf(`{"scope": "series", "changes": {"start": {"from": %s, "to": {"date": %q}}, "end": {"from": %s, "to": {"date": %q}}}}`, mustJSON(t, start), day, mustJSON(t, end), next.Format("2006-01-02"))
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, toDate, &a); code != 200 || len(a.Conflicts) != 0 {
		t.Fatalf("to all-day: %d %v", code, a.Conflicts)
	}
	text := w.storedText(id)
	master := strings.Split(text, "BEGIN:VEVENT")[1] // the series' own component; the exceptions follow it
	for _, want := range []string{"DTSTART;VALUE=DATE:" + strings.ReplaceAll(day, "-", ""), "DTEND;VALUE=DATE:" + strings.ReplaceAll(next.Format("2006-01-02"), "-", "")} {
		if !strings.Contains(master, want) {
			t.Errorf("stored text lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(master, "DTSTART;TZID") || strings.Contains(master, "DTEND;TZID") {
		t.Errorf("a DATE value keeps a TZID:\n%s", text)
	}
	// The term-time exceptions are written again as dates and keep their own parameter; everything else, unknown properties included, is as it was.
	// The exceptions of the series are keyed by date now, so they still match its days.
	if strings.Contains(text, "RECURRENCE-ID;TZID") || !strings.Contains(text, "RECURRENCE-ID;VALUE=DATE:") {
		t.Errorf("the overrides keep a timed RECURRENCE-ID under an all-day series:\n%s", text)
	}
	if !strings.Contains(text, "X-HARBOUR-AUTO=TERM") {
		t.Errorf("the automatic exceptions lost their parameter:\n%s", text)
	}
	skip := func(line string) bool {
		for _, p := range []string{"DTSTART", "DTEND", "DTSTAMP", "LAST-MODIFIED", "SEQUENCE", "EXDATE", "RECURRENCE-ID"} {
			if strings.HasPrefix(line, p) {
				return true
			}
		}
		return false
	}
	for _, line := range strings.Split(before, "\r\n") {
		if line != "" && !skip(line) && !strings.Contains(text, line) {
			t.Errorf("line lost on the way to all-day: %q", line)
		}
	}

	// A time comes back in the zone the person's panel gave it.
	toTimed := fmt.Sprintf(`{"scope": "series", "changes": {"start": {"from": {"date": %q}, "to": {"dateTime": "%sT09:30:00", "tzid": "Europe/Amsterdam"}}, "end": {"from": {"date": %q}, "to": {"dateTime": "%sT10:30:00", "tzid": "Europe/Amsterdam"}}}}`, day, day, next.Format("2006-01-02"), day)
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+id, toTimed, &a); code != 200 || len(a.Conflicts) != 0 {
		t.Fatalf("to timed: %d %v", code, a.Conflicts)
	}
	text = w.storedText(id)
	master = strings.Split(text, "BEGIN:VEVENT")[1]
	for _, want := range []string{"DTSTART;TZID=Europe/Amsterdam:" + strings.ReplaceAll(day, "-", "") + "T093000", "DTEND;TZID=Europe/Amsterdam:" + strings.ReplaceAll(day, "-", "") + "T103000"} {
		if !strings.Contains(master, want) {
			t.Errorf("stored text lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(master, "DTSTART;VALUE=DATE") || strings.Contains(master, "DTEND;VALUE=DATE") {
		t.Errorf("a time keeps VALUE=DATE:\n%s", text)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A timed event over several days is in every window it overlaps: a window of its middle day alone, and one that starts
// after it began, so the calendar can draw it on each of its days.
func TestRangeHasAnEventThatStartedBefore(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family").ID
	trip := `{"collection": "` + family + `", "event": {"summary": "Trip to Oma", "start": {"dateTime": "2026-11-20T18:00:00"}, "end": {"dateTime": "2026-11-22T16:00:00"}}}`
	if code := w.call("mila", "POST", "/api/calendar/events", trip, nil); code != 201 {
		t.Fatalf("create: %d", code)
	}
	for _, window := range []string{"from=2026-11-21&to=2026-11-22", "from=2026-11-22&to=2026-11-29", "from=2026-11-16&to=2026-11-23"} {
		var r rangeAnswer
		if code := w.call("mila", "GET", "/api/calendar/range?"+window, "", &r); code != 200 {
			t.Fatalf("%s: %d", window, code)
		}
		found := false
		for _, in := range r.Instances {
			if in.Summary == "Trip to Oma" {
				found = true
				if in.Start != "2026-11-20T18:00:00+01:00" || in.End != "2026-11-22T16:00:00+01:00" {
					t.Errorf("%s: %s to %s", window, in.Start, in.End)
				}
			}
		}
		if !found {
			t.Errorf("%s: the trip is missing", window)
		}
	}
}

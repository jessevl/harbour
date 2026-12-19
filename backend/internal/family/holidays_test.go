// @file holidays_test.go
// @description Tests of the public holidays and the built-in school holidays through Settings › Family space: the country follows the zone until an adult chooses one (or none), the range answer and the computed Public holidays calendar follow it, and a built-in school holidays list as the term calendar skips its weeks for term-only events in the app and as EXDATE lines for phones.
package family_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type holidaySettings struct {
	Country   string
	Countries []struct{ Code, Name string }
	Calendars []struct {
		ID, Name, Until string
		Builtin         bool
	}
	TermCalendar string
}

func (w *world) holidayNames(t *testing.T, who, from, to string) []string {
	t.Helper()
	var r struct {
		Holidays []struct{ Date, Name, Note, Country string }
	}
	if code := w.call(who, "GET", "/api/calendar/range?from="+from+"&to="+to, "", &r); code != 200 {
		t.Fatalf("range as %s: %d", who, code)
	}
	var out []string
	for _, h := range r.Holidays {
		out = append(out, h.Date+" "+h.Name)
	}
	return out
}

func TestCountryFollowsTheZoneUntilChosen(t *testing.T) {
	w := newWorld(t)
	var s holidaySettings
	if code := w.call("mila", "GET", "/api/family/settings", "", &s); code != 200 || s.Country != "NL" || len(s.Countries) != 3 {
		t.Fatalf("settings: %d %+v", code, s)
	}
	if got := strings.Join(w.holidayNames(t, "mila", "2026-12-21", "2027-01-04"), ","); got != "2026-12-25 Eerste Kerstdag,2026-12-26 Tweede Kerstdag,2027-01-01 Nieuwjaarsdag" {
		t.Errorf("Dutch holidays = %s", got)
	}
	// Kids see them.
	if got := w.holidayNames(t, "nina", "2026-12-21", "2027-01-04"); len(got) != 3 {
		t.Errorf("Nina sees %v", got)
	}

	if code := w.call("mila", "PATCH", "/api/family/settings", `{"country": "DE"}`, &s); code != 200 || s.Country != "DE" {
		t.Fatalf("patch DE: %d %+v", code, s)
	}
	if got := strings.Join(w.holidayNames(t, "jelle", "2026-10-01", "2026-10-10"), ","); got != "2026-10-03 Tag der Deutschen Einheit" {
		t.Errorf("German holidays = %s", got)
	}
	if code := w.call("mila", "PATCH", "/api/family/settings", `{"country": ""}`, &s); code != 200 || s.Country != "" {
		t.Fatalf("patch none: %d %+v", code, s)
	}
	if got := w.holidayNames(t, "jelle", "2026-12-21", "2027-01-04"); len(got) != 0 {
		t.Errorf("with no country: %v", got)
	}
	var raw string
	_ = w.srv.App.DB().NewQuery("SELECT settings FROM household").Row(&raw)
	var stored map[string]any
	if err := json.Unmarshal([]byte(raw), &stored); err != nil || stored["country"] != "none" {
		t.Errorf("stored = %s", raw)
	}
	var e struct {
		Data struct{ Fields map[string]string }
	}
	if code := w.call("mila", "PATCH", "/api/family/settings", `{"country": "FR"}`, &e); code != 400 || e.Data.Fields["country"] == "" {
		t.Errorf("unknown country: %d %+v", code, e)
	}
}

func TestPublicHolidaysCalendarForPhones(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	c, err := w.store.CollectionBySlug(ctx, "", "calendar", "public-holidays")
	if err != nil || c.Computed != "holidays" || c.Name != "Public holidays" {
		t.Fatalf("collection: %v %+v", err, c)
	}
	p, ok := w.store.ComputedFor("holidays")
	if !ok {
		t.Fatal("no provider")
	}
	v0, err := p.Version(ctx, w.ids["jelle"], c)
	if err != nil {
		t.Fatal(err)
	}
	objs, err := p.List(ctx, w.ids["jelle"], c)
	if err != nil {
		t.Fatal(err)
	}
	// 2025 to 2028, eleven Dutch days a year.
	if len(objs) != 44 {
		t.Errorf("%d events, want 44", len(objs))
	}
	var friday string
	for _, o := range objs {
		if o.Href == "holiday-nl-2026-goede-vrijdag.ics" {
			friday = string(o.Data)
			if o.UID != "holiday-nl-2026-goede-vrijdag@harbour" {
				t.Errorf("uid %s", o.UID)
			}
		}
	}
	for _, want := range []string{"DTSTART;VALUE=DATE:20260403", "DTEND;VALUE=DATE:20260404", "SUMMARY:Goede Vrijdag", "DESCRIPTION:Not a day off for everyone.", "TRANSP:TRANSPARENT"} {
		if !strings.Contains(friday, want) {
			t.Errorf("Goede Vrijdag lacks %q:\n%s", want, friday)
		}
	}
	w.call("mila", "PATCH", "/api/family/settings", `{"country": "BE"}`, nil)
	v1, _ := p.Version(ctx, w.ids["jelle"], c)
	objs, _ = p.List(ctx, w.ids["jelle"], c)
	if v1 == v0 || len(objs) != 40 || !strings.HasPrefix(objs[0].Href, "holiday-be-") {
		t.Errorf("after Belgium: %s -> %s, %d events", v0, v1, len(objs))
	}
}

func TestBuiltinSchoolHolidaysAsTheTermCalendar(t *testing.T) {
	w := newWorld(t)
	var s holidaySettings
	w.call("mila", "GET", "/api/family/settings", "", &s)
	builtins := 0
	for _, c := range s.Calendars {
		if c.Builtin {
			builtins++
			if !strings.HasPrefix(c.ID, "builtin:school-nl-") || !strings.HasPrefix(c.Name, "School holidays · Netherlands, region ") || c.Until == "" {
				t.Errorf("choice %+v", c)
			}
		}
	}
	if builtins != 3 {
		t.Fatalf("%d built-in choices: %+v", builtins, s.Calendars)
	}

	// A weekly term-only Saturday swim club on the Family calendar.
	family := w.collectionID("", "family")
	var made struct{ Object struct{ ID string } }
	body := `{"collection": "` + family + `", "event": {"summary": "Swim club", "start": {"dateTime": "2026-12-12T10:00:00"}, "end": {"dateTime": "2026-12-12T11:00:00"}, "rrule": "FREQ=WEEKLY", "termOnly": true}}`
	if code := w.call("mila", "POST", "/api/calendar/events", body, &made); code != 201 {
		t.Fatalf("create: %d", code)
	}
	if code := w.call("mila", "PATCH", "/api/family/settings", `{"termCalendar": "builtin:school-nl-midden"}`, &s); code != 200 || s.TermCalendar != "builtin:school-nl-midden" {
		t.Fatalf("patch: %d %+v", code, s)
	}
	var r struct {
		Instances []struct{ Summary, Start string }
	}
	w.call("mila", "GET", "/api/calendar/range?from=2026-12-12&to=2027-01-10", "", &r)
	var days []string
	for _, in := range r.Instances {
		if in.Summary == "Swim club" {
			days = append(days, in.Start[:10])
		}
	}
	// Kerstvakantie 2026-2027 is 19 December to 3 January.
	if got := strings.Join(days, ","); got != "2026-12-12,2027-01-09" {
		t.Errorf("swim club = %s", got)
	}
	if _, err := w.cal.RewriteTermEvents(context.Background()); err != nil {
		t.Fatal(err)
	}
	obj, err := w.store.ObjectByID(context.Background(), made.Object.ID)
	text := strings.ReplaceAll(string(obj.Data), "\r\n ", "") // unfolded
	if err != nil || !strings.Contains(text, "X-HARBOUR-AUTO=TERM") || !strings.Contains(text, "20261219T100000") || !strings.Contains(text, "20261226T100000") {
		t.Errorf("stored object lacks the term EXDATEs: %v\n%s", err, obj.Data)
	}
	// An id that is not one of the lists is refused.
	var e struct {
		Data struct{ Fields map[string]string }
	}
	if code := w.call("mila", "PATCH", "/api/family/settings", `{"termCalendar": "builtin:school-nl-west"}`, &e); code != 400 || e.Data.Fields["termCalendar"] == "" {
		t.Errorf("unknown built-in: %d %+v", code, e)
	}
}

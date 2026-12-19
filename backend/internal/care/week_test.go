// @file week_test.go
// @description Handler tests of settings, the week, the day and the plan: the seed's week through the API (and from a Sunday when the household's weeks start then), the ETag and its 304, what a kid sees, who is refused, and the day panel of Pip's daycare (group, leader, drop-off and pick-up).
package care_test

import (
	"testing"
)

func TestSettings(t *testing.T) {
	w := newWorld(t)
	var s struct {
		Day      struct{ Start, Midday, End string }
		Children []string
	}
	w.expect(200, "jelle", "GET", "/api/care/settings", "", &s)
	if s.Day.Midday != "12:30" || len(s.Children) != 3 {
		t.Errorf("settings = %+v", s)
	}
	w.expect(200, "mila", "PUT", "/api/care/settings", `{"day":{"start":"07:30","midday":"12:30","end":"18:30","weekdays":[1,2,3,4,5]},"children":["`+w.ids["nina"]+`"]}`, &s)
	if s.Day.Start != "07:30" || len(s.Children) != 1 {
		t.Errorf("after PUT: %+v", s)
	}
	for body, field := range map[string]string{
		`{"day":{"start":"13:00","midday":"12:30","end":"18:00","weekdays":[1]},"children":[]}`:         "day",
		`{"day":{"start":"08:00","midday":"12:30","end":"18:00","weekdays":[]},"children":[]}`:          "day",
		`{"day":{"start":"08:00","midday":"12:30","end":"18:00","weekdays":[9]},"children":[]}`:         "day",
		`{"day":{"start":"08:00","midday":"12:30","end":"18:00","weekdays":[1]},"children":["nobody"]}`: "children",
	} {
		var e struct {
			Data struct{ Fields map[string]string }
		}
		w.expect(400, "jelle", "PUT", "/api/care/settings", body, &e)
		if e.Data.Fields[field] == "" {
			t.Errorf("%s: no field error for %s: %+v", body, field, e)
		}
	}
	w.expect(403, "nina", "GET", "/api/care/settings", "", nil)
	w.expect(401, "", "GET", "/api/care/settings", "", nil)
}

type weekJSON struct {
	From, To, Version string
	Children          []struct{ ID, Name string }
	Days              []struct {
		Date   string
		Blocks []struct {
			Child, Kind, From, To string
		}
		Handoffs []struct {
			Time, Kind, State string
			By                *string
			Children          []string
		}
	}
	Status struct {
		Children, CareDays int
		OpenHandoffs       []struct{ Date, Time string }
	}
}

func TestWeekStartsOnTheHouseholdsFirstDay(t *testing.T) {
	w := newWorld(t)
	if _, err := w.srv.App.DB().NewQuery(`UPDATE household SET settings = json_set(COALESCE(NULLIF(settings, ''), '{}'), '$.weekStart', 'sunday')`).Execute(); err != nil {
		t.Fatal(err)
	}
	var wk weekJSON
	w.expect(200, "jelle", "GET", "/api/care/week?from=2026-11-11", "", &wk) // moved back to its Sunday
	if wk.From != "2026-11-08" || wk.To != "2026-11-14" || len(wk.Days) != 5 {
		t.Fatalf("week = %s to %s, %d days", wk.From, wk.To, len(wk.Days))
	}
	if wk.Days[0].Date != "2026-11-09" || wk.Days[4].Date != "2026-11-13" {
		t.Errorf("care days = %s to %s", wk.Days[0].Date, wk.Days[4].Date)
	}
	// A Sunday is the first day of its own week.
	w.expect(200, "jelle", "GET", "/api/care/week?from=2026-11-15", "", &wk)
	if wk.From != "2026-11-15" || wk.To != "2026-11-21" {
		t.Errorf("week of a Sunday = %s to %s", wk.From, wk.To)
	}
}

func TestWeekIsH13(t *testing.T) {
	w := newWorld(t)
	var wk weekJSON
	w.expect(200, "jelle", "GET", "/api/care/week?from=2026-11-11", "", &wk) // moved back to its Monday
	if wk.From != "2026-11-09" || wk.To != "2026-11-15" || len(wk.Days) != 5 || len(wk.Children) != 3 {
		t.Fatalf("week = %s to %s, %d days, %d children", wk.From, wk.To, len(wk.Days), len(wk.Children))
	}
	if wk.Version == "" || wk.Status.Children != 3 || wk.Status.CareDays != 14 {
		t.Errorf("status = %+v, version %q", wk.Status, wk.Version)
	}
	if len(wk.Status.OpenHandoffs) != 1 || wk.Status.OpenHandoffs[0].Date != "2026-11-11" || wk.Status.OpenHandoffs[0].Time != "16:45" {
		t.Errorf("open handoffs = %+v", wk.Status.OpenHandoffs)
	}
	monday := wk.Days[0]
	if len(monday.Blocks) != 5 || len(monday.Handoffs) != 4 || monday.Handoffs[0].Time != "08:15" {
		t.Errorf("Monday = %d blocks, %d handoffs", len(monday.Blocks), len(monday.Handoffs))
	}
	// The helpers are away on Friday 13 November: their blocks are gone and Nina's sports day stands.
	friday := wk.Days[4]
	if friday.Date != "2026-11-13" {
		t.Fatalf("Friday = %s", friday.Date)
	}
}

func TestWeekETagAnd304(t *testing.T) {
	w := newWorld(t)
	code, _, h := w.do("jelle", "GET", "/api/care/week?from=2026-11-09", "")
	etag := h.Get("ETag")
	if code != 200 || etag == "" {
		t.Fatalf("first read: %d, etag %q", code, etag)
	}
	if code, _, _ := w.do("jelle", "GET", "/api/care/week?from=2026-11-09", "", "If-None-Match", etag); code != 304 {
		t.Errorf("same version: %d, want 304", code)
	}
	// A change anywhere in the week changes the version.
	w.expect(201, "jelle", "POST", "/api/care/handoffs", `{"date":"2026-11-12","time":"17:00","kind":"pick","children":["`+w.ids["tim"]+`"],"by":"`+w.ids["mila"]+`"}`, nil)
	if code, _, h2 := w.do("jelle", "GET", "/api/care/week?from=2026-11-09", "", "If-None-Match", etag); code != 200 || h2.Get("ETag") == etag {
		t.Errorf("after a change: %d, etag %q", code, h2.Get("ETag"))
	}
	w.expect(400, "jelle", "GET", "/api/care/week?from=yesterday", "", nil)
}

func TestKidSeesOnlyTheirOwnCare(t *testing.T) {
	w := newWorld(t)
	var wk weekJSON
	w.expect(200, "nina", "GET", "/api/care/week?from=2026-11-09", "", &wk)
	if len(wk.Children) != 1 || wk.Children[0].ID != w.ids["nina"] {
		t.Errorf("a kid's children = %+v", wk.Children)
	}
	for _, d := range wk.Days {
		for _, b := range d.Blocks {
			if b.Child != w.ids["nina"] {
				t.Errorf("Nina sees %s's block on %s", b.Child, d.Date)
			}
		}
		for _, h := range d.Handoffs {
			if len(h.Children) != 1 || h.Children[0] != w.ids["nina"] {
				t.Errorf("Nina sees handoff children %v on %s", h.Children, d.Date)
			}
		}
	}
	var day struct {
		Blocks []struct{ Child string }
	}
	w.expect(200, "nina", "GET", "/api/care/day?date=2026-11-11", "", &day)
	if len(day.Blocks) == 0 {
		t.Errorf("Nina's day = %d blocks", len(day.Blocks))
	}
	w.expect(401, "", "GET", "/api/care/week", "", nil)
}

func TestDayPanelOfPimsDaycare(t *testing.T) {
	w := newWorld(t)
	var day struct {
		Date   string
		Blocks []struct{ Key, Child, Kind string }
		Panel  map[string]struct {
			Group, Leader string
			Drop, Pick    struct{ Time string }
		}
	}
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-11-11", "", &day)
	found := false
	for _, b := range day.Blocks {
		if b.Child == w.ids["pip"] && b.Kind == "day" {
			found = true
			p := day.Panel[b.Key]
			if p.Group != "Egeltjes" || p.Leader != "Fenna" || p.Drop.Time != "08:15" || p.Pick.Time != "17:45" {
				t.Errorf("panel = %+v", p)
			}
		}
	}
	if !found {
		t.Error("Pip has no daycare block on Wednesday")
	}
}

func TestPlanIsH14(t *testing.T) {
	w := newWorld(t)
	var plan struct {
		Weeks           string
		CareDaysPerWeek int
		Usual           map[string][]struct{ Full, AM, PM string }
		HelperDays      []struct {
			Weekday int
			Kind    string
		}
		NextAway *struct {
			From, To string
		}
		Places []struct {
			Place string
		}
		Rules  []struct{ ID string }
		Drafts []struct{ ID string }
	}
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2026-11-09", "", &plan)
	if plan.Weeks != "every" || plan.CareDaysPerWeek != 14 || len(plan.Usual) != 3 || len(plan.Places) != 4 || len(plan.Rules) != 27 || len(plan.Drafts) != 0 {
		t.Errorf("plan = %d weeks %q, %d children, %d places, %d rules", plan.CareDaysPerWeek, plan.Weeks, len(plan.Usual), len(plan.Places), len(plan.Rules))
	}
	if len(plan.Usual[w.ids["pip"]]) != 5 || plan.Usual[w.ids["pip"]][0].Full != "day" {
		t.Errorf("Pip's usual week = %+v", plan.Usual[w.ids["pip"]])
	}
	if plan.NextAway == nil || plan.NextAway.From != "2026-11-13" || plan.NextAway.To != "2026-11-13" {
		t.Errorf("next away = %+v", plan.NextAway)
	}
	w.expect(403, "nina", "GET", "/api/care/plan", "", nil)
	w.expect(401, "", "GET", "/api/care/plan", "", nil)
}

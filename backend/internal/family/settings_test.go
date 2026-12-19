// @file settings_test.go
// @description Tests of GET and PATCH /api/family/settings: an adult who is not an admin sets the term calendar and the first day of the week (which every member reads with the household and hears on its topic), the settings merge, the job is queued, term time then applies, bad calendars and times are 400, kids and helpers are refused, and the realtime topic reaches adults only.
package family_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"
)

type settingsJSON struct {
	TermCalendar, DinnerTime, Version string
	Calendars                         []struct{ ID, Name string }
}

func (w *world) setSettings(t *testing.T, raw string) {
	t.Helper()
	if _, err := w.srv.App.DB().NewQuery("UPDATE household SET settings = {:s}").Bind(map[string]any{"s": raw}).Execute(); err != nil {
		t.Fatal(err)
	}
}

func (w *world) jobCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := w.srv.App.DB().NewQuery("SELECT COUNT(*) FROM jobs WHERE type = 'term-exdates'").Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSettingsRead(t *testing.T) {
	w := newWorld(t)
	var s settingsJSON
	if code := w.call("mila", "GET", "/api/family/settings", "", &s); code != 200 {
		t.Fatalf("get: %d", code)
	}
	if s.DinnerTime != "18:00" || s.Version == "" || s.TermCalendar != w.collectionID("", "school-holidays") {
		t.Errorf("settings = %+v", s)
	}
	names := map[string]bool{}
	for _, c := range s.Calendars {
		names[c.Name] = true
	}
	if !names["School holidays"] || !names["Family"] {
		t.Errorf("family calendars missing: %+v", s.Calendars)
	}
	if names["Dinners"] || names["Birthdays"] {
		t.Errorf("computed calendars cannot be the term calendar: %+v", s.Calendars)
	}
	// Mila's own calendars are offered to Mila, not Jelle's.
	for _, c := range s.Calendars {
		if c.ID == w.collectionID("jelle", "personal") || c.ID == w.collectionID("jelle", "work") {
			t.Errorf("Mila is offered Jelle's calendar %s", c.Name)
		}
	}
	found := false
	for _, c := range s.Calendars {
		found = found || c.ID == w.collectionID("mila", "personal")
	}
	if !found {
		t.Errorf("Mila's own calendar is missing: %+v", s.Calendars)
	}
	for who, want := range map[string]int{"jelle": 200, "mila": 200, "nina": 403, "anonymous": 401} {
		if code := w.call(who, "GET", "/api/family/settings", "", nil); code != want {
			t.Errorf("get as %s: %d, want %d", who, code, want)
		}
	}
}

func TestAnAdultSetsTheTermCalendar(t *testing.T) {
	w := newWorld(t)
	family := w.collectionID("", "family")
	holidays := w.collectionID("", "school-holidays")

	// A weekly term-only event on Saturdays, made while the household has a term calendar.
	var made struct{ Object struct{ ID string } }
	body := `{"collection": "` + family + `", "event": {"summary": "Swim club", "start": {"dateTime": "2026-12-12T10:00:00"}, "end": {"dateTime": "2026-12-12T11:00:00"}, "rrule": "FREQ=WEEKLY", "termOnly": true}}`
	if code := w.call("mila", "POST", "/api/calendar/events", body, &made); code != 201 {
		t.Fatalf("create: %d", code)
	}
	saturdays := func() []string {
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
		return days
	}
	if got := strings.Join(saturdays(), ","); got != "2026-12-12,2027-01-09" {
		t.Fatalf("with the term calendar, swim club = %s", got)
	}

	// A household without a term calendar, and a setting that must survive.
	w.setSettings(t, `{"phoneRegion":"NL"}`)
	if _, err := w.cal.RewriteTermEvents(context.Background()); err != nil { // the job that follows a settings change
		t.Fatal(err)
	}
	if got := len(saturdays()); got != 5 {
		t.Fatalf("without a term calendar every Saturday shows, got %d", got)
	}
	if _, err := w.srv.App.DB().NewQuery("DELETE FROM jobs").Execute(); err != nil { // earlier writes queued some; start from none
		t.Fatal(err)
	}

	// Mila is an adult, not an admin.
	var s settingsJSON
	if code := w.call("mila", "PATCH", "/api/family/settings", `{"termCalendar": "`+holidays+`"}`, &s); code != 200 || s.TermCalendar != holidays {
		t.Fatalf("patch: %d %+v", code, s)
	}
	var stored map[string]any
	var raw string
	if err := w.srv.App.DB().NewQuery("SELECT settings FROM household").Row(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), &stored); err != nil || stored["termCalendar"] != holidays || stored["phoneRegion"] != "NL" {
		t.Errorf("stored settings = %s", raw)
	}
	if n := w.jobCount(t); n != 1 {
		t.Errorf("term-exdates jobs queued by the PATCH: %d, want 1", n)
	}
	if got := strings.Join(saturdays(), ","); got != "2026-12-12,2027-01-09" {
		t.Errorf("after the PATCH the holiday weeks are skipped, swim club = %s", got)
	}

	// The job's work puts the closed days on the object for phones (EXDATE;X-HARBOUR-AUTO=TERM).
	if _, err := w.cal.RewriteTermEvents(context.Background()); err != nil {
		t.Fatal(err)
	}
	obj, err := w.store.ObjectByID(context.Background(), made.Object.ID)
	if err != nil || !strings.Contains(string(obj.Data), "X-HARBOUR-AUTO=TERM") || !strings.Contains(string(obj.Data), "20261219") {
		t.Errorf("stored object lacks the term EXDATEs: %v\n%s", err, obj.Data)
	}

	// The same value again changes nothing and queues nothing.
	_, _ = w.srv.App.DB().NewQuery("DELETE FROM jobs").Execute()
	w.call("mila", "PATCH", "/api/family/settings", `{"termCalendar": "`+holidays+`"}`, nil)
	if w.jobCount(t) != 0 {
		t.Error("an unchanged term calendar queued a job")
	}
	// Clearing it removes the key and keeps the rest.
	if code := w.call("jelle", "PATCH", "/api/family/settings", `{"termCalendar": ""}`, &s); code != 200 || s.TermCalendar != "" {
		t.Errorf("clear: %d %+v", code, s)
	}
	_ = w.srv.App.DB().NewQuery("SELECT settings FROM household").Row(&raw)
	if strings.Contains(raw, "termCalendar") || !strings.Contains(raw, "phoneRegion") {
		t.Errorf("after clearing = %s", raw)
	}
}

func TestTermCalendarMustBeUsable(t *testing.T) {
	w := newWorld(t)
	for name, id := range map[string]string{
		"somebody else's calendar": w.collectionID("jelle", "personal"),
		"a computed calendar":      w.collectionID("", "meals"),
		"a calendar that is gone":  "nope00000000000",
	} {
		var e struct {
			Data struct{ Fields map[string]string }
		}
		if code := w.call("mila", "PATCH", "/api/family/settings", `{"termCalendar": "`+id+`"}`, &e); code != 400 || e.Data.Fields["termCalendar"] == "" {
			t.Errorf("%s: %d %v", name, code, e)
		}
	}
	// Their own local calendar is fine.
	if code := w.call("mila", "PATCH", "/api/family/settings", `{"termCalendar": "`+w.collectionID("mila", "personal")+`"}`, nil); code != 200 {
		t.Errorf("own calendar: %d", code)
	}
	if code := w.call("mila", "PATCH", "/api/family/settings", `not json`, nil); code != 400 {
		t.Errorf("bad body: %d", code)
	}
}

func TestSettingsRolesAndTheHouseholdStaysAdminOnly(t *testing.T) {
	w := newWorld(t)
	for who, want := range map[string]int{"jelle": 200, "mila": 200, "nina": 403, "anonymous": 401} {
		if code := w.call(who, "PATCH", "/api/family/settings", `{}`, nil); code != want {
			t.Errorf("patch as %s: %d, want %d", who, code, want)
		}
	}
	if code := w.call("mila", "PATCH", "/api/household", `{"name": "Not mine"}`, nil); code != 403 && code != 404 {
		t.Errorf("PATCH /api/household as a non-admin adult: %d", code)
	}
}

func TestDinnerTime(t *testing.T) {
	w := newWorld(t)
	dinnersStart := func() (version, start string) {
		c, err := w.store.CollectionBySlug(context.Background(), "", "calendar", "meals")
		if err != nil {
			t.Fatal(err)
		}
		p, _ := w.store.ComputedFor("meals")
		version, _ = p.Version(context.Background(), w.ids["jelle"], c)
		objs, err := p.List(context.Background(), w.ids["jelle"], c)
		if err != nil || len(objs) == 0 {
			t.Fatalf("list: %v", err)
		}
		for _, o := range objs {
			if o.Href == "meal-2026-11-09.ics" {
				for _, line := range strings.Split(string(o.Data), "\r\n") {
					if strings.HasPrefix(line, "DTSTART") {
						start = line
					}
				}
			}
		}
		return version, start
	}
	v0, s0 := dinnersStart()
	if !strings.HasSuffix(s0, "T180000") {
		t.Fatalf("default start = %s", s0)
	}
	var s settingsJSON
	if code := w.call("mila", "PATCH", "/api/family/settings", `{"dinnerTime": "18:30"}`, &s); code != 200 || s.DinnerTime != "18:30" {
		t.Fatalf("patch: %d %+v", code, s)
	}
	if td := w.today("jelle", "2026-11-09"); td.DinnerTime != "18:30" {
		t.Errorf("Today dinnerTime = %q after the change", td.DinnerTime)
	}
	v1, s1 := dinnersStart()
	if v1 == v0 || !strings.HasSuffix(s1, "T183000") {
		t.Errorf("the Dinners calendar did not move: %s %s -> %s %s", v0, s0, v1, s1)
	}
	for _, bad := range []string{"7pm", "18:60", "24:00", "1800", ""} {
		var e struct {
			Data struct{ Fields map[string]string }
		}
		if code := w.call("mila", "PATCH", "/api/family/settings", `{"dinnerTime": "`+bad+`"}`, &e); code != 400 || e.Data.Fields["dinnerTime"] == "" {
			t.Errorf("%q: %d %v", bad, code, e)
		}
	}
}

func TestSettingsRealtimeReachesAdultsOnly(t *testing.T) {
	w := newWorld(t)
	listen := func(who string) subscriptions.Client {
		c := subscriptions.NewDefaultClient()
		rec, err := w.srv.App.FindRecordById("users", w.ids[who])
		if err != nil {
			t.Fatal(err)
		}
		c.Set(apis.RealtimeClientAuthKey, rec)
		c.Subscribe("family/settings")
		w.srv.App.SubscriptionsBroker().Register(c)
		t.Cleanup(func() { w.srv.App.SubscriptionsBroker().Unregister(c.Id()) })
		return c
	}
	jelle, nina := listen("jelle"), listen("nina")
	if code := w.call("mila", "PATCH", "/api/family/settings", `{"dinnerTime": "19:00"}`, nil); code != 200 {
		t.Fatal(code)
	}
	select {
	case m := <-jelle.Channel():
		if !strings.Contains(string(m.Data), `"version"`) {
			t.Errorf("payload = %s", m.Data)
		}
	case <-time.After(2 * time.Second):
		t.Error("Jelle got nothing")
	}
	select {
	case m := <-nina.Channel():
		t.Errorf("Nina got %s", m.Data)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestAnAdultSetsTheFirstDayOfTheWeek(t *testing.T) {
	w := newWorld(t)
	type withWeek struct{ WeekStart string }
	var s withWeek
	if w.call("mila", "GET", "/api/family/settings", "", &s); s.WeekStart != "monday" {
		t.Fatalf("default weekStart = %q, want monday", s.WeekStart)
	}
	w.setSettings(t, `{"phoneRegion":"NL"}`)

	// Nina hears the household change, since her weeks start on the new day too.
	c := subscriptions.NewDefaultClient()
	rec, err := w.srv.App.FindRecordById("users", w.ids["nina"])
	if err != nil {
		t.Fatal(err)
	}
	c.Set(apis.RealtimeClientAuthKey, rec)
	c.Subscribe("household")
	w.srv.App.SubscriptionsBroker().Register(c)
	t.Cleanup(func() { w.srv.App.SubscriptionsBroker().Unregister(c.Id()) })

	if code := w.call("mila", "PATCH", "/api/family/settings", `{"weekStart": "sunday"}`, &s); code != 200 || s.WeekStart != "sunday" {
		t.Fatalf("patch: %d %+v", code, s)
	}
	select {
	case m := <-c.Channel():
		if !strings.Contains(string(m.Data), `"weekStart":"sunday"`) {
			t.Errorf("household payload = %s", m.Data)
		}
	case <-time.After(2 * time.Second):
		t.Error("Nina heard nothing on the household topic")
	}
	var raw string
	if err := w.srv.App.DB().NewQuery("SELECT settings FROM household").Row(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, `"weekStart":"sunday"`) || !strings.Contains(raw, "phoneRegion") {
		t.Errorf("stored settings = %s", raw)
	}
	// Back to Monday, and a day the app does not offer is refused.
	if code := w.call("jelle", "PATCH", "/api/family/settings", `{"weekStart": "monday"}`, &s); code != 200 || s.WeekStart != "monday" {
		t.Errorf("back to monday: %d %+v", code, s)
	}
	for _, bad := range []string{"saturday", "Monday", ""} {
		var e struct {
			Data struct{ Fields map[string]string }
		}
		if code := w.call("mila", "PATCH", "/api/family/settings", `{"weekStart": "`+bad+`"}`, &e); code != 400 || e.Data.Fields["weekStart"] == "" {
			t.Errorf("%q: %d %v", bad, code, e)
		}
	}
	if code := w.call("nina", "PATCH", "/api/family/settings", `{"weekStart": "sunday"}`, nil); code != 403 {
		t.Errorf("a kid: %d, want 403", code)
	}
}

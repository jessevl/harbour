// @file today_test.go
// @description Tests of the Today engine (behind GET /api/home) and of Where: the seed Monday for Jelle, kids' Today for Nina, its version following dinners saved through the record API, that GET /api/family/today is gone, and a table of where-rules per level.
package family_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/family"
	"harbour/internal/visibility"
)

func TestTodayForJelleOnTheSeedMonday(t *testing.T) {
	w := newWorld(t)
	td := w.today("jelle", "2026-11-09")
	if td.Date != "2026-11-09" || td.TZ != "Europe/Amsterdam" || td.Version == "" {
		t.Errorf("header = %+v", td)
	}
	// The timeline is the caller's range answer for that day.
	var rng struct {
		Instances []struct{ Key string }
	}
	if code := w.call("jelle", "GET", "/api/calendar/range?from=2026-11-09&to=2026-11-10", "", &rng); code != 200 {
		t.Fatalf("range: %d", code)
	}
	var want, got []string
	for _, in := range rng.Instances {
		want = append(want, in.Key)
	}
	for _, in := range td.Timeline {
		got = append(got, in.Key)
	}
	if len(want) == 0 || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("timeline = %v, range = %v", got, want)
	}
	if td.Dinner == nil || td.Dinner.Dish != "Pasta pesto" || td.Dinner.Cook != w.ids["jelle"] || td.Dinner.Verb != "cooks" {
		t.Errorf("dinner = %+v", td.Dinner)
	}
	if td.DinnerTime != "18:00" {
		t.Errorf("dinnerTime = %q, want the household's 18:00", td.DinnerTime)
	}
	if q := td.Question; q == nil || q.Kind != "dinner" || q.Date != "2026-11-14" || q.Action != "plan-dinner" || q.Text != "Nobody cooks on Saturday yet" {
		t.Errorf("question = %+v", q)
	}
	if len(td.People) != 5 {
		t.Errorf("people = %d, want the 2 adults and 3 kids", len(td.People))
	}
	// At 07:42 on the day itself, Jelle's first event before noon is Deep work at 09:00 (his early run is over).
	if wh := w.whereOf(td, "jelle"); wh.Kind != "place" || wh.Label != "Deep work" || wh.Until == nil || *wh.Until != "12:00" {
		t.Errorf("jelle = %+v", wh)
	}
	// Mila has the office day on Monday (an all-day event on her personal calendar, which Jelle reads at titles): the coarse place.
	if wh := w.whereOf(td, "mila"); wh.Kind != "out" || wh.Label != "Out" {
		t.Errorf("mila = %+v", wh)
	}
	// Nobody is out before noon at once: Nina and Tim have nothing before then, so there is no headline.
	if td.Headline != "" {
		t.Errorf("headline = %q", td.Headline)
	}
}

func TestTodayWithoutADateIsToday(t *testing.T) {
	w := newWorld(t)
	if td := w.today("jelle", ""); td.Date != "2026-11-09" {
		t.Errorf("date = %s", td.Date)
	}
	// Another date reads each person at 09:00: Jelle is at Deep work.
	td := w.today("jelle", "2026-11-09")
	if wh := w.whereOf(td, "jelle"); wh.Label != "Deep work" {
		t.Errorf("at 09:00 = %+v", wh)
	}
	// On Sunday 15 November nobody cooks: the dinner is the day's "no cooking" with its reason.
	sun := w.today("mila", "2026-11-15")
	if sun.Dinner == nil || !sun.Dinner.NoCooking || sun.Dinner.Reason != "At Oma’s" {
		t.Errorf("sunday dinner = %+v", sun.Dinner)
	}
}

func TestTodayHeadlineWhenEveryoneIsOut(t *testing.T) {
	w := newWorld(t)
	// A Family event for everyone at 08:30: all five are out by 08:30.
	var made struct{ Object struct{ ID string } }
	family := w.collectionID("", "family")
	body := `{"collection": "` + family + `", "event": {"summary": "School run", "location": "School, Main Street", "start": {"dateTime": "2026-11-17T08:30:00"}, "end": {"dateTime": "2026-11-17T09:30:00"}}}`
	if code := w.call("mila", "POST", "/api/calendar/events", body, &made); code != 201 {
		t.Fatalf("create: %d", code)
	}
	td := w.today("jelle", "2026-11-17")
	if td.Headline != "All five out by 08:30" {
		t.Errorf("headline = %q", td.Headline)
	}
	if wh := w.whereOf(td, "nina"); wh.Kind != "place" || wh.Label != "School" {
		t.Errorf("nina = %+v", wh)
	}
}

func TestKidsToday(t *testing.T) {
	w := newWorld(t)
	td := w.today("nina", "2026-11-09")
	if td.Question != nil {
		t.Errorf("a kid's question must be null: %+v", td.Question)
	}
	if len(td.Timeline) == 0 {
		t.Fatal("Nina has swimming on Monday")
	}
	for _, in := range td.Timeline {
		found := false
		for _, l := range in.Lanes {
			found = found || l == w.ids["nina"]
		}
		if !found {
			t.Errorf("%q is not in Nina's lanes: %v", in.Summary, in.Lanes)
		}
	}
	if td.Dinner == nil || td.Dinner.Dish != "Pasta pesto" {
		t.Errorf("a kid sees dinner: %+v", td.Dinner)
	}
	// Adults appear at most as Busy on their own calendars, and no adult title reaches a kid.
	_, raw, _ := w.do("nina", "GET", testTodayURL+"?date=2026-11-09", "")
	for _, secret := range []string{"Deep work", "Early run", "Meeting"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("Nina's Today holds %q", secret)
		}
	}
	for _, who := range []string{"jelle", "mila"} {
		if k := w.whereOf(td, who).Kind; k != "busy" && k != "home" && k != "place" {
			t.Errorf("%s as seen by Nina: %s", who, k)
		}
	}
	if wh := w.whereOf(w.today("nina", "2026-11-09"), "jelle"); wh.Kind != "busy" || wh.Label != "Busy" {
		t.Errorf("Jelle's Deep work for Nina = %+v", wh)
	}
	if q := w.today("nina", "2026-11-14").Question; q != nil {
		t.Errorf("question for Nina on Saturday = %+v", q)
	}
}

func TestTodayHasNoRouteAndItsVersionFollowsDinners(t *testing.T) {
	w := newWorld(t)
	// Today is served only through the family home page, never by a route of its own.
	if code, _, _ := w.do("jelle", "GET", "/api/family/today?date=2026-11-09", ""); code != 404 {
		t.Errorf("GET /api/family/today: %d, want 404", code)
	}
	before := w.today("jelle", "2026-11-09").Version
	if before == "" {
		t.Fatal("no version")
	}
	// A dinner saved through the record API changes the version.
	w.saveMeal("mila", "PATCH", "/api/collections/meals/records/"+w.mealID("2026-11-09"), `{"dish": "Stew"}`)
	if after := w.today("jelle", "2026-11-09").Version; after == before {
		t.Errorf("the version stayed %q after a dinner changed", after)
	}
}

func TestPlanningADinnerShowsInToday(t *testing.T) {
	w := newWorld(t)
	// Planning Tuesday's dinner: delete the seed's, then plan Pumpkin soup with Mila cooking.
	w.saveMeal("jelle", "DELETE", "/api/collections/meals/records/"+w.mealID("2026-11-10"), "")
	if td := w.today("jelle", "2026-11-10"); td.Dinner != nil {
		t.Fatalf("Tuesday has a dinner: %+v", td.Dinner)
	}
	if q := w.today("jelle", "2026-11-10").Question; q == nil || q.Date != "2026-11-10" || q.Text != "Nobody cooks tomorrow yet" {
		t.Errorf("question = %+v", q)
	}
	w.saveMeal("jelle", "POST", "/api/collections/meals/records", `{"date": "2026-11-10", "dish": "Pumpkin soup", "cook": "`+w.ids["mila"]+`", "verb": "cooks"}`)
	td := w.today("jelle", "2026-11-10")
	if td.Dinner == nil || td.Dinner.Dish != "Pumpkin soup" || td.Dinner.Cook != w.ids["mila"] {
		t.Errorf("dinner = %+v", td.Dinner)
	}
	// "At Oma's, no cooking" on Thursday.
	w.saveMeal("jelle", "PATCH", "/api/collections/meals/records/"+w.mealID("2026-11-12"), `{"dish": "", "noCooking": true, "reason": "At Oma’s", "cook": ""}`)
	th := w.today("nina", "2026-11-12")
	if th.Dinner == nil || !th.Dinner.NoCooking || th.Dinner.Reason != "At Oma’s" {
		t.Errorf("thursday = %+v", th.Dinner)
	}
}

// fakeCare answers the question and, when day is set, that day of care for every viewer.
type fakeCare struct{ day *family.CareDay }

func (f fakeCare) Days(_ context.Context, _ visibility.Viewer, from, _ time.Time) ([]family.CareDay, error) {
	if f.day == nil {
		return nil, nil
	}
	d := *f.day
	d.Date = from.Format("2006-01-02")
	return []family.CareDay{d}, nil
}

func (fakeCare) Question(_ context.Context, _ *core.Record, _ time.Time) (*family.Question, error) {
	return &family.Question{Kind: "care", Text: "Nobody picks up Tim", Action: "open-care"}, nil
}

type fakeMail struct{ offered *family.Question }

func (f fakeMail) OfferedToday(_ context.Context, _ *core.Record, _ time.Time) (*family.Question, error) {
	return f.offered, nil
}

func TestTodayQuestionFollowsTheSeams(t *testing.T) {
	w := newWorld(t)
	w.fam.SetMail(fakeMail{offered: &family.Question{Kind: "finding", Text: "Trip on Friday", Action: "open-mail", Thread: "th1"}})
	if q := w.today("jelle", "2026-11-09").Question; q == nil || q.Kind != "finding" || q.Thread != "th1" {
		t.Errorf("finding first: %+v", q)
	}
	if q := w.today("nina", "2026-11-09").Question; q != nil {
		t.Errorf("a kid never gets one: %+v", q)
	}
	w.fam.SetCare(fakeCare{})
	if q := w.today("jelle", "2026-11-09").Question; q == nil || q.Kind != "care" {
		t.Errorf("care before the finding: %+v", q)
	}
}

func TestWhereTable(t *testing.T) {
	cet := time.FixedZone("CET", 3600)
	at := func(h, m int) time.Time { return time.Date(2026, 11, 9, h, m, 0, 0, cet) }
	ev := func(level, start, end string, allDay bool, loc, place, summary string) calendar.InstanceJSON {
		return calendar.InstanceJSON{Level: level, Start: start, End: end, AllDay: allDay, Location: loc, Place: place, Summary: summary, Lanes: []string{"p1"}, Status: "confirmed"}
	}
	day := "2026-11-09T"
	tests := []struct {
		name string
		in   []calendar.InstanceJSON
		at   time.Time
		want family.Whereabouts
	}{
		{"nothing on is home", nil, at(10, 0), family.Whereabouts{Kind: "home", Label: "Home"}},
		{"everything: first part of the location", []calendar.InstanceJSON{ev("everything", day+"09:00:00+01:00", day+"12:00:00+01:00", false, "Sports park West, Zeist", "", "Sports day")}, at(10, 0), wh("place", "Sports park West", "12:00")},
		{"everything: the place card's name wins", []calendar.InstanceJSON{ev("everything", day+"09:00:00+01:00", day+"12:00:00+01:00", false, "Main Street 1", "uid-oma", "Lunch")}, at(10, 0), wh("place", "Oma", "12:00")},
		{"everything without a location reads the title", []calendar.InstanceJSON{ev("everything", day+"09:00:00+01:00", day+"10:00:00+01:00", false, "", "", "Dentist")}, at(9, 30), wh("place", "Dentist", "10:00")},
		{"titles: the coarse place when kept", []calendar.InstanceJSON{ev("titles", day+"09:00:00+01:00", day+"10:00:00+01:00", false, "office", "", "Standup")}, at(9, 30), wh("office", "Office", "10:00")},
		{"busy-place: online", []calendar.InstanceJSON{ev("busy-place", day+"09:00:00+01:00", day+"10:00:00+01:00", false, "online", "", "Busy")}, at(9, 30), wh("online", "Online", "10:00")},
		{"busy-place: out", []calendar.InstanceJSON{ev("busy-place", day+"09:00:00+01:00", day+"10:00:00+01:00", false, "out", "", "Busy")}, at(9, 30), wh("out", "Out", "10:00")},
		{"busy hides everything", []calendar.InstanceJSON{ev("busy", day+"09:00:00+01:00", day+"10:00:00+01:00", false, "", "", "Busy")}, at(9, 30), wh("busy", "Busy", "10:00")},
		{"titles without a kept place is busy", []calendar.InstanceJSON{ev("titles", day+"09:00:00+01:00", day+"10:00:00+01:00", false, "", "", "Standup")}, at(9, 30), wh("busy", "Busy", "10:00")},
		{"an all-day office day", []calendar.InstanceJSON{ev("everything", "2026-11-09T00:00:00+01:00", "2026-11-10T00:00:00+01:00", true, "Office", "", "Mila at the office")}, at(14, 0), family.Whereabouts{Kind: "place", Label: "Office"}},
		{"an all-day event without a place is home", []calendar.InstanceJSON{ev("everything", "2026-11-09T00:00:00+01:00", "2026-11-10T00:00:00+01:00", true, "", "", "Bin day")}, at(14, 0), family.Whereabouts{Kind: "home", Label: "Home"}},
		{"an all-day office day at busy-place", []calendar.InstanceJSON{ev("busy-place", "2026-11-09T00:00:00+01:00", "2026-11-10T00:00:00+01:00", true, "office", "", "Busy")}, at(14, 0), family.Whereabouts{Kind: "office", Label: "Office"}},
		{"before 09:00 the first event before noon", []calendar.InstanceJSON{ev("everything", day+"10:00:00+01:00", day+"11:00:00+01:00", false, "Gym", "", "Gym"), ev("everything", day+"08:30:00+01:00", day+"09:30:00+01:00", false, "School", "", "Drop-off")}, at(7, 0), wh("place", "School", "09:30")},
		{"before 09:00 an event after noon does not count", []calendar.InstanceJSON{ev("everything", day+"13:00:00+01:00", day+"14:00:00+01:00", false, "Gym", "", "Gym")}, at(7, 0), family.Whereabouts{Kind: "home", Label: "Home"}},
		{"after 09:00 a later event does not count", []calendar.InstanceJSON{ev("everything", day+"11:00:00+01:00", day+"12:00:00+01:00", false, "Gym", "", "Gym")}, at(9, 30), family.Whereabouts{Kind: "home", Label: "Home"}},
		{"a finished early event does not count before 09:00", []calendar.InstanceJSON{ev("everything", day+"05:30:00+01:00", day+"06:30:00+01:00", false, "Track", "", "Run")}, at(7, 42), family.Whereabouts{Kind: "home", Label: "Home"}},
		{"cancelled events are ignored", []calendar.InstanceJSON{func() calendar.InstanceJSON {
			i := ev("everything", day+"09:00:00+01:00", day+"12:00:00+01:00", false, "Gym", "", "Gym")
			i.Status = "cancelled"
			return i
		}()}, at(10, 0), family.Whereabouts{Kind: "home", Label: "Home"}},
		{"another person's event is ignored", []calendar.InstanceJSON{func() calendar.InstanceJSON {
			i := ev("everything", day+"09:00:00+01:00", day+"12:00:00+01:00", false, "Gym", "", "Gym")
			i.Lanes = []string{"p2"}
			return i
		}()}, at(10, 0), family.Whereabouts{Kind: "home", Label: "Home"}},
	}
	for _, tc := range tests {
		got := family.Where(tc.in, "p1", tc.at, map[string]string{"uid-oma": "Oma"})
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(tc.want)
		if string(a) != string(b) {
			t.Errorf("%s: %s, want %s", tc.name, a, b)
		}
	}
}

func wh(kind, label, until string) family.Whereabouts {
	return family.Whereabouts{Kind: kind, Label: label, Until: &until}
}

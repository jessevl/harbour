// @file today.go
// @description The Today engine: where everyone is, the day's timeline, dinner and the open question, for the caller. It has no endpoint of its own; the family home page (home.go, GET /api/home) is built from it.
// Used by: home.go; the package's tests read Today directly.
//
// The timeline is the caller's own range answer for the day, so every level and redaction of calendar applies. A kid
// gets only the instances that list them in `lanes`, adults appear to a kid at the kid's level, and the question is
// never a kid's. The version hashes the whole answer, so a clock-dependent "where" never goes stale behind a 304.
package family

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

// PersonToday is one person of the household and where they are.
type PersonToday struct {
	User  string      `json:"user"`
	Where Whereabouts `json:"where"`
}

// Today is the engine's answer for one day, as the family home page reads it.
type Today struct {
	Date     string                  `json:"date"`
	TZ       string                  `json:"tz"`
	Version  string                  `json:"version"`
	Headline string                  `json:"headline"`
	People   []PersonToday           `json:"people"`
	Timeline []calendar.InstanceJSON `json:"timeline"`
	Dinner   *calendar.MealJSON      `json:"dinner"`
	// DinnerTime is the household's dinner time, HH:MM.
	DinnerTime string    `json:"dinnerTime"`
	Question   *Question `json:"question"`

	// Not part of the answer: the day's live instances (all lanes, at the viewer's level), the moment "now" means and care's day, for home.go.
	live []calendar.InstanceJSON
	at   time.Time
	care *CareDay // care's day for the viewer, nil without care
}

// Today builds the answer for a day (YYYY-MM-DD in the household's zone; "" is today) as the signed-in person sees it.
func (s *Service) Today(ctx context.Context, p *household.Person, date string) (*Today, error) {
	return s.todayAs(ctx, p, visibility.ViewerOf(p.Record()), date)
}

// todayAs is Today read with the viewer v: the person themselves, or (home.go) the family page under them.
func (s *Service) todayAs(ctx context.Context, p *household.Person, v visibility.Viewer, date string) (*Today, error) {
	tz, err := s.cal.Zone()
	if err != nil {
		return nil, err
	}
	now := calendar.Now().In(tz)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, tz)
	day := today
	if date != "" {
		if day, err = parseDay(date, "date", tz); err != nil {
			return nil, err
		}
	}
	res, err := s.cal.Range(ctx, v, calendar.RangeQuery{From: day.Format(dateLayout), To: addDays(day, 1).Format(dateLayout)})
	if err != nil {
		return nil, err
	}
	var live []calendar.InstanceJSON
	for _, in := range res.Instances {
		if in.Status != "cancelled" {
			live = append(live, in)
		}
	}
	people, err := s.people()
	if err != nil {
		return nil, err
	}

	at := time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, tz)
	if day.Equal(today) {
		at = now
	}
	names := s.placeNames(ctx, v, live)
	var careDay *CareDay
	if s.care != nil {
		days, err := s.care.Days(ctx, v, day, day)
		if err != nil {
			return nil, err
		}
		if len(days) > 0 {
			careDay = &days[0]
		}
	}
	out := &Today{Date: day.Format(dateLayout), TZ: tz.String(), People: []PersonToday{}, Timeline: []calendar.InstanceJSON{}}
	var ids []string
	for _, r := range people {
		ids = append(ids, r.Id)
		wh, ok := careWhere(careDay, r.Id, at)
		if !ok {
			wh = Where(live, r.Id, at, names)
		}
		out.People = append(out.People, PersonToday{User: r.Id, Where: wh})
	}
	for _, in := range live {
		if p.Role == household.RoleKid && !contains(in.Lanes, p.ID) {
			continue
		}
		out.Timeline = append(out.Timeline, in)
	}
	out.live, out.at, out.care = live, at, careDay
	out.Headline = headline(live, ids, day)
	out.DinnerTime = s.dinnerTime()
	for i := range res.Meals {
		if res.Meals[i].Date == out.Date {
			m := res.Meals[i]
			out.Dinner = &m
			break
		}
	}
	if p.Role == household.RoleAdult {
		if out.Question, err = s.question(ctx, p, visibility.ViewerOf(p.Record()), day, today); err != nil {
			return nil, err
		}
	}
	if out.Version, err = versionOf(out); err != nil {
		return nil, err
	}
	return out, nil
}

// people are the household's adults and kids (helpers come with care).
func (s *Service) people() ([]*core.Record, error) {
	all, err := household.People(s.app)
	if err != nil {
		return nil, err
	}
	var out []*core.Record
	for _, r := range all {
		if role := r.GetString("role"); role == "adult" || role == "kid" {
			out = append(out, r)
		}
	}
	return out, nil
}

var numberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}

// headline is "All four out by 08:30" when every person listed starts the day somewhere other than home before 12:00
// (a timed event, or an all-day one with a place), with the latest of their first starts; else "".
func headline(insts []calendar.InstanceJSON, people []string, day time.Time) string {
	if len(people) == 0 {
		return ""
	}
	noon := day.Add(12 * time.Hour)
	var latest time.Time
	for _, id := range people {
		var first time.Time
		out := false
		for _, in := range insts {
			if !contains(in.Lanes, id) {
				continue
			}
			start, err := time.Parse(time.RFC3339, in.Start)
			if err != nil {
				continue
			}
			if in.AllDay {
				out = out || hasPlace(in)
				continue
			}
			if start.Before(noon) && (first.IsZero() || start.Before(first)) {
				first = start
			}
		}
		if first.IsZero() && !out {
			return ""
		}
		if first.After(latest) {
			latest = first
		}
	}
	if latest.IsZero() {
		return ""
	}
	n := fmt.Sprint(len(people))
	if len(people) < len(numberWords) {
		n = numberWords[len(people)]
	}
	return fmt.Sprintf("All %s out by %s", n, latest.In(day.Location()).Format("15:04"))
}

// question is the first of: a care gap, a finding offered today, the next day of the coming 7 without a dinner.
func (s *Service) question(ctx context.Context, p *household.Person, v visibility.Viewer, day, today time.Time) (*Question, error) {
	if s.care != nil {
		if q, err := s.care.Question(ctx, p.Record(), day); err != nil || q != nil {
			return q, err
		}
	}
	if s.mail != nil {
		if q, err := s.mail.OfferedToday(ctx, p.Record(), day); err != nil || q != nil {
			return q, err
		}
	}
	start := day
	if start.Before(today) {
		start = today
	}
	meals, err := s.cal.Meals(ctx, v, start.Format(dateLayout), addDays(start, 7).Format(dateLayout))
	if err != nil {
		return nil, err
	}
	planned := map[string]bool{}
	for _, m := range meals {
		if m.Planned() {
			planned[m.Date] = true
		}
	}
	for i := 0; i < 7; i++ {
		d := addDays(start, i)
		if !planned[d.Format(dateLayout)] {
			return &Question{Kind: "dinner", Text: "Nobody cooks " + dayWords(d, today) + " yet", Date: d.Format(dateLayout), Action: "plan-dinner"}, nil
		}
	}
	return nil, nil
}

// dayWords reads a day relative to today: "tonight", "tomorrow", "on Saturday".
func dayWords(d, today time.Time) string {
	switch d.Format(dateLayout) {
	case today.Format(dateLayout):
		return "tonight"
	case addDays(today, 1).Format(dateLayout):
		return "tomorrow"
	}
	return "on " + d.Weekday().String()
}

// placeNames maps the place cards the caller's instances point at to their names, for the cards the caller may read.
func (s *Service) placeNames(ctx context.Context, v visibility.Viewer, insts []calendar.InstanceJSON) map[string]string {
	names := map[string]string{}
	for _, in := range insts {
		uid := in.Place
		if uid == "" || in.Level != "everything" {
			continue
		}
		if _, done := names[uid]; done {
			continue
		}
		names[uid] = ""
		objs, err := s.store.ObjectsByUID(ctx, uid)
		if err != nil {
			continue
		}
		for _, o := range objs {
			if o.Component != "VCARD" {
				continue
			}
			c, err := s.store.Collection(ctx, o.Collection)
			if err != nil {
				continue
			}
			if lvl, err := s.vis.CollectionLevel(ctx, v, c); err != nil || lvl < visibility.Titles {
				continue
			}
			root, err := contentline.Parse(o.Data)
			if err != nil {
				continue
			}
			if fn := root.Get("FN"); fn != nil && strings.TrimSpace(fn.Text()) != "" {
				names[uid] = strings.TrimSpace(fn.Text())
				break
			}
		}
	}
	return names
}

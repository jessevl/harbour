// @file free.go
// @description The free-slot engine: the stretches of at least N minutes inside opening hours in which the caller and the chosen household people have nothing on. Busy time is the calendar range at the caller's own level (times only, never details), so a leaveOut work calendar hides what it hides everywhere, and a kid's view is the kid's view. Hours are asked per weekday so mail's "Insert a free time" and the calendar's "Find a time" share one engine with different hours.
// Used by: routes.go (GET /api/calendar/free), mail/free.go (GET /api/mail/free).
package calendar

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/visibility"
)

// Span is one free stretch.
type Span struct{ From, To time.Time }

// SlotJSON is a free stretch in the household's zone, times only.
type SlotJSON struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// JSON is the stretch as the API answers it.
func (sp Span) JSON() SlotJSON {
	return SlotJSON{Start: sp.From.Format(time.RFC3339), End: sp.To.Format(time.RFC3339)}
}

// FreeQuery asks for free stretches.
type FreeQuery struct {
	From    string   // first day, YYYY-MM-DD in the household's zone
	Days    int      // 1 to 31, 7 without a valid value
	Minutes int      // 15 to 480, 60 without a valid value
	People  []string // household people who must be free as well; the caller always counts
	// Hours gives the opening and closing minute of a weekday; ok is false for a day that is skipped.
	Hours func(time.Weekday) (open, shut int, ok bool)
	Max   int // at most this many stretches
}

// FreeSlots finds the stretches. Today starts at the next quarter hour.
func (s *Service) FreeSlots(ctx context.Context, v visibility.Viewer, q FreeQuery) ([]Span, error) {
	loc, err := s.Zone()
	if err != nil {
		return nil, err
	}
	start, err := time.ParseInLocation("2006-01-02", q.From, loc)
	if err != nil {
		return nil, badFields("Give the first day as 2026-11-10.", map[string]string{"from": "Give the first day as 2026-11-10."})
	}
	days, minutes := q.Days, q.Minutes
	if days < 1 || days > 31 {
		days = 7
	}
	if minutes < 15 || minutes > 480 {
		minutes = 60
	}
	end := start.AddDate(0, 0, days)
	res, err := s.Range(ctx, v, RangeQuery{From: start.Format("2006-01-02"), To: end.AddDate(0, 0, 1).Format("2006-01-02"), TZ: loc.String()})
	if err != nil {
		return nil, err
	}
	want := map[string]bool{v.User: true}
	for _, id := range q.People {
		want[id] = true
	}
	var busy []Span
	for _, in := range res.Instances {
		// An all-day event busies its whole days (its end is the midnight after its last day), unless it is marked free.
		if in.Status == "cancelled" || in.Transp == "transparent" {
			continue
		}
		mine := len(in.Lanes) == 0
		for _, l := range in.Lanes {
			mine = mine || want[l]
		}
		if !mine {
			continue
		}
		a, errA := time.Parse(time.RFC3339, in.Start)
		b, errB := time.Parse(time.RFC3339, in.End)
		if errA != nil || errB != nil {
			continue
		}
		// Travel before the event keeps its people busy too.
		if in.Travel > 0 && !in.AllDay {
			a = a.Add(-time.Duration(in.Travel) * time.Minute)
		}
		busy = append(busy, Span{a, b})
	}
	sort.Slice(busy, func(i, j int) bool { return busy[i].From.Before(busy[j].From) })

	now := Now().In(loc)
	var slots []Span
	for d := start; d.Before(end) && len(slots) < q.Max; d = d.AddDate(0, 0, 1) {
		open, shut, ok := q.Hours(d.Weekday())
		if !ok {
			continue
		}
		at := time.Date(d.Year(), d.Month(), d.Day(), 0, open, 0, 0, loc)
		stop := time.Date(d.Year(), d.Month(), d.Day(), 0, shut, 0, 0, loc)
		if now.After(at) {
			at = now.Truncate(15 * time.Minute).Add(15 * time.Minute)
		}
		cursor, need := at, time.Duration(minutes)*time.Minute
		for _, b := range busy {
			if !b.To.After(cursor) || !b.From.Before(stop) {
				continue
			}
			if b.From.Sub(cursor) >= need && len(slots) < q.Max {
				slots = append(slots, Span{cursor, b.From})
			}
			cursor = b.To
		}
		if stop.Sub(cursor) >= need && len(slots) < q.Max {
			slots = append(slots, Span{cursor, stop})
		}
	}
	return slots, nil
}

// freeMax caps the answer of GET /api/calendar/free.
const freeMax = 120

// clockMinutes reads "08:00" as minutes after midnight; ok is false for anything else.
func clockMinutes(s string) (int, bool) {
	h, m, found := strings.Cut(s, ":")
	hh, errH := strconv.Atoi(h)
	mm, errM := strconv.Atoi(m)
	if !found || errH != nil || errM != nil || hh < 0 || hh > 24 || mm < 0 || mm > 59 || (hh == 24 && mm > 0) {
		return 0, false
	}
	return hh*60 + mm, true
}

// freeHandler is GET /api/calendar/free?from&days&minutes&people&start=08:00&end=20:00&workdays.
func (s *Service) freeHandler(e *core.RequestEvent, v visibility.Viewer) error {
	q := e.Request.URL.Query()
	loc, err := s.Zone()
	if err != nil {
		return err
	}
	from := q.Get("from")
	if from == "" {
		from = Now().In(loc).Format("2006-01-02")
	}
	open, shut := 8*60, 20*60
	for _, c := range []struct {
		name string
		into *int
	}{{"start", &open}, {"end", &shut}} {
		if x := q.Get(c.name); x != "" {
			m, ok := clockMinutes(x)
			if !ok {
				return badFields("Give the "+c.name+" as 08:00.", map[string]string{c.name: "Give the " + c.name + " as 08:00."})
			}
			*c.into = m
		}
	}
	if shut <= open {
		return badFields("The end comes after the start.", map[string]string{"end": "The end comes after the start."})
	}
	workdays := q.Has("workdays") && q.Get("workdays") != "false" && q.Get("workdays") != "0"
	days, _ := strconv.Atoi(q.Get("days"))
	minutes, _ := strconv.Atoi(q.Get("minutes"))
	var people []string
	for _, id := range strings.Split(q.Get("people"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			people = append(people, id)
		}
	}
	spans, err := s.FreeSlots(e.Request.Context(), v, FreeQuery{
		From: from, Days: days, Minutes: minutes, People: people, Max: freeMax,
		Hours: func(d time.Weekday) (int, int, bool) {
			return open, shut, !workdays || (d != time.Saturday && d != time.Sunday)
		},
	})
	if err != nil {
		return err
	}
	out := make([]SlotJSON, len(spans))
	for i, sp := range spans {
		out[i] = sp.JSON()
	}
	return e.JSON(http.StatusOK, map[string]any{"slots": out})
}

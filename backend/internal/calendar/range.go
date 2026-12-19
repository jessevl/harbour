// @file range.go
// @description GET /api/calendar/range and /api/calendar/status: the instances of a window for the viewer, the dinners, birthdays and public holidays beside them, the status line, and the version that is also the answer's ETag.
// Used by: routes.go; the Today and Sunday review screens read Status.
//
// The window is [from 00:00, to 00:00) in the display zone, at most 62 days. The index narrows the objects, recur
// expands them, and visibility redacts every instance for the caller; the status line counts what the caller sees.
package calendar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/holidays"
	"harbour/internal/recur"
	"harbour/internal/visibility"
)

const maxWindowDays = 62

// CareKind is the `computed` kind of the Care calendar (care.Projection). The range lists it only when a request
// names it in `collections` (its web toggle is off by default), and the status line never counts it.
const CareKind = "care"

// RangeQuery is the request of /api/calendar/range.
type RangeQuery struct {
	From, To    string // YYYY-MM-DD in TZ
	TZ          string
	Collections []string
}

// RangeCollection is a listed collection's version in a range answer.
type RangeCollection struct {
	ID        string `json:"id"`
	Modseq    int64  `json:"modseq"`
	RuleEpoch int64  `json:"ruleEpoch"`
	Level     string `json:"level"`
	// Reachable is set for a live-only connector calendar: false when its provider did not answer the last check.
	Reachable *bool `json:"reachable,omitempty"`
}

// StatusJSON is the status line of a window (calendars.md, The status line).
type StatusJSON struct {
	Events  int `json:"events"`
	Dinners struct {
		Days    int `json:"days"`
		Planned int `json:"planned"`
	} `json:"dinners"`
}

// RangeResult is the answer of /api/calendar/range.
type RangeResult struct {
	TZ          string            `json:"tz"`
	From        string            `json:"from"`
	To          string            `json:"to"`
	Version     string            `json:"version"`
	Collections []RangeCollection `json:"collections"`
	Objects     []ObjectJSON      `json:"objects"`
	Instances   []InstanceJSON    `json:"instances"`
	Meals       []MealJSON        `json:"meals"`
	Birthdays   []BirthdayJSON    `json:"birthdays"`
	Holidays    []HolidayJSON     `json:"holidays"`
	Status      StatusJSON        `json:"status"`
}

// RangeError is a bad request: the field it concerns and what is wrong.
type RangeError struct{ Field, Message string }

func (e *RangeError) Error() string { return e.Field + ": " + e.Message }

func parseDate(s string) (recur.Date, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return recur.Date{}, fmt.Errorf("%q is not a date (YYYY-MM-DD)", s)
	}
	return recur.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
}

func dateString(d recur.Date) string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

func atMidnight(d recur.Date, tz *time.Location) time.Time {
	return recur.Resolve(d.Year, d.Month, d.Day, 0, 0, 0, tz)
}

// dayCount is the number of days in [from, to).
func dayCount(from, to recur.Date) int {
	a := time.Date(from.Year, from.Month, from.Day, 0, 0, 0, 0, time.UTC)
	b := time.Date(to.Year, to.Month, to.Day, 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

// parseWindow checks a from/to/tz triple.
func (f facts) parseWindow(fromS, toS, tzName string) (from, to recur.Date, tz *time.Location, err error) {
	if tz, err = f.zone(tzName); err != nil {
		return from, to, nil, &RangeError{"tz", "unknown time zone " + tzName}
	}
	if from, err = parseDate(fromS); err != nil {
		return from, to, nil, &RangeError{"from", err.Error()}
	}
	if to, err = parseDate(toS); err != nil {
		return from, to, nil, &RangeError{"to", err.Error()}
	}
	n := dayCount(from, to)
	if n <= 0 {
		return from, to, nil, &RangeError{"to", "the window must end after it starts"}
	}
	if n > maxWindowDays {
		return from, to, nil, &RangeError{"to", fmt.Sprintf("the window is over %d days", maxWindowDays)}
	}
	return from, to, tz, nil
}

// rangeVersion hashes the versions of everything an answer is made of.
func (s *Service) rangeVersion(ctx context.Context, v visibility.Viewer, f facts, colls []view) (string, error) {
	h := sha256.New()
	for _, c := range colls {
		fmt.Fprintf(h, "c:%s:%d:%d:%s;", c.C.ID, c.C.Modseq, c.C.RuleEpoch, c.Level)
		if c.C.Computed == calstore.RemoteKind || c.C.Computed == CareKind {
			fmt.Fprintf(h, "l:%s;", s.liveVersion(ctx, v.User, &c.C))
		}
	}
	if id := f.Settings.TermCalendar; holidays.IsBuiltin(id) {
		fmt.Fprintf(h, "t:%s:%s;", id, holidays.SchoolVersion())
	} else if id != "" {
		if c, err := s.store.Collection(ctx, id); err == nil {
			fmt.Fprintf(h, "t:%d:%d;", c.Modseq, c.RuleEpoch)
		}
	}
	mv, err := s.mealsVersion()
	if err != nil {
		return "", err
	}
	bv, err := s.birthdaysVersion(ctx, v)
	if err != nil {
		return "", err
	}
	fmt.Fprintf(h, "m:%s;b:%s;h:%s;tz:%s", mv, bv, holidaysVersion(f), f.TZ)
	return hex.EncodeToString(h.Sum(nil))[:32], nil
}

// pick keeps the collections named in ids (all of them when ids is empty).
func pick(colls []view, ids []string) []view {
	if len(ids) == 0 {
		var out []view
		for _, c := range colls {
			if c.C.Computed != CareKind {
				out = append(out, c)
			}
		}
		return out
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[strings.TrimSpace(id)] = true
	}
	var out []view
	for _, c := range colls {
		if want[c.C.ID] {
			out = append(out, c)
		}
	}
	return out
}

// RangeVersion is the version a Range with this query would answer with, for the ETag check before any work is done.
func (s *Service) RangeVersion(ctx context.Context, v visibility.Viewer, q RangeQuery) (string, error) {
	f, err := s.facts()
	if err != nil {
		return "", err
	}
	if _, _, _, err := f.parseWindow(q.From, q.To, q.TZ); err != nil {
		return "", err
	}
	colls, err := s.calendars(ctx, v)
	if err != nil {
		return "", err
	}
	return s.rangeVersion(ctx, v, f, pick(colls, q.Collections))
}

// Range answers one window.
func (s *Service) Range(ctx context.Context, v visibility.Viewer, q RangeQuery) (*RangeResult, error) {
	f, err := s.facts()
	if err != nil {
		return nil, err
	}
	fromD, toD, tz, err := f.parseWindow(q.From, q.To, q.TZ)
	if err != nil {
		return nil, err
	}
	colls, err := s.calendars(ctx, v)
	if err != nil {
		return nil, err
	}
	colls = pick(colls, q.Collections)
	version, err := s.rangeVersion(ctx, v, f, colls)
	if err != nil {
		return nil, err
	}
	res := &RangeResult{
		TZ: tz.String(), From: dateString(fromD), To: dateString(toD), Version: version,
		Collections: []RangeCollection{}, Objects: []ObjectJSON{}, Instances: []InstanceJSON{}, Meals: []MealJSON{}, Birthdays: []BirthdayJSON{},
	}
	res.Holidays = s.holidaysBetween(ctx, v, f, fromD, toD)
	for _, c := range colls {
		res.Collections = append(res.Collections, RangeCollection{ID: c.C.ID, Modseq: c.C.Modseq, RuleEpoch: c.C.RuleEpoch, Level: c.Level.String(), Reachable: s.reachable(&c.C)})
	}
	from, to := atMidnight(fromD, tz), atMidnight(toD, tz)
	wins, err := s.loadWindow(ctx, v, f, colls, from, to, tz)
	if err != nil {
		return nil, err
	}
	order := map[string]int{}
	for i, c := range colls {
		order[c.C.ID] = i
	}
	for _, w := range wins {
		oj, err := s.objectJSON(v, w.OV, w.Root, tz)
		if err != nil {
			return nil, err
		}
		res.Objects = append(res.Objects, oj)
		res.Instances = append(res.Instances, w.Instances...)
	}
	sortInstances(res.Instances, order)

	if res.Meals, err = s.mealsBetween(ctx, v, dateString(fromD), dateString(toD)); err != nil {
		return nil, err
	}
	if res.Birthdays, err = s.Birthdays(ctx, v, fromD, toD); err != nil {
		return nil, err
	}
	res.Status = countStatus(withoutCare(res.Instances, colls), res.Meals, dayCount(fromD, toD))
	return res, nil
}

// sortInstances orders by start, then all-day before timed, then the collection's place in the pane.
func sortInstances(in []InstanceJSON, order map[string]int) {
	sort.SliceStable(in, func(i, j int) bool {
		a, b := in[i], in[j]
		if !a.start.Equal(b.start) {
			return a.start.Before(b.start)
		}
		if a.AllDay != b.AllDay {
			return a.AllDay
		}
		if order[a.Collection] != order[b.Collection] {
			return order[a.Collection] < order[b.Collection]
		}
		return a.Key < b.Key
	})
}

// countStatus counts a window as the views show it.
func countStatus(insts []InstanceJSON, meals []MealJSON, days int) StatusJSON {
	var st StatusJSON
	for _, in := range insts {
		if in.cancelled {
			continue
		}
		st.Events++
	}
	st.Dinners.Days = days
	for _, m := range meals {
		if m.Planned() {
			st.Dinners.Planned++
		}
	}
	return st
}

// Status counts a window server-side, optionally for some people (the device's People toggles) and the Family toggle.
func (s *Service) Status(ctx context.Context, v visibility.Viewer, fromS, toS string, people []string, family bool) (StatusJSON, error) {
	res, err := s.Range(ctx, v, RangeQuery{From: fromS, To: toS})
	if err != nil {
		return StatusJSON{}, err
	}
	if len(people) == 0 && !family {
		return res.Status, nil
	}
	fromD, _ := parseDate(fromS)
	toD, _ := parseDate(toS)
	want := map[string]bool{}
	for _, p := range people {
		want[p] = true
	}
	var kept []InstanceJSON
	for _, in := range res.Instances {
		if in.Handoff != "" {
			continue // named on its own, as in the range answer
		}
		match := false
		if family && in.family && in.laneFamily {
			match = true
		}
		if !in.laneFamily {
			for _, l := range in.Lanes {
				match = match || want[l]
			}
		}
		if match {
			kept = append(kept, in)
		}
	}
	return countStatus(kept, res.Meals, dayCount(fromD, toD)), nil
}

// withoutCare drops what care puts in the window: the Care calendar (computed) and the drop-offs and pick-ups,
// which the status line names on their own ("1 pick-up without a person") instead of counting them as events.
func withoutCare(in []InstanceJSON, colls []view) []InstanceJSON {
	care := map[string]bool{}
	for _, c := range colls {
		if c.C.Computed == CareKind {
			care[c.C.ID] = true
		}
	}
	out := make([]InstanceJSON, 0, len(in))
	for _, i := range in {
		if !care[i.Collection] && i.Handoff == "" {
			out = append(out, i)
		}
	}
	return out
}

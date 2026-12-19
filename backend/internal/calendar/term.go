// @file term.go
// @description Term time: the closed days of the household's term calendar (all-day events, and the whole days its timed events cover; or the holidays of a built-in school holidays list), the rewriter that writes them as EXDATE;X-HARBOUR-AUTO=TERM lines for phones, and the job that rewrites term-only events when the calendar changes.
// Used by: instances.go (ClosedDay for recur), calstore (the rewriter runs on every calendar write), jobs.
//
// Harbour's own expansion applies term time directly. Phones do not know it, so a term-only event also carries its
// closed days as EXDATE lines marked X-HARBOUR-AUTO=TERM, from today to 400 days ahead. Earlier auto lines stay (the
// past keeps its shape); lines from today on are rebuilt. Other EXDATE lines are never touched (calendars.md, Term time).
package calendar

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/holidays"
	"harbour/internal/props"
	"harbour/internal/recur"
)

// Now is the clock of term time and the defaults of "from now"; tests replace it.
var Now = time.Now

const termHorizon = 400 * 24 * time.Hour

// span is a run of closed days: whole days since 1970-01-01, to exclusive.
type span struct{ from, to int64 }

type termCache struct {
	mu    sync.Mutex
	key   string
	spans []span
}

func dayNumber(y int, m time.Month, d int) int64 {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

// closedDays returns the closed-day test of the term calendar, or nil when the household has none.
func (s *Service) closedDays(ctx context.Context, f facts) func(recur.Date) bool {
	spans := s.termSpans(ctx, f.Settings.TermCalendar, f.TZ)
	if spans == nil {
		return nil
	}
	return func(d recur.Date) bool {
		n := dayNumber(d.Year, d.Month, d.Day)
		for _, sp := range spans {
			if n >= sp.from && n < sp.to {
				return true
			}
		}
		return false
	}
}

// termSpans reads the closed days of the term calendar (a built-in one from the shipped data), cached until the collection or the zone changes: its all-day
// events, and the whole days (in the household's zone) its timed events cover, so a holiday published as midnight to
// midnight with a TZID closes its days too.
func (s *Service) termSpans(ctx context.Context, id string, tz *time.Location) []span {
	if id == "" {
		return nil
	}
	if holidays.IsBuiltin(id) {
		return builtinSpans(id)
	}
	c, err := s.store.Collection(ctx, id)
	if err != nil {
		return nil
	}
	key := fmt.Sprintf("%s/%d/%d/%s", c.ID, c.Modseq, c.RuleEpoch, tz)
	s.term.mu.Lock()
	defer s.term.mu.Unlock()
	if s.term.key == key {
		return s.term.spans
	}
	objs, err := s.store.List(ctx, id, true)
	if err != nil {
		return nil
	}
	spans := []span{}
	from, to := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, o := range objs {
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue
		}
		insts, err := recur.Expand(root, recur.Options{From: from, To: to, Display: tz})
		if err != nil {
			continue
		}
		for _, in := range insts {
			if in.Cancelled {
				continue
			}
			if !in.DateOnly {
				if sp, ok := wholeDays(in.Start, in.End, tz); ok {
					spans = append(spans, sp)
				}
				continue
			}
			sy, sm, sd := in.Start.In(tz).Date()
			ey, em, ed := in.End.In(tz).Date()
			a, b := dayNumber(sy, sm, sd), dayNumber(ey, em, ed)
			if b <= a {
				b = a + 1
			}
			spans = append(spans, span{a, b})
		}
	}
	s.term.key, s.term.spans = key, spans
	return spans
}

// builtinSpans are the closed days of a built-in term calendar (the shipped school holidays): each holiday from
// its first to its last day off. An unknown built-in id closes nothing, as a deleted collection does.
func builtinSpans(id string) []span {
	c, ok := holidays.School(id)
	if !ok {
		return nil
	}
	spans := []span{}
	for _, p := range c.Periods() {
		a, errA := time.Parse("2006-01-02", p.From)
		b, errB := time.Parse("2006-01-02", p.To)
		if errA != nil || errB != nil {
			continue
		}
		spans = append(spans, span{dayNumber(a.Date()), dayNumber(b.Date()) + 1})
	}
	return spans
}

// wholeDays is the run of whole days, in tz, that a timed event from start to end covers: from the first midnight at or
// after its start to the last midnight at or before its end. ok is false when it covers no whole day.
func wholeDays(start, end time.Time, tz *time.Location) (span, bool) {
	st, en := start.In(tz), end.In(tz)
	first := time.Date(st.Year(), st.Month(), st.Day(), 0, 0, 0, 0, tz)
	if st.After(first) {
		first = time.Date(st.Year(), st.Month(), st.Day()+1, 0, 0, 0, 0, tz)
	}
	a := dayNumber(first.Year(), first.Month(), first.Day())
	b := dayNumber(en.Year(), en.Month(), en.Day())
	return span{a, b}, b > a
}

// TermRewriter is the calstore rewriter that keeps the EXDATE;X-HARBOUR-AUTO=TERM lines of term-only events current.
func (s *Service) TermRewriter() calstore.Rewriter {
	return func(ctx context.Context, c *calstore.Collection, root *contentline.Component) (bool, error) {
		if c.Computed != "" || c.Kind != "calendar" {
			return false, nil
		}
		var master *contentline.Component
		for _, ch := range root.Children {
			if ch.Name == "VEVENT" && ch.Get("RECURRENCE-ID") == nil {
				master = ch
				break
			}
		}
		if master == nil || master.Get("DTSTART") == nil {
			return false, nil
		}
		termOnly := false
		if l := master.Get(props.PropTermOnly); l != nil {
			termOnly = strings.EqualFold(strings.TrimSpace(l.Value), "TRUE")
		}
		autos := autoLines(master)
		if !termOnly && len(autos) == 0 {
			return false, nil
		}
		f, err := s.basics()
		if err != nil {
			return false, err
		}
		now := Now().In(f.TZ)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, f.TZ)

		var desired []time.Time
		if termOnly && (master.Get("RRULE") != nil || master.Get("RDATE") != nil) {
			if closed := s.closedDays(ctx, f); closed != nil {
				if desired, err = closedInstants(root, master, closed, today, today.Add(termHorizon), f.TZ); err != nil {
					return false, err
				}
			}
		}
		return rewriteAuto(root, master, autos, desired, today, f.TZ)
	}
}

// autoLines are the EXDATE lines marked X-HARBOUR-AUTO=TERM.
func autoLines(master *contentline.Component) []*contentline.Line {
	var out []*contentline.Line
	for _, l := range master.All("EXDATE") {
		if v, ok := l.Param(props.ParamAuto); ok && strings.EqualFold(v, props.AutoTerm) {
			out = append(out, l)
		}
	}
	return out
}

// closedInstants are the instants of the rule's own instances that fall on closed days in [from, to), leaving out
// those a person already removed and those that have an override of their own.
func closedInstants(root, master *contentline.Component, closed func(recur.Date) bool, from, to time.Time, display *time.Location) ([]time.Time, error) {
	stripped := contentline.NewComponent("VCALENDAR")
	for _, ch := range root.Children {
		if ch.Name != "VEVENT" {
			stripped.AddChild(ch.Clone())
		}
	}
	m := master.Clone()
	m.Remove(func(l *contentline.Line) bool { return l.Name == "EXDATE" || l.Name == props.PropTermOnly })
	stripped.AddChild(m)

	zone := display
	if tz, ok := master.Get("DTSTART").Param("TZID"); ok {
		zone = recur.Zone(tz, root, display)
	}
	skip := map[int64]bool{}
	for _, l := range master.All("EXDATE") {
		if _, ok := l.Param(props.ParamAuto); ok {
			continue
		}
		if ts, _, _, err := recur.DateTime(l, root, display); err == nil {
			for _, t := range ts {
				skip[t.Unix()] = true
			}
		}
	}
	for _, ch := range root.Children {
		if l := ch.Get("RECURRENCE-ID"); l != nil && ch != master {
			if ts, _, _, err := recur.DateTime(l, root, display); err == nil && len(ts) > 0 {
				skip[ts[0].Unix()] = true
			}
		}
	}
	insts, err := recur.Expand(stripped, recur.Options{From: from, To: to, Display: display, MaxInstances: 2000})
	if err != nil {
		return nil, err
	}
	var out []time.Time
	for _, in := range insts {
		if in.Override || skip[in.Start.Unix()] {
			continue
		}
		y, mo, d := in.Start.In(zone).Date()
		if in.DateOnly {
			y, mo, d = in.Start.In(display).Date()
		}
		if closed(recur.Date{Year: y, Month: mo, Day: d}) {
			out = append(out, in.Start)
		}
	}
	return out, nil
}

// rewriteAuto makes the auto lines from today on equal to desired, keeping the earlier values. It reports whether it changed anything.
func rewriteAuto(root, master *contentline.Component, autos []*contentline.Line, desired []time.Time, today time.Time, display *time.Location) (bool, error) {
	type kept struct {
		line   *contentline.Line
		past   []string
		future []time.Time
	}
	var lines []kept
	have := map[int64]bool{}
	for _, l := range autos {
		raws := strings.Split(strings.TrimSpace(l.Value), ",")
		k := kept{line: l}
		for _, raw := range raws {
			one := l.Clone()
			one.Value = raw
			ts, _, _, err := recur.DateTime(one, root, display)
			if err != nil || len(ts) == 0 {
				k.past = append(k.past, raw) // unreadable values are left as they are
				continue
			}
			if ts[0].Before(today) {
				k.past = append(k.past, raw)
			} else {
				k.future = append(k.future, ts[0])
				have[ts[0].Unix()] = true
			}
		}
		lines = append(lines, k)
	}
	want := map[int64]bool{}
	for _, t := range desired {
		want[t.Unix()] = true
	}
	same := len(have) == len(want)
	for t := range want {
		same = same && have[t]
	}
	if same {
		return false, nil
	}
	// Drop the future values of every auto line, keeping the past ones.
	for _, k := range lines {
		switch {
		case len(k.future) == 0:
		case len(k.past) == 0:
			master.Remove(func(l *contentline.Line) bool { return l == k.line })
		default:
			k.line.Value = strings.Join(k.past, ",")
		}
	}
	if len(desired) == 0 {
		return true, nil
	}
	start := master.Get("DTSTART")
	tzid, _ := start.Param("TZID")
	dateOnly := false
	if v, ok := start.Param("VALUE"); ok && strings.EqualFold(v, "DATE") {
		dateOnly = true
	}
	utc := strings.HasSuffix(strings.TrimSpace(start.Value), "Z")
	zone := display
	if tzid != "" {
		zone = recur.Zone(tzid, root, display)
	}
	sort.Slice(desired, func(i, j int) bool { return desired[i].Before(desired[j]) })
	vals := make([]string, 0, len(desired))
	for _, t := range desired {
		switch {
		case dateOnly:
			vals = append(vals, t.In(display).Format("20060102"))
		case utc:
			vals = append(vals, t.UTC().Format("20060102T150405Z"))
		default:
			vals = append(vals, t.In(zone).Format("20060102T150405"))
		}
	}
	l := contentline.NewLine("EXDATE", strings.Join(vals, ","))
	if dateOnly {
		l.SetParam("VALUE", "DATE")
	} else if tzid != "" && !utc {
		l.SetParam("TZID", tzid)
	}
	l.SetParam(props.ParamAuto, props.AutoTerm)
	master.Add(l)
	return true, nil
}

// ---- the job ------------------------------------------------------------------------------------------------------

// RewriteTermEvents rewrites every term-only event so its auto EXDATE lines match the term calendar now. It returns how
// many it changed. An event it cannot write is logged and skipped, the others are still rewritten, and the error says
// how many failed (the job retries; the nightly run tries them again).
func (s *Service) RewriteTermEvents(ctx context.Context) (int, error) {
	var ids []string
	rows := []struct {
		ID string `db:"id"`
	}{}
	err := s.app.DB().NewQuery("SELECT id FROM dav_objects WHERE deletedAt = '' AND recurs = 1 AND component = 'VEVENT' AND data LIKE {:p}").
		Bind(dbx.Params{"p": "%" + props.PropTermOnly + "%"}).All(&rows)
	if err != nil {
		return 0, fmt.Errorf("find term-only events: %w", err)
	}
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	n, failed := 0, 0
	var first error
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return n, fmt.Errorf("rewrite term days: %w", err)
		}
		res, err := s.store.Edit(ctx, id, "", func(*contentline.Component) error { return nil }, calstore.PutOptions{Via: "job"})
		if err != nil {
			failed++
			if first == nil {
				first = fmt.Errorf("rewrite term days of %s: %w", id, err)
			}
			log.Printf("[calendar] term days of %s not rewritten: %v", id, err)
			continue
		}
		if !res.Unchanged {
			n++
		}
	}
	if failed > 0 {
		return n, fmt.Errorf("%d of %d term-only events could not be rewritten; the first: %w", failed, len(ids), first)
	}
	return n, nil
}

// termTouched reports whether a write to the collection should queue the term-exdates job.
func (s *Service) termTouched(ctx context.Context, collectionID string) bool {
	f, err := s.basics()
	return err == nil && f.Settings.TermCalendar != "" && f.Settings.TermCalendar == collectionID
}

// ClosedDay is the term-time test for DAV: it returns nil when the household has no term calendar.
func (s *Service) ClosedDay(ctx context.Context) func(recur.Date) bool {
	f, err := s.basics()
	if err != nil {
		return nil
	}
	return s.closedDays(ctx, f)
}

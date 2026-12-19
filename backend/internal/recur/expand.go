// @file expand.go
// @description Expands a VCALENDAR object (master plus overrides) into the instances that overlap a window: wall-clock rule runs resolved per RFC 5545, COUNT counting DTSTART, EXDATE lists, RDATE, overrides matched by instant, term time.
// Used by: internal/calstore/ical (ReadIndex through Span), internal/calendar, internal/dav (calendar-query, free-busy, expand).
//
// The rule run is rrule-go's, but never in a zone: YEARLY to DAILY rules run on DTSTART's wall clock placed in UTC (no
// DST there) and each candidate is then resolved in the event's zone; HOURLY and finer step in absolute time. COUNT and
// UNTIL are applied here, not by rrule-go, because it does not count a DTSTART that misses the rule and compares UNTIL
// before resolving.
package recur

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	rrule "github.com/teambition/rrule-go"

	"harbour/internal/contentline"
)

// Unbounded is the rangeEnd of endless rules.
var Unbounded = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)

const (
	defaultMaxInstances = 1000
	maxCandidates       = 100_000              // rule candidates looked at per object, the work cap
	lookahead           = 400 * 24 * time.Hour // generation continues this far past To, to match overrides moved in
	maxYears            = 100                  // a rule with no match in this long is cut
)

// Instance is one occurrence of an event.
type Instance struct {
	RecurrenceID                time.Time // the original start; zero for a single event
	DateOnly                    bool      // all-day: Start and End are midnight in Display, End exclusive
	Start, End                  time.Time
	Component                   *contentline.Component // the override when there is one, else the master
	Override, Cancelled, Orphan bool
}

// Options controls Expand.
type Options struct {
	From, To     time.Time
	Display      *time.Location
	ClosedDay    func(Date) bool // term time; nil means none
	MaxInstances int             // per object; 0 means 1000
}

// Expand returns the instances of a VCALENDAR object (master plus overrides) overlapping [From, To).
func Expand(root *contentline.Component, opt Options) ([]Instance, error) {
	if root == nil {
		return nil, errors.New("recur: no calendar object")
	}
	if opt.Display == nil {
		opt.Display = time.UTC
	}
	max := opt.MaxInstances
	if max <= 0 {
		max = defaultMaxInstances
	}
	var out []Instance
	for _, g := range collect(root) {
		var err error
		if out, err = expandGroup(root, g, opt, max, out); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(out, func(a, b Instance) int {
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		return strings.Compare(uidOf(a.Component), uidOf(b.Component))
	})
	return out, nil
}

// group is the components of one UID: at most one master and its overrides.
type group struct {
	uid       string
	master    *contentline.Component
	overrides []*contentline.Component
}

func collect(root *contentline.Component) []*group {
	var groups []*group
	find := func(uid string) *group {
		for _, g := range groups {
			if g.uid == uid {
				return g
			}
		}
		g := &group{uid: uid}
		groups = append(groups, g)
		return g
	}
	for _, c := range root.Find("VEVENT") {
		g := find(uidOf(c))
		switch {
		case c.Get("RECURRENCE-ID") != nil:
			g.overrides = append(g.overrides, c)
		case g.master == nil:
			g.master = c
		}
	}
	return groups
}

func uidOf(c *contentline.Component) string {
	if c == nil {
		return ""
	}
	if l := c.Get("UID"); l != nil {
		return strings.TrimSpace(l.Value)
	}
	return ""
}

// event is a parsed master.
type event struct {
	comp     *contentline.Component
	uid      string
	display  *time.Location
	zone     *time.Location // the event's own zone: UTC for Z, display for floating and all-day
	start    time.Time      // first instance, resolved
	wall     time.Time      // DTSTART as written, placed in UTC
	dateOnly bool
	dur      time.Duration // timed events
	days     int           // all-day events
	rule     *rule
	rdates   []dtVal
	exdates  map[int64]struct{}
	termOnly bool
}

type rule struct {
	opt      rrule.ROption // without COUNT and UNTIL
	count    int
	hasUntil bool
	until    untilSpec
	subDaily bool
}

type untilSpec struct {
	dateKind bool
	y        int
	mo       time.Month
	d        int
	t        time.Time
}

func parseMaster(root, comp *contentline.Component, display *time.Location) (*event, error) {
	uid := uidOf(comp)
	vals, dateOnly, _, err := readDateTimes(comp.Get("DTSTART"), root, display)
	if err != nil {
		return nil, fmt.Errorf("event %s: %w", uid, err)
	}
	e := &event{comp: comp, uid: uid, display: display, start: vals[0].t, wall: vals[0].wall, dateOnly: dateOnly}
	e.zone = e.start.Location()
	if dateOnly {
		e.zone = display
	}

	switch {
	case comp.Get("DTEND") != nil:
		ends, _, _, err := readDateTimes(comp.Get("DTEND"), root, display)
		if err != nil {
			return nil, fmt.Errorf("event %s: %w", uid, err)
		}
		if dateOnly {
			e.days = int(ends[0].wall.Sub(e.wall) / (24 * time.Hour))
		} else if d := ends[0].t.Sub(e.start); d > 0 {
			e.dur = d
		}
	case comp.Get("DURATION") != nil:
		d, ok := parseDuration(comp.Get("DURATION").Value)
		if !ok {
			return nil, fmt.Errorf("event %s: bad DURATION %q", uid, comp.Get("DURATION").Value)
		}
		if dateOnly {
			e.days = int(d / (24 * time.Hour))
		} else if d > 0 {
			e.dur = d
		}
	default:
		e.days = 1
	}
	if dateOnly && e.days < 1 {
		e.days = 1
	}

	if l := comp.Get("RRULE"); l != nil {
		if e.rule, err = parseRule(l.Value, e); err != nil {
			return nil, fmt.Errorf("event %s: %w", uid, err)
		}
	}
	for _, l := range comp.All("RDATE") {
		if rv, _, _, err := readDateTimes(l, root, display); err == nil {
			e.rdates = append(e.rdates, rv...)
		}
	}
	for _, l := range comp.All("EXDATE") {
		xv, _, _, err := readDateTimes(l, root, display)
		if err != nil {
			continue
		}
		if e.exdates == nil {
			e.exdates = make(map[int64]struct{}, len(xv))
		}
		for _, x := range xv {
			e.exdates[e.key(x.t)] = struct{}{}
		}
	}
	if l := comp.Get("X-HARBOUR-TERM-ONLY"); l != nil {
		e.termOnly = strings.EqualFold(strings.TrimSpace(l.Value), "TRUE")
	}
	return e, nil
}

func parseRule(value string, e *event) (*rule, error) {
	r := &rule{}
	var rest strings.Builder
	for _, part := range strings.Split(strings.TrimSpace(value), ";") {
		k, v, _ := strings.Cut(part, "=")
		switch strings.ToUpper(strings.TrimSpace(k)) {
		case "":
		case "COUNT":
			if r.count = atoiSmall(v); r.count < 1 {
				return nil, fmt.Errorf("bad COUNT %q", v)
			}
		case "UNTIL":
			y, mo, d, h, mi, s, hasTime, utc, ok := parseCivil(strings.TrimSpace(v))
			if !ok {
				return nil, fmt.Errorf("bad UNTIL %q", v)
			}
			r.hasUntil = true
			switch {
			case !hasTime || e.dateOnly:
				r.until = untilSpec{dateKind: true, y: y, mo: mo, d: d}
			case utc:
				r.until = untilSpec{t: time.Date(y, mo, d, h, mi, s, 0, time.UTC)}
			default:
				r.until = untilSpec{t: Resolve(y, mo, d, h, mi, s, e.zone)}
			}
		default:
			if rest.Len() > 0 {
				rest.WriteByte(';')
			}
			rest.WriteString(part)
		}
	}
	opt, err := rrule.StrToROption(rest.String())
	if err != nil {
		return nil, fmt.Errorf("bad RRULE %q: %w", value, err)
	}
	r.opt = *opt
	if y := e.wall.Year(); y < 1000 || y > 9000 {
		return nil, fmt.Errorf("a repeating event cannot start in year %d", y)
	}
	r.subDaily = opt.Freq >= rrule.HOURLY && !e.dateOnly
	probe := r.opt
	probe.Dtstart = e.wall
	if _, err := rrule.NewRRule(probe); err != nil {
		return nil, fmt.Errorf("bad RRULE %q: %w", value, err)
	}
	return r, nil
}

func (r *rule) endless() bool { return r.count == 0 && !r.hasUntil }

// untilOK reports whether a resolved start is within UNTIL (inclusive; a date UNTIL compares by date).
func (r *rule) untilOK(start time.Time) bool {
	if !r.hasUntil {
		return true
	}
	if r.until.dateKind {
		y, m, d := start.Date()
		if y != r.until.y {
			return y < r.until.y
		}
		if m != r.until.mo {
			return m < r.until.mo
		}
		return d <= r.until.d
	}
	return !start.After(r.until.t)
}

// bound is a safe upper limit for rrule-go in the clock of the run: UNTIL plus two days of slack for wall-clock runs.
func (r *rule) bound(e *event) time.Time {
	switch {
	case r.until.dateKind:
		return time.Date(r.until.y, r.until.mo, r.until.d+2, 0, 0, 0, 0, time.UTC)
	case r.subDaily:
		return r.until.t
	default:
		return wallOf(r.until.t.In(e.zone)).AddDate(0, 0, 2)
	}
}

func wallOf(t time.Time) time.Time {
	y, mo, d := t.Date()
	h, mi, s := t.Clock()
	return time.Date(y, mo, d, h, mi, s, 0, time.UTC)
}

func (e *event) key(t time.Time) int64 {
	if e.dateOnly {
		y, m, d := t.In(e.display).Date()
		return int64(y)*10000 + int64(m)*100 + int64(d)
	}
	return t.Unix()
}

func (e *event) endOf(start time.Time) time.Time {
	return endFor(start, e.dateOnly, e.dur, e.days, e.display)
}

func endFor(start time.Time, dateOnly bool, dur time.Duration, days int, display *time.Location) time.Time {
	if dateOnly {
		y, mo, d := start.Date()
		return Resolve(y, mo, d+days, 0, 0, 0, display)
	}
	return start.Add(dur)
}

// each calls fn with every start the rule yields, DTSTART first, until fn returns false, the rule ends or the horizon
// passes (a zero horizon means none). ended is true when the rule itself ended (COUNT, UNTIL or no further match)
// rather than being cut by fn, the horizon or the candidate cap.
func (e *event) each(horizon time.Time, fn func(time.Time) bool) (ended bool) {
	defer func() {
		// rrule-go indexes arrays by year and day; a rule it cannot run is cut rather than allowed to crash a request.
		if r := recover(); r != nil {
			log.Printf("[recur] %s: rule cut after a panic in rrule-go: %v", e.uid, r)
			ended = false
		}
	}()
	if !fn(e.start) {
		return false
	}
	r := e.rule
	if r == nil {
		return true
	}
	n := 1
	if r.count > 0 && n >= r.count {
		return true
	}
	opt := r.opt
	dtstart := e.wall
	if r.subDaily {
		dtstart = e.start.UTC()
	}
	opt.Dtstart = dtstart
	limit := dtstart.AddDate(maxYears, 0, 0)
	cut := false
	if !horizon.IsZero() {
		h := horizon
		if !r.subDaily {
			h = wallOf(horizon.In(e.zone)).AddDate(0, 0, 2)
		}
		if h.Before(limit) {
			limit, cut = h, true
		}
	}
	if r.hasUntil {
		if b := r.bound(e); b.Before(limit) {
			limit, cut = b, false
		}
	}
	if limit.Before(dtstart) {
		return !cut
	}
	opt.Until = limit
	rr, err := rrule.NewRRule(opt)
	if err != nil {
		return true
	}
	next := rr.Iterator()
	for cands := 0; ; {
		c, ok := next()
		if !ok {
			return !cut
		}
		if c.Equal(dtstart) {
			continue
		}
		if cands++; cands > maxCandidates {
			log.Printf("[recur] %s: rule cut after %d candidates", e.uid, maxCandidates)
			return false
		}
		var s time.Time
		if r.subDaily {
			s = c.In(e.zone)
		} else {
			y, mo, d := c.Date()
			h, mi, sec := c.Clock()
			s = Resolve(y, mo, d, h, mi, sec, e.zone)
		}
		if !r.untilOK(s) {
			continue
		}
		n++
		if !fn(s) {
			return false
		}
		if r.count > 0 && n >= r.count {
			return true
		}
	}
}

// override is a parsed RECURRENCE-ID component.
type override struct {
	comp       *contentline.Component
	rid        time.Time
	ridKey     int64
	start, end time.Time
	dateOnly   bool
	matched    bool
	ok         bool
}

// parseOverride reads an override's own times. m is nil for overrides without a master.
func parseOverride(root, comp *contentline.Component, m *event, display *time.Location) override {
	o := override{comp: comp}
	rv, rdateOnly, _, err := readDateTimes(comp.Get("RECURRENCE-ID"), root, display)
	if err != nil {
		return o
	}
	o.rid = rv[0].t
	if m != nil {
		o.ridKey = m.key(o.rid)
	} else {
		o.ridKey = o.rid.Unix()
	}
	o.dateOnly = rdateOnly
	if m != nil {
		o.dateOnly = m.dateOnly
	}
	o.start = o.rid
	if l := comp.Get("DTSTART"); l != nil {
		sv, sDateOnly, _, err := readDateTimes(l, root, display)
		if err != nil {
			return o
		}
		o.start, o.dateOnly = sv[0].t, sDateOnly
	}
	var dur time.Duration
	days := 1
	if m != nil {
		dur, days = m.dur, m.days
	}
	switch {
	case comp.Get("DTEND") != nil:
		ev, _, _, err := readDateTimes(comp.Get("DTEND"), root, display)
		if err != nil {
			return o
		}
		o.end = ev[0].t
	case comp.Get("DURATION") != nil:
		d, ok := parseDuration(comp.Get("DURATION").Value)
		if !ok {
			return o
		}
		o.end = endFor(o.start, o.dateOnly, d, int(d/(24*time.Hour)), display)
	default:
		o.end = endFor(o.start, o.dateOnly, dur, days, display)
	}
	o.ok = true
	return o
}

func inWindow(start, end, from, to time.Time) bool {
	if end.After(start) {
		return start.Before(to) && end.After(from)
	}
	return !start.Before(from) && start.Before(to)
}

func cancelled(c *contentline.Component) bool {
	l := c.Get("STATUS")
	return l != nil && strings.EqualFold(strings.TrimSpace(l.Value), "CANCELLED")
}

func expandGroup(root *contentline.Component, g *group, opt Options, max int, out []Instance) ([]Instance, error) {
	var m *event
	if g.master != nil {
		var err error
		if m, err = parseMaster(root, g.master, opt.Display); err != nil {
			return out, err
		}
	}
	ovs := make([]override, 0, len(g.overrides))
	for _, c := range g.overrides {
		if o := parseOverride(root, c, m, opt.Display); o.ok {
			ovs = append(ovs, o)
		}
	}
	horizon := opt.To.Add(lookahead)
	ended, truncated := true, false

	if m != nil {
		var ovIndex map[int64]int
		if len(ovs) > 0 {
			ovIndex = make(map[int64]int, len(ovs))
			for i := range ovs {
				ovIndex[ovs[i].ridKey] = i
			}
		}
		recurs := m.rule != nil || len(m.rdates) > 0
		winCount := 0
		process := func(s time.Time) bool {
			k := m.key(s)
			if ovIndex != nil {
				if i, ok := ovIndex[k]; ok {
					ovs[i].matched = true
					return true
				}
			}
			if m.exdates != nil {
				if _, gone := m.exdates[k]; gone {
					return true
				}
			}
			if m.termOnly && opt.ClosedDay != nil {
				y, mo, d := s.Date()
				if opt.ClosedDay(Date{y, mo, d}) {
					return true
				}
			}
			end := m.endOf(s)
			if !inWindow(s, end, opt.From, opt.To) {
				return true
			}
			if winCount++; winCount > max {
				truncated = true
				return false
			}
			in := Instance{DateOnly: m.dateOnly, Start: s, End: end, Component: m.comp, Cancelled: cancelled(m.comp)}
			if recurs {
				in.RecurrenceID = s
			}
			out = append(out, in)
			return true
		}
		var rdateSeen []bool
		if len(m.rdates) > 0 {
			rdateSeen = make([]bool, len(m.rdates))
		}
		ended = m.each(horizon, func(s time.Time) bool {
			if rdateSeen != nil {
				k := m.key(s)
				for i, rd := range m.rdates {
					if m.key(rd.t) == k {
						rdateSeen[i] = true
					}
				}
			}
			return process(s)
		})
		if !truncated {
			for i, rd := range m.rdates {
				if !rdateSeen[i] && !process(rd.t) {
					break
				}
			}
		}
		if truncated {
			log.Printf("[recur] %s: more than %d instances in the window; the rest are left out", m.uid, max)
		}
	}

	for i := range ovs {
		o := &ovs[i]
		if !inWindow(o.start, o.end, opt.From, opt.To) {
			continue
		}
		orphan := !o.matched
		if m != nil && orphan {
			// Beyond what was generated an override cannot be judged: it may belong to a later instance.
			orphan = !truncated && (ended || o.rid.Before(horizon))
		}
		rid := o.rid
		if m != nil && !m.dateOnly {
			rid = rid.In(m.zone)
		}
		out = append(out, Instance{
			RecurrenceID: rid,
			DateOnly:     o.dateOnly,
			Start:        o.start,
			End:          o.end,
			Component:    o.comp,
			Override:     true,
			Cancelled:    cancelled(o.comp),
			Orphan:       orphan,
		})
	}
	return out, nil
}

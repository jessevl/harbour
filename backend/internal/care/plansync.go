// @file plansync.go
// @description SyncPlanEvents: writes the plan's drop-offs and pick-ups as ordinary events on the Family
// calendar and keeps them in step with the plan. One weekly event per series (planseries.go), with the person in
// X-HARBOUR-FOR (none: an open event), the days the care does not happen as EXDATE;X-HARBOUR-AUTO=CARE, and the
// one-off changes people made (an occurrence moved, given to someone else, deleted) kept wherever their date still
// exists. A change care makes to one day (a mark with a person or time: I'll do it, a helper's Yes, the sick sheet) is
// written onto that day's occurrence and leaves the mark, so the calendar holds the day's person and time. A person's
// away days take them off their occurrences from today on (planaway.go).
// Used by: notify.go (after every care write), the `care-plan-events` job and the nightly run (routes.go), the seed.
//
// The master's own fields are rewritten only when the plan's fingerprint (X-WRITTEN) changes, so a person's change to
// the whole series stays until the plan itself changes; unknown properties stay. Writes go through calstore, so the
// UID stays, the ETag and the collection's modseq change on every write and only then.
package care

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/recur"
)

// How far back and ahead the sync looks, in days.
const (
	planBack   = 400
	planAhead  = 400
	planProdID = "-//Harbour//Care plan 1//EN"
)

// defaultLength is a handoff event's length when its master has no end.
const defaultLength = time.Duration(model.DefaultHandoffMinutes) * time.Minute

// planEvent is a plan event as stored.
type planEvent struct {
	href   string
	root   *contentline.Component
	master *contentline.Component
	sig    string
}

// oneOff is a person's change to one day of a series: an override, or a deleted day (comp nil).
type oneOff struct {
	uid      string
	date     model.Date
	comp     *contentline.Component
	kind     string
	children []string // the occurrence's children: its own X-HARBOUR-CHILDREN, else the master's
	moved    bool     // its start is not the original start
	resized  bool     // its length is not the master's: a person resized it
	oldFor   string   // the master's X-HARBOUR-FOR when the override was taken off it
	used     bool
}

// target is a series being written.
type target struct {
	sr     *series
	uid    string
	href   string
	root   *contentline.Component
	master *contentline.Component
	clock  model.Time    // the master's start time
	dur    time.Duration // the master's length
	dates  map[model.Date]bool
	skip   []model.Date // auto EXDATE
	ones   map[model.Date]*contentline.Component
	gone   map[model.Date]bool
	// present lists the templates whose legs happen on each date; splits the ones split off that day (plansplit.go).
	present map[model.Date][]string
	splits  map[model.Date]map[string]bool
}

type planner struct {
	s      *Service
	w      *World
	zone   *time.Location
	tzid   string
	short  map[string]string
	places map[string]string
	// split events: kept from the last run or made by this one, by UID (plansplit.go).
	splits map[string]*splitEvent
}

// SyncPlanEvents brings the Family calendar's plan events in line with the plan. It is idempotent: with nothing
// changed it writes nothing.
func (s *Service) SyncPlanEvents(ctx context.Context) error {
	if s.store == nil {
		return nil
	}
	s.planMu.Lock()
	defer s.planMu.Unlock()
	fam, err := s.store.CollectionBySlug(ctx, "", "calendar", "family")
	if errors.Is(err, calstore.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	today, err := s.today()
	if err != nil {
		return err
	}
	w, err := s.loadBase(ctx, nil, today.AddDays(-planBack), today.AddDays(planAhead))
	if err != nil {
		return err
	}
	p := &planner{s: s, w: w, zone: w.Zone, tzid: w.Zone.String(), short: map[string]string{}, places: map[string]string{}, splits: map[string]*splitEvent{}}
	for _, pe := range w.In.People {
		p.short[pe.ID] = pe.Short
	}
	for _, pl := range w.In.Places {
		p.places[pl.ID] = pl.Name
	}
	existing, pool, oldSplits, err := p.readExisting(ctx, fam.ID)
	if err != nil {
		return err
	}
	pres := newPresence(w.In)
	lo, hi := today.AddDays(-planBack), today.AddDays(planAhead)
	var targets []*target
	byUID := map[string]*target{}
	byLeg := legIndex{}
	for _, sr := range buildSeries(w.In) {
		t := p.target(sr, existing[sr.uid()], pres, lo, hi)
		if t == nil || byUID[t.uid] != nil {
			continue
		}
		targets = append(targets, t)
		byUID[t.uid] = t
		byLeg.add(t)
	}
	p.keepSplits(oldSplits, byLeg)
	p.attach(pool, targets, byUID)
	marks := p.adoptMarks(byLeg)
	for _, t := range targets {
		p.applyAway(t, today)
	}
	for _, sp := range p.splits {
		p.applyAwaySplit(sp, today)
	}
	for _, t := range targets {
		p.finish(t)
		if _, err := s.store.Put(ctx, fam.ID, t.href, t.root.Bytes(), calstore.PutOptions{Via: "api"}); err != nil {
			return fmt.Errorf("write plan event %s: %w", t.href, err)
		}
	}
	for _, sp := range p.splits {
		p.finishSplit(sp)
		if _, err := s.store.Put(ctx, fam.ID, sp.href, sp.root.Bytes(), calstore.PutOptions{Via: "api"}); err != nil {
			return fmt.Errorf("write split event %s: %w", sp.href, err)
		}
	}
	for uid, ev := range existing {
		if byUID[uid] == nil && p.splits[uid] == nil {
			if err := s.store.Delete(ctx, fam.ID, ev.href, ""); err != nil && !errors.Is(err, calstore.ErrNotFound) {
				return fmt.Errorf("delete plan event %s: %w", ev.href, err)
			}
		}
	}
	return clearAdopted(s.app, marks)
}

// syncPlanQuietly runs the sync after a care write; a failure is logged, and the next write or the nightly run mends it.
func (s *Service) syncPlanQuietly() {
	if err := s.SyncPlanEvents(context.Background()); err != nil {
		s.app.Logger().Warn("care: writing the plan's handoff events failed", "error", err.Error())
	}
}

// target builds the series' event: the stored one with its master rewritten when the plan changed, or a new one.
// A series with no day on which its care happens gets no event.
func (p *planner) target(sr *series, ev *planEvent, pres *presence, lo, hi model.Date) *target {
	pat := sr.pattern(lo, hi)
	t := &target{sr: sr, uid: sr.uid(), dates: map[model.Date]bool{}, ones: map[model.Date]*contentline.Component{}, gone: map[model.Date]bool{},
		present: map[model.Date][]string{}, splits: map[model.Date]map[string]bool{}}
	for _, d := range pat {
		if legs := pres.present(sr, d); len(legs) > 0 {
			t.dates[d] = true
			t.present[d] = legs
		} else {
			t.skip = append(t.skip, d)
		}
	}
	if len(t.dates) == 0 {
		return nil
	}
	title, loc := p.title(sr.kind, sr.children), p.location(sr)
	sig := sr.sig(title, loc)
	if ev == nil {
		t.href = t.uid + ".ics"
		t.root = contentline.NewComponent("VCALENDAR")
		t.root.Add(contentline.NewLine("VERSION", "2.0"))
		t.root.Add(contentline.NewLine("PRODID", planProdID))
		t.master = contentline.NewComponent("VEVENT")
		t.master.Add(contentline.NewTextLine("UID", t.uid))
		t.master.Add(contentline.NewLine("DTSTAMP", strings.ReplaceAll(string(sr.start), "-", "")+"T000000Z"))
		t.root.AddChild(t.master)
		p.writeMaster(t.master, sr, title, loc, sig, pat[0])
	} else {
		t.href, t.root, t.master = ev.href, ev.root, ev.master
		if ev.sig != sig {
			p.writeMaster(t.master, sr, title, loc, sig, pat[0])
		}
	}
	t.clock, t.dur = p.span(t.root, t.master)
	return t
}

// writeMaster sets the fields the plan owns; every other line stays.
func (p *planner) writeMaster(m *contentline.Component, sr *series, title, loc, sig string, first model.Date) {
	start := p.dt("DTSTART", first, sr.time)
	m.Set(start)
	m.Remove(func(l *contentline.Line) bool { return l.Name == "DURATION" })
	m.Set(p.dt("DTEND", first, model.TimeOf(sr.time.Minutes()+sr.minutes)))
	if sr.single {
		m.Remove(func(l *contentline.Line) bool { return l.Name == "RRULE" })
	} else {
		days := make([]string, 0, len(sr.weekdays))
		for _, wd := range sr.weekdays {
			days = append(days, byDay[wd%7])
		}
		rule := "FREQ=WEEKLY;BYDAY=" + strings.Join(days, ",")
		if sr.end != "" {
			until := time.Date(sr.end.Day().Year(), sr.end.Day().Month(), sr.end.Day().Day(), 23, 59, 59, 0, p.zone)
			rule += ";UNTIL=" + until.UTC().Format("20060102T150405Z")
		}
		m.Set(contentline.NewLine("RRULE", rule))
	}
	m.Set(contentline.NewTextLine("SUMMARY", title))
	if loc != "" {
		m.Set(contentline.NewTextLine("LOCATION", loc))
	} else {
		m.Remove(func(l *contentline.Line) bool { return l.Name == "LOCATION" })
	}
	if sr.by != "" {
		m.Set(contentline.NewLine(props.PropFor, sr.by))
	} else {
		m.Remove(func(l *contentline.Line) bool { return l.Name == props.PropFor })
	}
	m.Set(contentline.NewLine(props.PropHandoff, strings.ToUpper(sr.kind)))
	m.Set(contentline.NewLine(props.PropChildren, strings.Join(sr.children, ",")))
	plan := contentline.NewLine(props.PropCarePlan, strings.Join(sr.legs, ","))
	plan.SetParam(props.ParamWritten, sig)
	m.Set(plan)
}

var byDay = [7]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// adoptMarks writes care's changes of one day (a person or a time in a mark) onto that day's occurrence, or onto the
// split event that holds the leg. When the marks of a day name a person or time for only some of the occurrence's
// legs (one child's pick-up given to Oma), those legs are split off into an event of their own. It returns the marks it
// wrote, to be emptied of their person and time once the events are stored.
func (p *planner) adoptMarks(byLeg legIndex) []model.Mark {
	type day struct {
		t *target
		d model.Date
	}
	type change struct {
		m     model.Mark
		tmpls []string
	}
	perDay := map[day][]*change{}
	var days []day
	var done []model.Mark
	for _, m := range p.w.In.Marks {
		if !m.PersonSet && m.Time == "" {
			continue
		}
		tmpl, d := legTemplate(m.Leg)
		if sp := p.splitHolding(tmpl, d); sp != nil {
			p.applyMark(sp.master, d, m, sp.length(p))
			done = append(done, m)
			continue
		}
		t := byLeg.at(tmpl, d)
		if t == nil || !t.dates[d] || t.gone[d] || !containsStr(t.eff(d), tmpl) {
			continue
		}
		k := day{t, d}
		if _, ok := perDay[k]; !ok {
			days = append(days, k)
		}
		// The same person and time on several legs is one change.
		var same *change
		for _, c := range perDay[k] {
			if c.m.PersonSet == m.PersonSet && c.m.Person == m.Person && c.m.Time == m.Time {
				same = c
			}
		}
		if same == nil {
			same = &change{m: m}
			perDay[k] = append(perDay[k], same)
		}
		same.tmpls = append(same.tmpls, tmpl)
		done = append(done, m)
	}
	for _, k := range days {
		t, d, changes := k.t, k.d, perDay[k]
		if len(changes) == 1 && len(changes[0].tmpls) >= len(t.eff(d)) {
			p.applyMark(p.occurrence(t, d), d, changes[0].m, t.dur)
			continue
		}
		for _, c := range changes {
			sort.Strings(c.tmpls)
			sp := p.split(t, d, c.tmpls, p.occurrence(t, d))
			p.applyMark(sp.master, d, c.m, sp.length(p))
		}
	}
	return done
}

// occurrence is the series' component for a date: the master of a one-day series, else the day's override, made from
// the master when there is none yet.
func (p *planner) occurrence(t *target, d model.Date) *contentline.Component {
	if t.sr.single {
		return t.master
	}
	if c := t.ones[d]; c != nil {
		return c
	}
	c := t.master.Clone()
	c.Remove(func(l *contentline.Line) bool { return l.Name == "RRULE" || l.Name == "RDATE" || l.Name == "EXDATE" })
	c.Set(p.dt("RECURRENCE-ID", d, t.clock))
	p.setTimes(c, d, t.clock, t.dur)
	t.ones[d] = c
	return c
}

// applyMark writes a mark's person and time onto a component.
func (p *planner) applyMark(c *contentline.Component, d model.Date, m model.Mark, length time.Duration) {
	if m.PersonSet {
		var l *contentline.Line
		if m.Person != "" {
			l = contentline.NewLine(props.PropFor, m.Person)
		}
		setFor(c, l)
	}
	if m.Time != "" && validTime(m.Time) {
		p.setTimes(c, d, m.Time, length)
	}
}

// finish writes each day's children (plansplit.go), puts the overrides back in date order and writes the deleted
// days and the auto lines.
func (p *planner) finish(t *target) {
	p.writeParts(t)
	dates := make([]model.Date, 0, len(t.ones))
	for d := range t.ones {
		dates = append(dates, d)
	}
	sort.Slice(dates, func(i, j int) bool { return dates[i] < dates[j] })
	for _, d := range dates {
		t.root.AddChild(t.ones[d])
	}
	if t.sr.single {
		return
	}
	var gone []model.Date
	for d := range t.gone {
		gone = append(gone, d)
	}
	sort.Slice(gone, func(i, j int) bool { return gone[i] < gone[j] })
	if l := p.exdate(gone, t.clock); l != nil {
		t.master.Add(l)
	}
	sort.Slice(t.skip, func(i, j int) bool { return t.skip[i] < t.skip[j] })
	if l := p.exdate(t.skip, t.clock); l != nil {
		l.SetParam(props.ParamAuto, props.AutoCare)
		t.master.Add(l)
	}
}

func (p *planner) exdate(dates []model.Date, clock model.Time) *contentline.Line {
	if len(dates) == 0 {
		return nil
	}
	vals := make([]string, 0, len(dates))
	for _, d := range dates {
		vals = append(vals, local(d, clock))
	}
	l := contentline.NewLine("EXDATE", strings.Join(vals, ","))
	l.SetParam("TZID", p.tzid)
	return l
}

// span is the master's start time and length (the default when it has no end).
func (p *planner) span(root, m *contentline.Component) (model.Time, time.Duration) {
	st := m.Get("DTSTART")
	ts, _, _, err := recur.DateTime(st, root, p.zone)
	if err != nil || len(ts) == 0 {
		return "00:00", defaultLength
	}
	start := ts[0].In(p.zone)
	dur := defaultLength
	if en := m.Get("DTEND"); en != nil {
		if es, _, _, err := recur.DateTime(en, root, p.zone); err == nil && len(es) > 0 && es[0].After(start) {
			dur = es[0].Sub(start)
		}
	}
	return model.Time(start.Format("15:04")), dur
}

func (p *planner) setTimes(c *contentline.Component, d model.Date, clock model.Time, dur time.Duration) {
	c.Set(p.dt("DTSTART", d, clock))
	c.Remove(func(l *contentline.Line) bool { return l.Name == "DURATION" })
	end := time.Date(d.Day().Year(), d.Day().Month(), d.Day().Day(), clock.Minutes()/60, clock.Minutes()%60, 0, 0, p.zone).Add(dur)
	l := contentline.NewLine("DTEND", end.Format("20060102T150405"))
	l.SetParam("TZID", p.tzid)
	c.Set(l)
}

func (p *planner) dt(name string, d model.Date, clock model.Time) *contentline.Line {
	l := contentline.NewLine(name, local(d, clock))
	l.SetParam("TZID", p.tzid)
	return l
}

// title is "Pick up Nina", "Drop off Nina and Tim".
func (p *planner) title(kind string, children []string) string {
	names := make([]string, 0, len(children))
	for _, c := range children {
		if n := p.short[c]; n != "" {
			names = append(names, n)
		}
	}
	verb := "Pick up "
	if kind == "drop" {
		verb = "Drop off "
	}
	return verb + andList(names)
}

func (p *planner) location(sr *series) string {
	if sr.where != "" {
		return sr.where
	}
	return p.places[sr.place]
}

func local(d model.Date, t model.Time) string {
	return strings.ReplaceAll(string(d), "-", "") + "T" + strings.ReplaceAll(string(t), ":", "") + "00"
}

func setFor(c *contentline.Component, l *contentline.Line) {
	if l == nil {
		c.Remove(func(x *contentline.Line) bool { return x.Name == props.PropFor })
		return
	}
	c.Set(contentline.NewLine(props.PropFor, l.Value))
}

func masterOf(root *contentline.Component) *contentline.Component {
	for _, ch := range root.Children {
		if ch.Name == "VEVENT" && ch.Get("RECURRENCE-ID") == nil {
			return ch
		}
	}
	return nil
}

func sortedList(l *contentline.Line) []string {
	if l == nil {
		return nil
	}
	var out []string
	for _, v := range l.TextList() {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

// clearAdopted empties the adopted marks of their person and time; a mark with nothing left goes.
func clearAdopted(app core.App, marks []model.Mark) error {
	for _, m := range marks {
		recs := []*core.Record{}
		if err := app.RecordQuery(tMarks).AndWhere(dbx.NewExp("`leg` = {:leg}", dbx.Params{"leg": m.Leg})).All(&recs); err != nil {
			return fmt.Errorf("read mark %s: %w", m.Leg, err)
		}
		for _, rec := range recs {
			if rec.GetString("state") == "" {
				if err := app.Delete(rec); err != nil {
					return fmt.Errorf("delete mark %s: %w", m.Leg, err)
				}
				continue
			}
			rec.Set("by", "")
			rec.Set("time", "")
			if err := app.Save(rec); err != nil {
				return fmt.Errorf("save mark %s: %w", m.Leg, err)
			}
		}
	}
	return nil
}

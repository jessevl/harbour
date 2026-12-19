// @file plansplit.go
// @description Siblings on one item, and the days they part: a series carries all the children who share a
// drop-off or pick-up; on a day some of them are not in it (sick, a closure for one group, a stored pick-up that ends
// one child's day) that day's occurrence lists only the others (X-HARBOUR-CARE-PLAN;X-PART, its children and title);
// and when one child's handoff is given to someone else or moved on its own that day, its legs go to a split event
// (a single event with X-HARBOUR-CARE-PLAN;X-SPLIT=<date>) that the next runs keep while the date and the legs exist.
// Used by: plansync.go (SyncPlanEvents).
package care

import (
	"sort"
	"strings"
	"time"

	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/props"
)

// splitEvent is a single event holding some legs of a series on one day.
type splitEvent struct {
	uid, href    string
	root, master *contentline.Component
	date         model.Date
	legs         []string // templates, sorted
	t            *target  // the series it was split from
}

// readSplit reads a stored split event; nil when the event is not one.
func (p *planner) readSplit(uid, href string, root, master *contentline.Component) *splitEvent {
	l := master.Get(props.PropCarePlan)
	if l == nil {
		return nil
	}
	d, ok := l.Param(props.ParamSplit)
	if !ok {
		return nil
	}
	var legs []string
	for _, v := range l.TextList() {
		if v = strings.TrimSpace(v); v != "" {
			legs = append(legs, v)
		}
	}
	sort.Strings(legs)
	return &splitEvent{uid: uid, href: href, root: root, master: master, date: model.Date(d), legs: legs}
}

// keepSplits keeps the stored split events whose legs still happen on their day, all in one series; the others go.
func (p *planner) keepSplits(old []*splitEvent, byLeg legIndex) {
	for _, sp := range old {
		if len(sp.legs) == 0 {
			continue
		}
		t := byLeg.at(sp.legs[0], sp.date)
		if t == nil || !t.dates[sp.date] {
			continue
		}
		ok := true
		for _, l := range sp.legs {
			ok = ok && byLeg.at(l, sp.date) == t && containsStr(t.present[sp.date], l) && !t.splits[sp.date][l]
		}
		if ok {
			p.register(sp, t)
		}
	}
}

func (p *planner) register(sp *splitEvent, t *target) {
	sp.t = t
	p.splits[sp.uid] = sp
	if t.splits[sp.date] == nil {
		t.splits[sp.date] = map[string]bool{}
	}
	for _, l := range sp.legs {
		t.splits[sp.date][l] = true
	}
}

// splitHolding is the split event that holds a leg on a date, if any.
func (p *planner) splitHolding(tmpl string, d model.Date) *splitEvent {
	for _, sp := range p.splits {
		if sp.date == d && containsStr(sp.legs, tmpl) {
			return sp
		}
	}
	return nil
}

// split takes legs of a series off one day into a split event made from the day's component (its time and person).
func (p *planner) split(t *target, d model.Date, tmpls []string, from *contentline.Component) *splitEvent {
	uid := splitUID(d, tmpls)
	if sp := p.splits[uid]; sp != nil {
		return sp
	}
	root := contentline.NewComponent("VCALENDAR")
	root.Add(contentline.NewLine("VERSION", "2.0"))
	root.Add(contentline.NewLine("PRODID", planProdID))
	m := from.Clone()
	m.Remove(func(l *contentline.Line) bool {
		return l.Name == "RECURRENCE-ID" || l.Name == "RRULE" || l.Name == "RDATE" || l.Name == "EXDATE"
	})
	m.Set(contentline.NewTextLine("UID", uid))
	plan := contentline.NewLine(props.PropCarePlan, strings.Join(tmpls, ","))
	plan.SetParam(props.ParamSplit, string(d))
	m.Set(plan)
	root.AddChild(m)
	sp := &splitEvent{uid: uid, href: uid + ".ics", root: root, master: m, date: d, legs: append([]string(nil), tmpls...)}
	p.register(sp, t)
	return sp
}

// splitFromOneOff makes a split event from a person's change to an old series that now covers only some of a
// regrouped series' children that day (a household's per-child events becoming sibling items). A change that says
// nothing the new series does not already say is dropped.
func (p *planner) splitFromOneOff(one *oneOff, t *target, covered []string) {
	cur := one.comp.Get(props.PropFor)
	who := ""
	if cur != nil {
		who = cur.Value
	}
	master := ""
	if l := t.master.Get(props.PropFor); l != nil {
		master = l.Value
	}
	if !one.moved && !one.resized && (who == one.oldFor || who == master) {
		return
	}
	sp := p.split(t, one.date, covered, one.comp)
	if !one.moved {
		p.setTimes(sp.master, one.date, t.clock, t.dur)
	}
}

// finishSplit writes a split event's children and title.
func (p *planner) finishSplit(sp *splitEvent) {
	children := sp.t.sr.childrenOf(sp.legs)
	sp.master.Set(contentline.NewLine(props.PropChildren, strings.Join(children, ",")))
	sp.master.Set(contentline.NewTextLine("SUMMARY", p.title(sp.t.sr.kind, children)))
}

// length is how long a split event lasts.
func (sp *splitEvent) length(p *planner) time.Duration {
	if _, l, ok := p.extent(sp.root, sp.master); ok {
		return l
	}
	return defaultLength
}

// eff lists the templates of a day that the series' own occurrence does: those that happen, less those split off.
func (t *target) eff(d model.Date) []string {
	var out []string
	for _, l := range t.present[d] {
		if !t.splits[d][l] {
			out = append(out, l)
		}
	}
	return out
}

// legsOfChildren lists the templates whose children are all among the given ones.
func (t *target) legsOfChildren(tmpls, children []string) []string {
	var out []string
	for _, l := range tmpls {
		all := len(t.sr.legChildren[l]) > 0
		for _, c := range t.sr.legChildren[l] {
			all = all && containsStr(children, c)
		}
		if all {
			out = append(out, l)
		}
	}
	return out
}

// writeParts gives each day's occurrence the children it really has: the whole series' (no part line), some of them
// (an override with X-PART, its children and title), or none (the day is skipped, its split events hold the legs).
func (p *planner) writeParts(t *target) {
	dates := make([]model.Date, 0, len(t.dates))
	for d := range t.dates {
		dates = append(dates, d)
	}
	sort.Slice(dates, func(i, j int) bool { return dates[i] < dates[j] })
	for _, d := range dates {
		eff := t.eff(d)
		children := t.sr.childrenOf(eff)
		if t.sr.single {
			if len(children) > 0 {
				p.setChildren(t.master, t.sr.kind, children)
			}
			continue
		}
		if len(eff) == 0 {
			delete(t.ones, d)
			if !t.gone[d] {
				t.skip = append(t.skip, d)
			}
			continue
		}
		if len(children) == len(t.sr.children) {
			if c := t.ones[d]; c != nil && isPart(c) {
				c.Remove(func(l *contentline.Line) bool { return l.Name == props.PropCarePlan })
				p.setChildren(c, t.sr.kind, t.sr.children)
				if p.plain(t, d, c) {
					delete(t.ones, d)
				}
			}
			continue
		}
		if t.gone[d] {
			continue
		}
		c := p.occurrence(t, d)
		line := contentline.NewLine(props.PropCarePlan, strings.Join(eff, ","))
		line.SetParam(props.ParamPart, "TRUE")
		c.Set(line)
		p.setChildren(c, t.sr.kind, children)
	}
}

func (p *planner) setChildren(c *contentline.Component, kind string, children []string) {
	c.Set(contentline.NewLine(props.PropChildren, strings.Join(children, ",")))
	c.Set(contentline.NewTextLine("SUMMARY", p.title(kind, children)))
}

func isPart(c *contentline.Component) bool {
	if l := c.Get(props.PropCarePlan); l != nil {
		_, ok := l.Param(props.ParamPart)
		return ok
	}
	return false
}

// plain reports whether an override says nothing its master does not: the master's time, length and person.
func (p *planner) plain(t *target, d model.Date, c *contentline.Component) bool {
	start, length, ok := p.extent(t.root, c)
	if !ok || start.In(p.zone).Format("20060102T150405") != local(d, t.clock) || length != t.dur || c.Get("STATUS") != nil {
		return false
	}
	return forOf(c) == forOf(t.master)
}

func forOf(c *contentline.Component) string {
	if l := c.Get(props.PropFor); l != nil {
		return l.Value
	}
	return ""
}

// legIndex finds the series of a template on a date: a template is in one series per stretch of dates.
type legIndex map[string][]*target

func (ix legIndex) add(t *target) {
	for _, l := range t.sr.legs {
		ix[l] = append(ix[l], t)
	}
}

func (ix legIndex) at(tmpl string, d model.Date) *target {
	for _, t := range ix[tmpl] {
		if t.dates[d] {
			return t
		}
	}
	return nil
}

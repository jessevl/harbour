// @file planaway.go
// @description Away days on the plan's handoff events: from today on, an occurrence whose person is away that
// day (a helper or an adult) is written without X-HARBOUR-FOR, so the Family calendar says "Who?" as care does, with
// the person kept in X-HARBOUR-AWAY; when the away days go, the person is put back. Someone who takes the day
// meanwhile ends it: their name stays and the mark goes.
// Used by: plansync.go (SyncPlanEvents, after the day marks are written).
//
// Days before today are left as they were written: a handoff that happened stays with whoever did it.
package care

import (
	"strings"

	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/props"
)

// awayOn reports whether the person has away days covering the date.
func (p *planner) awayOn(person string, d model.Date) bool {
	for _, a := range p.w.In.HelperAway {
		if d >= a.From && d <= a.To && containsStr(a.Helpers, person) {
			return true
		}
	}
	return false
}

// applyAway takes away people off the series' occurrences from today on, and puts back those whose days are over.
func (p *planner) applyAway(t *target, today model.Date) {
	for d := range t.dates {
		if t.gone[d] {
			continue
		}
		var c *contentline.Component
		switch {
		case t.sr.single:
			c = t.master
		case t.ones[d] != nil:
			c = t.ones[d]
		}
		who := forOf(t.master)
		if c != nil {
			who = forOf(c)
		}
		if who != "" && d >= today && p.awayOn(who, d) {
			if c == nil {
				c = p.occurrence(t, d)
			}
			takeOff(c, who)
			continue
		}
		if c != nil {
			p.putBack(c, d, today)
		}
	}
}

// applyAwaySplit does the same for a split event, which holds one day.
func (p *planner) applyAwaySplit(sp *splitEvent, today model.Date) {
	if who := forOf(sp.master); who != "" && sp.date >= today && p.awayOn(who, sp.date) {
		takeOff(sp.master, who)
		return
	}
	p.putBack(sp.master, sp.date, today)
}

// putBack ends an away mark from today on: the person returns when they are no longer away, and the mark simply goes
// when someone else took the day. A past day keeps what it says.
func (p *planner) putBack(c *contentline.Component, d model.Date, today model.Date) {
	l := c.Get(props.PropAway)
	if l == nil || d < today {
		return
	}
	was := strings.TrimSpace(l.Value)
	if forOf(c) == "" && was != "" && p.awayOn(was, d) {
		return
	}
	c.Remove(func(x *contentline.Line) bool { return x.Name == props.PropAway })
	if forOf(c) == "" && was != "" {
		setFor(c, contentline.NewLine(props.PropFor, was))
	}
}

// takeOff removes the person from an occurrence and remembers them.
func takeOff(c *contentline.Component, who string) {
	setFor(c, nil)
	c.Set(contentline.NewLine(props.PropAway, who))
}

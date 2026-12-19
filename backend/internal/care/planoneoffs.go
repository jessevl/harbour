// @file planoneoffs.go
// @description People's one-off changes to the plan's handoff events: reading the stored events and taking
// their overrides and deleted days off the series (readExisting), and giving each back to a series on the next run
// (attach, rekey): its own while its date exists, else the regrouped series of the same kind that has that day, or a
// split event when it covers only some of the children (plansplit.go). An occurrence a person resized keeps its
// length; one that was not follows the rule's length.
// Used by: plansync.go (SyncPlanEvents).
package care

import (
	"context"
	"fmt"
	"strings"
	"time"

	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/recur"
)

// readExisting reads the plan's events (split events included, by UID) and takes every one-off change off the series
// into the pool; the split events are also returned on their own.
func (p *planner) readExisting(ctx context.Context, famID string) (map[string]*planEvent, []*oneOff, []*splitEvent, error) {
	objs, err := p.s.store.List(ctx, famID, true)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list the family calendar: %w", err)
	}
	out := map[string]*planEvent{}
	var pool []*oneOff
	var splits []*splitEvent
	for _, o := range objs {
		if o.Deleted || !strings.HasPrefix(o.UID, planUIDPrefix) {
			continue
		}
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue
		}
		master := masterOf(root)
		if master == nil {
			continue
		}
		ev := &planEvent{href: o.Href, root: root, master: master}
		out[o.UID] = ev
		if sp := p.readSplit(o.UID, o.Href, root, master); sp != nil {
			splits = append(splits, sp)
			continue
		}
		kind, oldFor := "", ""
		if l := master.Get(props.PropCarePlan); l != nil {
			ev.sig, _ = l.Param(props.ParamWritten)
		}
		if l := master.Get(props.PropHandoff); l != nil {
			kind = strings.ToLower(strings.TrimSpace(l.Value))
		}
		children := sortedList(master.Get(props.PropChildren))
		if l := master.Get(props.PropFor); l != nil {
			oldFor = l.Value
		}
		_, masterLen := p.span(root, master)
		// Overrides.
		for _, ch := range append([]*contentline.Component(nil), root.Children...) {
			rid := ch.Get("RECURRENCE-ID")
			if ch.Name != "VEVENT" || rid == nil {
				continue
			}
			ts, _, _, err := recur.DateTime(rid, root, p.zone)
			root.RemoveChild(ch)
			if err != nil || len(ts) == 0 {
				continue
			}
			one := &oneOff{uid: o.UID, date: model.DateOf(ts[0].In(p.zone)), comp: ch, kind: kind, children: children, oldFor: oldFor}
			if own := sortedList(ch.Get(props.PropChildren)); len(own) > 0 {
				one.children = own
			}
			if start, length, ok := p.extent(root, ch); ok {
				one.moved = !start.Equal(ts[0])
				one.resized = length != masterLen
			}
			pool = append(pool, one)
		}
		// Deleted days, and the auto lines, which are written again.
		for _, l := range master.All("EXDATE") {
			if v, ok := l.Param(props.ParamAuto); ok {
				if strings.EqualFold(v, props.AutoCare) {
					master.Remove(func(x *contentline.Line) bool { return x == l })
				}
				continue
			}
			ts, _, _, err := recur.DateTime(l, root, p.zone)
			if err != nil {
				continue
			}
			master.Remove(func(x *contentline.Line) bool { return x == l })
			for _, t := range ts {
				pool = append(pool, &oneOff{uid: o.UID, date: model.DateOf(t.In(p.zone)), kind: kind, children: children})
			}
		}
	}
	return out, pool, splits, nil
}

// extent is a component's start and length; ok is false when it has no start.
func (p *planner) extent(root, c *contentline.Component) (time.Time, time.Duration, bool) {
	st := c.Get("DTSTART")
	if st == nil {
		return time.Time{}, 0, false
	}
	ss, _, _, err := recur.DateTime(st, root, p.zone)
	if err != nil || len(ss) == 0 {
		return time.Time{}, 0, false
	}
	length := defaultLength
	if en := c.Get("DTEND"); en != nil {
		if es, _, _, err := recur.DateTime(en, root, p.zone); err == nil && len(es) > 0 && es[0].After(ss[0]) {
			length = es[0].Sub(ss[0])
		}
	}
	return ss[0], length, true
}

// attach gives each one-off change back to a series: its own when the date is still one of its days, else a series of
// the same kind with that day whose children on it are among the change's (a plan change from a date on, siblings
// regrouped; each such series gets it). A change that covers only some of a series' children that day becomes a split
// event for them (plansplit.go); anything else is dropped.
func (p *planner) attach(pool []*oneOff, targets []*target, byUID map[string]*target) {
	place := func(one *oneOff, t *target) bool {
		if !t.dates[one.date] || t.ones[one.date] != nil || t.gone[one.date] {
			return false
		}
		if one.comp == nil {
			t.gone[one.date] = true
		} else {
			t.ones[one.date] = p.rekey(one, t)
		}
		one.used = true
		return true
	}
	for _, one := range pool {
		if t := byUID[one.uid]; t != nil {
			place(one, t)
		}
	}
	for _, one := range pool {
		if one.used {
			continue
		}
		for _, t := range targets {
			if t.sr.kind != one.kind || !t.dates[one.date] {
				continue
			}
			eff := t.eff(one.date)
			covered := t.legsOfChildren(eff, one.children)
			if len(covered) == 0 {
				continue
			}
			if len(covered) == len(eff) {
				place(one, t)
			} else if one.comp != nil {
				p.splitFromOneOff(one, t, covered)
			}
			// No break: siblings who parted after a plan change each keep the change in their own series.
		}
	}
}

// rekey fits an override to a series: its UID and RECURRENCE-ID, its start when it was not moved, its length when it
// was not resized (a new length in the plan reaches it), its person when it had the master's.
func (p *planner) rekey(one *oneOff, t *target) *contentline.Component {
	c := one.comp
	rid := p.dt("RECURRENCE-ID", one.date, t.clock)
	if old := c.Get("RECURRENCE-ID"); old == nil || old.Value != rid.Value || one.uid != t.uid {
		c = c.Clone()
		c.Set(contentline.NewTextLine("UID", t.uid))
		c.Set(rid)
		if one.uid != t.uid {
			// Into another series: its children, title and place (writeParts sets the day's own children again).
			c.Remove(func(l *contentline.Line) bool { return l.Name == props.PropCarePlan || l.Name == "LOCATION" })
			p.setChildren(c, t.sr.kind, t.sr.children)
			if l := t.master.Get("LOCATION"); l != nil {
				c.Set(contentline.NewTextLine("LOCATION", l.Text()))
			}
		}
		if !one.moved {
			p.setTimes(c, one.date, t.clock, t.dur)
		}
		if cur := c.Get(props.PropFor); (cur == nil && one.oldFor == "") || (cur != nil && cur.Value == one.oldFor) {
			setFor(c, t.master.Get(props.PropFor))
		}
	}
	if !one.resized {
		if start, length, ok := p.extent(t.root, c); ok && length != t.dur {
			p.setTimes(c, one.date, model.Time(start.In(p.zone).Format("15:04")), t.dur)
		}
	}
	return c
}

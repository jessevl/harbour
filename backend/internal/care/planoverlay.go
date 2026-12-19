// @file planoverlay.go
// @description Reading the plan's handoff events back: each occurrence of an event the plan wrote on the Family
// calendar gives its legs that day's person (X-HARBOUR-FOR, none for "Who?") and time, and a day a person deleted
// leaves the legs out, so the care day panel and the sick sheet say what the calendar says.
// Also the calendar's PlanResolver ("From Nina's care plan").
// Used by: load.go (every read), internal/server (calendar.SetPlanResolver(care.PlanOf)).
package care

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/recur"
)

// PlanOf tells whether an event component was written by the care plan, for which children, and the leg keys of its
// occurrence on a date (from the component's own legs: an occurrence with X-PART lists that day's).
func PlanOf(c *contentline.Component, date string) (children, legs []string, ok bool) {
	if c == nil || c.Get(props.PropCarePlan) == nil {
		return nil, nil, false
	}
	if l := c.Get(props.PropChildren); l != nil {
		for _, v := range l.TextList() {
			if v = strings.TrimSpace(v); v != "" {
				children = append(children, v)
			}
		}
	}
	for _, t := range c.Get(props.PropCarePlan).TextList() {
		if t = strings.TrimSpace(t); t != "" {
			legs = append(legs, legKey(t, model.Date(date)))
		}
	}
	return children, legs, true
}

// overlayPlan merges the plan events' occurrences in [from, to] into the marks: person and time from the event,
// the mark's state (asked, yes, done) kept.
func (s *Service) overlayPlan(ctx context.Context, w *World, from, to model.Date) error {
	if s.store == nil {
		return nil
	}
	fam, err := s.store.CollectionBySlug(ctx, "", "calendar", "family")
	if errors.Is(err, calstore.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	lo := time.Date(from.Day().Year(), from.Day().Month(), from.Day().Day(), 0, 0, 0, 0, w.Zone)
	hi := time.Date(to.Day().Year(), to.Day().Month(), to.Day().Day(), 0, 0, 0, 0, w.Zone).AddDate(0, 0, 1)
	objs, err := s.store.Window(ctx, []string{fam.ID}, lo, hi)
	if err != nil {
		return fmt.Errorf("read the plan's events: %w", err)
	}
	over := map[string]model.Mark{}
	var order []string
	set := func(m model.Mark) {
		if _, ok := over[m.Leg]; !ok {
			order = append(order, m.Leg)
		}
		over[m.Leg] = m
	}
	// Split events go last: their legs win over the series they were split from (plansplit.go).
	type planObj struct{ root, master *contentline.Component }
	var series, splits []planObj
	for _, o := range objs {
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue
		}
		master := masterOf(root)
		if master == nil || master.Get(props.PropCarePlan) == nil {
			continue
		}
		if _, split := master.Get(props.PropCarePlan).Param(props.ParamSplit); split {
			splits = append(splits, planObj{root, master})
		} else {
			series = append(series, planObj{root, master})
		}
	}
	for _, po := range append(series, splits...) {
		root, master := po.root, po.master
		tmpls := master.Get(props.PropCarePlan).TextList()
		inside := func(d model.Date) bool { return d >= from && d <= to }
		insts, err := recur.Expand(root, recur.Options{From: lo, To: hi, Display: w.Zone})
		if err != nil {
			continue
		}
		for _, in := range insts {
			orig := in.Start
			if !in.RecurrenceID.IsZero() {
				orig = in.RecurrenceID
			}
			d := model.DateOf(orig.In(w.Zone))
			if !inside(d) {
				continue
			}
			// An occurrence that lists its own legs (X-PART) does only those that day.
			legs := tmpls
			if own := in.Component.Get(props.PropCarePlan); own != nil && in.Component != master {
				legs = own.TextList()
			}
			for _, t := range legs {
				leg := legKey(strings.TrimSpace(t), d)
				if in.Cancelled {
					set(model.Mark{Leg: leg, State: model.MarkGone})
					continue
				}
				m := model.Mark{Leg: leg, PersonSet: true, Time: model.Time(in.Start.In(w.Zone).Format("15:04"))}
				if l := in.Component.Get(props.PropFor); l != nil {
					if who := l.TextList(); len(who) > 0 {
						m.Person = strings.TrimSpace(who[0])
					}
				}
				set(m)
			}
		}
		// A day a person deleted (an EXDATE care did not write).
		for _, l := range master.All("EXDATE") {
			if _, auto := l.Param(props.ParamAuto); auto {
				continue
			}
			ts, _, _, err := recur.DateTime(l, root, w.Zone)
			if err != nil {
				continue
			}
			for _, ts := range ts {
				if d := model.DateOf(ts.In(w.Zone)); inside(d) {
					for _, t := range tmpls {
						set(model.Mark{Leg: legKey(strings.TrimSpace(t), d), State: model.MarkGone})
					}
				}
			}
		}
	}
	if len(over) == 0 {
		return nil
	}
	for i := range w.In.Marks {
		m := &w.In.Marks[i]
		o, ok := over[m.Leg]
		if !ok {
			continue
		}
		delete(over, m.Leg)
		if o.State == model.MarkGone {
			m.State = model.MarkGone
			continue
		}
		m.Person, m.PersonSet, m.Time = o.Person, true, o.Time
	}
	for _, leg := range order {
		if m, ok := over[leg]; ok {
			w.In.Marks = append(w.In.Marks, m)
		}
	}
	return nil
}

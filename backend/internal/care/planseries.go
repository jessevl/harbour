// @file planseries.go
// @description The plan's drop-offs and pick-ups as series: siblings share one item ("Pick up Nina and Tim")
// when the same person drops off or picks them up at the same place, time and length; one weekly series per such item
// and stretch of dates with the same children, one per stored handoff, and one single day per one-off change that
// brings a handoff. Also the leg keys of a series on a date, and the days on which the care really happens.
// Used by: plansync.go (writing the events), plansplit.go and planoneoffs.go, planoverlay.go (reading them back).
//
// A leg key names its date (`r:<rule>:2026-11-12:pick`, `x:<handoff>:2026-11-11`); a series stores the keys without
// the date (`r:<rule>:pick`, `x:<handoff>`), its "templates". The series' UID is a hash of its templates and its first
// day, so the same rules give the same event; a plan change made "from a date on" ends the old rule and starts a new
// one, which ends the old series (or the siblings' shared stretch) and starts a new one, and the past keeps its shape.
package care

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"harbour/internal/care/engine"
	"harbour/internal/care/model"
)

// planUIDPrefix starts the UID of every event the plan writes; only those are rewritten by the sync.
const planUIDPrefix = "care-plan-"

// series is one drop-off or pick-up the plan writes as an event.
type series struct {
	kind     string // drop or pick
	children []string
	time     model.Time
	minutes  int // the length of each occurrence (the rule's drop or pick minutes)
	by       string
	place    string // the place id, or "" (helpers, home)
	where    string // a one-off's own location ("Sports park West")
	weekdays []int  // 1 Monday to 7 Sunday
	start    model.Date
	end      model.Date // "" is open
	single   bool       // one day only: start
	legs     []string   // templates, sorted
	// legChildren names the children of each template (one for a rule's or override's leg, a stored handoff's list).
	legChildren map[string][]string
}

// uid is the series' UID: the same templates from the same day always give the same event.
func (sr *series) uid() string {
	sum := sha256.Sum256([]byte(strings.Join(sr.legs, ",") + "@" + string(sr.start)))
	return planUIDPrefix + hex.EncodeToString(sum[:8])
}

// sig fingerprints what the plan writes on the master; it changes only when the plan does.
func (sr *series) sig(title, location string) string {
	parts := []string{sr.kind, strings.Join(sr.children, ","), string(sr.time), itoa(sr.minutes), sr.by, string(sr.start), string(sr.end), title, location}
	for _, wd := range sr.weekdays {
		parts = append(parts, itoa(wd))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:4])
}

// pattern lists the dates of the series from lo to hi (both included): its weekdays between its start and end.
func (sr *series) pattern(lo, hi model.Date) []model.Date {
	if sr.single {
		if sr.start >= lo && sr.start <= hi {
			return []model.Date{sr.start}
		}
		return nil
	}
	if sr.start > lo {
		lo = sr.start
	}
	if sr.end != "" && sr.end < hi {
		hi = sr.end
	}
	var out []model.Date
	for d := lo; d <= hi; d = d.AddDays(1) {
		if containsInt(sr.weekdays, d.Weekday()) {
			out = append(out, d)
		}
	}
	return out
}

// legKey is the leg key of a template on a date.
func legKey(tmpl string, d model.Date) string {
	parts := strings.Split(tmpl, ":")
	if len(parts) == 3 {
		return parts[0] + ":" + parts[1] + ":" + string(d) + ":" + parts[2]
	}
	return tmpl + ":" + string(d)
}

// legTemplate splits a leg key into its template and date.
func legTemplate(leg string) (string, model.Date) {
	parts := strings.Split(leg, ":")
	switch len(parts) {
	case 4:
		return parts[0] + ":" + parts[1] + ":" + parts[3], model.Date(parts[2])
	case 3:
		return parts[0] + ":" + parts[1], model.Date(parts[2])
	}
	return "", ""
}

// buildSeries groups the plan's handoffs into series. Drafts bring none; a drop-off at a place that collects the
// children from another (after-school care) is not a leg, as in the engine. Siblings share a series: the legs
// of the same kind, person, place, time and length on a weekday make one item for all the children in them, and the
// weekdays with the same children make one weekly series.
func buildSeries(in *engine.Inputs) []*series {
	places := map[string]*model.Place{}
	for i := range in.Places {
		places[in.Places[i].ID] = &in.Places[i]
	}
	collects := func(place string) bool { p := places[place]; return p != nil && p.CollectsFrom != "" }
	order := map[string]int{}
	for i, c := range in.Children {
		order[c] = i + 1
	}
	byOrder := func(list []string) {
		sort.SliceStable(list, func(i, j int) bool {
			oi, oj := order[list[i]], order[list[j]]
			if oi != oj {
				return oi != 0 && (oj == 0 || oi < oj)
			}
			return list[i] < list[j]
		})
	}
	// The same item on one weekday (or one date): its legs, each with its child and the dates of its rule.
	type itemKey struct {
		kind, by, place, where string
		time                   model.Time
		minutes                int
		weekday                int
		date                   model.Date // a one-off's day
	}
	type itemLeg struct {
		tmpl, child string
		start, end  model.Date
	}
	items := map[itemKey][]itemLeg{}
	var itemOrder []itemKey
	addLeg := func(k itemKey, l itemLeg) {
		if _, ok := items[k]; !ok {
			itemOrder = append(itemOrder, k)
		}
		items[k] = append(items[k], l)
	}
	for _, r := range in.Rules {
		if r.Draft {
			continue
		}
		add := func(kind string, ref *model.HandoffRef) {
			if ref == nil || !validTime(ref.Time) {
				return
			}
			addLeg(itemKey{kind: kind, by: string(ref.By), place: r.Place, time: ref.Time, minutes: ref.Length(), weekday: r.Weekday},
				itemLeg{"r:" + r.ID + ":" + kind, r.Child, r.Start, r.End})
		}
		if !collects(r.Place) {
			add("drop", r.Drop)
		}
		add("pick", r.Pick)
	}
	for _, o := range in.Overrides {
		b := o.Block
		if b == nil || o.State == model.AskAsked {
			continue
		}
		add := func(kind string, ref *model.HandoffRef) {
			if ref == nil || !validTime(ref.Time) {
				return
			}
			addLeg(itemKey{kind: kind, by: string(ref.By), place: b.Place, where: b.Where, time: ref.Time, minutes: ref.Length(), date: o.Date},
				itemLeg{"o:" + o.ID + ":" + kind, o.Child, o.Date, o.Date})
		}
		if !collects(b.Place) {
			add("drop", b.Drop)
		}
		add("pick", b.Pick)
	}
	// An item's stretch of dates with the same children is one segment (a plan change for one child "from a date on"
	// parts the siblings from that date); the weekdays with the same segment make one series.
	type seriesKey struct {
		kind, by, place, where string
		time                   model.Time
		minutes                int
		start, end, date       model.Date
		children               string
	}
	groups := map[seriesKey]*series{}
	var out []*series
	for _, k := range itemOrder {
		legs := items[k]
		var cuts []model.Date
		for _, l := range legs {
			cuts = append(cuts, l.start)
			if l.end != "" {
				cuts = append(cuts, l.end.AddDays(1))
			}
		}
		sort.Slice(cuts, func(i, j int) bool { return cuts[i] < cuts[j] })
		for i, from := range cuts {
			if i > 0 && cuts[i-1] == from {
				continue
			}
			var until model.Date
			for _, c := range cuts[i+1:] {
				if c != from {
					until = c.AddDays(-1)
					break
				}
			}
			var in []itemLeg
			var children []string
			for _, l := range legs {
				if l.start <= from && (l.end == "" || l.end >= from) {
					in = append(in, l)
					if !containsStr(children, l.child) {
						children = append(children, l.child)
					}
				}
			}
			if len(in) == 0 {
				continue
			}
			byOrder(children)
			sk := seriesKey{k.kind, k.by, k.place, k.where, k.time, k.minutes, from, until, k.date, strings.Join(children, ",")}
			g := groups[sk]
			if g == nil {
				g = &series{kind: k.kind, children: children, time: k.time, minutes: k.minutes, by: k.by, place: k.place, where: k.where,
					start: from, end: until, legChildren: map[string][]string{}}
				if k.date != "" {
					g.single, g.start, g.end = true, k.date, k.date
				}
				groups[sk] = g
				out = append(out, g)
			}
			wd := k.weekday
			if k.date != "" {
				wd = k.date.Weekday()
			}
			if !containsInt(g.weekdays, wd) {
				g.weekdays = append(g.weekdays, wd)
			}
			for _, l := range in {
				if !containsStr(g.legs, l.tmpl) {
					g.legs = append(g.legs, l.tmpl)
				}
				g.legChildren[l.tmpl] = append(g.legChildren[l.tmpl], l.child)
			}
		}
	}
	for _, h := range in.Handoffs {
		if !validTime(h.Time) || (h.Kind != "drop" && h.Kind != "pick") || len(h.Children) == 0 {
			continue
		}
		tmpl := "x:" + h.ID
		children := append([]string(nil), h.Children...)
		byOrder(children)
		sr := &series{kind: h.Kind, children: children, time: h.Time, minutes: model.DefaultHandoffMinutes, by: string(h.By), legs: []string{tmpl},
			legChildren: map[string][]string{tmpl: children}}
		if h.Date != "" {
			sr.single, sr.start, sr.end, sr.weekdays = true, h.Date, h.Date, []int{h.Date.Weekday()}
		} else {
			sr.start, sr.end, sr.weekdays = h.Start, h.End, []int{h.Weekday}
		}
		out = append(out, sr)
	}
	for _, sr := range out {
		sort.Ints(sr.weekdays)
		sort.Strings(sr.legs)
	}
	return out
}

// presence answers which legs the engine has on a date, from the plan alone: rules, one-off changes, stored
// handoffs, closed days and term time, without the marks that change a leg's person or time.
type presence struct {
	in   engine.Inputs
	days map[model.Date]map[string]bool
}

func newPresence(in *engine.Inputs) *presence {
	p := &presence{in: *in, days: map[model.Date]map[string]bool{}}
	// Only the legs matter: marks, asks and events do not change which legs a day has.
	p.in.Marks, p.in.Asks, p.in.Events = nil, nil, nil
	return p
}

func (p *presence) on(d model.Date) map[string]bool {
	if legs, ok := p.days[d]; ok {
		return legs
	}
	legs := map[string]bool{}
	for _, h := range engine.Day(&p.in, d).Handoffs {
		for _, l := range h.Legs {
			legs[l] = true
		}
	}
	p.days[d] = legs
	return legs
}

// present lists the templates of the series whose legs happen on the date, sorted.
func (p *presence) present(sr *series, d model.Date) []string {
	legs := p.on(d)
	var out []string
	for _, t := range sr.legs {
		if legs[legKey(t, d)] {
			out = append(out, t)
		}
	}
	return out
}

// childrenOf lists the children of the templates in the series' order.
func (sr *series) childrenOf(tmpls []string) []string {
	in := map[string]bool{}
	for _, t := range tmpls {
		for _, c := range sr.legChildren[t] {
			in[c] = true
		}
	}
	var out []string
	for _, c := range sr.children {
		if in[c] {
			out = append(out, c)
		}
	}
	return out
}

// splitUID is the UID of the event that takes some legs of a series off one day (a split, plansplit.go).
func splitUID(d model.Date, tmpls []string) string {
	sum := sha256.Sum256([]byte("split:" + string(d) + ":" + strings.Join(tmpls, ",")))
	return planUIDPrefix + hex.EncodeToString(sum[:8])
}

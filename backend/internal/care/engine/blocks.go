// @file blocks.go
// @description How one child's day is built from the plan (care.md "How the week is built", Blocks): the rules that run,
// the ones a closed day, a closure or an absence removes, the
// overrides, the follows chain, and the order.
// Used by: day.go, usage.go, plan.go.
package engine

import (
	"sort"
	"strings"

	"harbour/internal/care/model"
)

// blockRec is a block with what the legs and the panel need beyond its JSON.
type blockRec struct {
	b       model.Block
	drop    *model.HandoffRef
	pick    *model.HandoffRef
	src     string // "r:<rule>" or "o:<override>", the start of its leg keys
	rule    *model.Rule
	ovID    string
	follows bool
}

// childDay is one child on one date.
type childDay struct {
	child  string
	date   model.Date
	blocks []*blockRec
}

// weekIndex is how many weeks the date's week is after the rule's first week; the first week is week A.
func weekIndex(r *model.Rule, d model.Date) int {
	return r.Start.Monday().DaysUntil(d.Monday()) / 7
}

// ruleRuns reports whether a rule gives a block on the date: weekday, dates, and A or B week.
func ruleRuns(r *model.Rule, d model.Date) bool {
	if r.Draft || r.Weekday != d.Weekday() || (r.Start != "" && d < r.Start) || (r.End != "" && d > r.End) {
		return false
	}
	switch r.Weeks {
	case "A":
		return weekIndex(r, d)%2 == 0
	case "B":
		return weekIndex(r, d)%2 != 0
	}
	return true
}

// ruleActive reports whether a rule is in force on the date, whatever its weekday and week.
func ruleActive(r *model.Rule, d model.Date) bool {
	return !r.Draft && (r.Start == "" || d >= r.Start) && (r.End == "" || d <= r.End)
}

func (ix *index) halvesFor(from, to model.Time) []string {
	out := make([]string, 0, 2)
	if from.Minutes() < ix.in.Day.Midday.Minutes() && to.Minutes() > ix.in.Day.Start.Minutes() {
		out = append(out, model.HalfAM)
	}
	if to.Minutes() > ix.in.Day.Midday.Minutes() && from.Minutes() < ix.in.Day.End.Minutes() {
		out = append(out, model.HalfPM)
	}
	return out
}

func (ix *index) ruleBlock(r *model.Rule) *blockRec {
	return &blockRec{
		b: model.Block{
			Child: r.Child, Kind: r.Kind, Place: r.Place, People: nonNil(r.People), From: r.From, To: r.To,
			Halves: nonNil(r.Halves), Rule: model.Opt(r.ID),
		},
		drop: r.Drop, pick: r.Pick, src: "r:" + r.ID, rule: r, follows: r.Follows,
	}
}

func (ix *index) overrideBlock(o model.Override) *blockRec {
	s := o.Block
	halves := nonNil(s.Halves)
	if len(halves) == 0 {
		halves = ix.halvesFor(s.From, s.To)
	}
	state := model.Opt("")
	if ix.ovAsked(o) {
		state = "asked"
	}
	return &blockRec{
		b: model.Block{
			Child: o.Child, Kind: s.Kind, Place: s.Place, People: nonNil(s.People), From: s.From, To: s.To, Halves: halves,
			Label: s.Label, Where: s.Where, Event: model.Opt(s.Event), Override: model.Opt(o.ID), Reason: model.Opt(o.Reason), State: state,
		},
		drop: s.Drop, pick: s.Pick, src: "o:" + o.ID, ovID: o.ID,
	}
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return copyStrings(in)
}

// ovAsked reports whether an override still waits for a helper's answer.
func (ix *index) ovAsked(o model.Override) bool {
	if o.State != model.AskAsked {
		return false
	}
	if a, ok := ix.askByID[o.Ask]; ok && a.State == model.AskYes {
		return false
	}
	return true
}

// termClosed gives the label of the term calendar's closed range holding the date.
func (ix *index) termClosed(d model.Date) (string, bool) {
	for _, r := range ix.in.TermCalendar {
		if r.Contains(d) {
			return r.Label, true
		}
	}
	return "", false
}

// placeClosedDay says whether the place is closed on the date by its calendar, the term calendar or the place it is like
// (closures are separate, see closureOn: they carry a letter and times).
func (ix *index) placeClosedDay(placeID string, d model.Date, depth int) (string, bool) {
	p, ok := ix.place[placeID]
	if !ok || depth > 4 {
		return "", false
	}
	for _, r := range p.Closed.Days {
		if r.Contains(d) {
			return r.Label, true
		}
	}
	if p.Closed.TermCalendar {
		if l, ok := ix.termClosed(d); ok {
			return l, true
		}
	}
	if p.Closed.Like != "" && p.Closed.Like != placeID {
		return ix.placeClosedDay(p.Closed.Like, d, depth+1)
	}
	return "", false
}

// closureOn finds a closure of the place, or of a place it is like, that removes a block between from and to on the date.
func (ix *index) closureOn(placeID string, d model.Date, from, to model.Time) *model.Closure {
	seen := map[string]bool{}
	for id := placeID; id != "" && !seen[id]; {
		seen[id] = true
		if c := ix.ownClosureOn(id, d, from, to); c != nil {
			return c
		}
		p, ok := ix.place[id]
		if !ok {
			break
		}
		id = p.Closed.Like
	}
	return nil
}

// ownClosureOn finds a closure entered for exactly this place.
func (ix *index) ownClosureOn(placeID string, d model.Date, from, to model.Time) *model.Closure {
	for i := range ix.in.Closures {
		c := &ix.in.Closures[i]
		if c.Place != placeID || d < c.From || d > c.To {
			continue
		}
		if c.Times == nil || (from.Minutes() < c.Times.To.Minutes() && c.Times.From.Minutes() < to.Minutes()) {
			return c
		}
	}
	return nil
}

// awayRow finds the away row that holds the person on the date.
func (ix *index) awayRow(person string, d model.Date) *model.Away {
	for i := range ix.in.HelperAway {
		a := &ix.in.HelperAway[i]
		if d >= a.From && d <= a.To && contains(a.Helpers, person) {
			return a
		}
	}
	return nil
}

// allAway returns the away row when every one of the people is away on the date.
func (ix *index) allAway(people []string, d model.Date) *model.Away {
	if len(people) == 0 {
		return nil
	}
	var first *model.Away
	for _, p := range people {
		a := ix.awayRow(p, d)
		if a == nil {
			return nil
		}
		if first == nil {
			first = a
		}
	}
	return first
}

// removed reports whether a closed day, a closure or an absence removes a rule's block on the date.
func (ix *index) removed(r *model.Rule, d model.Date) bool {
	if r.Place != "" {
		if _, ok := ix.placeClosedDay(r.Place, d, 0); ok {
			return true
		}
		if ix.closureOn(r.Place, d, r.From, r.To) != nil {
			return true
		}
	}
	if r.TermOnly {
		if _, ok := ix.termClosed(d); ok {
			return true
		}
	}
	return ix.allAway(r.People, d) != nil
}

// resolve applies the follows chain and orders the blocks: in order of start, a following block starts where the
// previous one ended; a block left with no time is dropped.
func resolve(recs []*blockRec) []*blockRec {
	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].b.From != recs[j].b.From {
			return recs[i].b.From < recs[j].b.From
		}
		return !recs[i].follows && recs[j].follows
	})
	out := make([]*blockRec, 0, len(recs))
	var prev *blockRec
	for _, r := range recs {
		if r.follows && prev != nil {
			r.b.From = prev.b.To
		}
		if r.b.From.Minutes() >= r.b.To.Minutes() {
			continue
		}
		out = append(out, r)
		prev = r
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].b.From < out[j].b.From })
	return out
}

// childDay builds one child's day (cached).
func (ix *index) childDay(child string, d model.Date) *childDay {
	key := dayKey{child, d}
	if cd, ok := ix.days[key]; ok {
		return cd
	}
	cd := &childDay{child: child, date: d}
	var recs []*blockRec
	for _, r := range ix.rules {
		if r.Child != child || !ruleRuns(r, d) {
			continue
		}
		if ix.removed(r, d) {
			continue
		}
		recs = append(recs, ix.ruleBlock(r))
	}
	for _, i := range ix.ovByDate[d] {
		o := ix.overrides[i]
		if o.Child != child {
			continue
		}
		kept := recs[:0]
		for _, r := range recs {
			if contains(o.Replaces, string(r.b.Rule)) || (r.ovID != "" && contains(o.Replaces, r.ovID)) {
				continue
			}
			kept = append(kept, r)
		}
		recs = kept
		if o.Block != nil {
			recs = append(recs, ix.overrideBlock(o))
		}
	}
	cd.blocks = resolve(recs)
	for _, r := range cd.blocks {
		r.b.Key = string(d) + "/" + child + "/" + strings.ReplaceAll(string(r.b.From), ":", "")
	}
	ix.days[key] = cd
	return cd
}

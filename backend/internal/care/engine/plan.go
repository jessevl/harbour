// @file plan.go
// @description The usual week as of a date (care.md "The plan"): a kind per half for each child and weekday, the
// helpers' days, the next away stretch that opens gaps, and the place cards; plus the dates a rule runs on.
// Used by: GET /api/care/plan.
package engine

import (
	"sort"

	"harbour/internal/care/kinds"
	"harbour/internal/care/model"
)

// planBlocks are a child's rule blocks on a weekday of the plan as of a date, follows resolved, with no closed days,
// overrides or absences. variant is "A" or "B" for that week of an A and B plan, "" for every rule.
func (ix *index) planBlocks(child string, weekday int, asOf model.Date, variant string) []*blockRec {
	var recs []*blockRec
	for _, r := range ix.rules {
		if r.Child != child || r.Weekday != weekday || !ruleActive(r, asOf) {
			continue
		}
		if variant != "" && r.Weeks != "" && r.Weeks != "every" && r.Weeks != variant {
			continue
		}
		recs = append(recs, ix.ruleBlock(r))
	}
	return resolve(recs)
}

func (ix *index) usualWeek(child string, asOf model.Date, variant string) []model.UsualDay {
	out := make([]model.UsualDay, 0, 5)
	for _, wd := range ix.weekdays() {
		var u model.UsualDay
		for _, b := range ix.planBlocks(child, wd, asOf, variant) {
			for _, h := range b.b.Halves {
				if h == model.HalfAM && u.AM == "" {
					u.AM = b.b.Kind
				}
				if h == model.HalfPM && u.PM == "" {
					u.PM = b.b.Kind
				}
			}
		}
		if u.AM != "" && u.AM == u.PM {
			u = model.UsualDay{Full: u.AM}
		}
		out = append(out, u)
	}
	return out
}

func (ix *index) careDaysPerWeek(asOf model.Date, variant string) int {
	n := 0
	for _, c := range ix.children {
		for _, wd := range ix.weekdays() {
			for _, b := range ix.planBlocks(c, wd, asOf, variant) {
				if kinds.CountsAsCareDay(b.b.Kind) {
					n++
					break
				}
			}
		}
	}
	return n
}

// helperDayPlan lists each group of helpers' usual days: per weekday and kind of care, the earliest start, the latest end and
// the children sorted by start then household order.
func (ix *index) helperDayPlan(asOf model.Date) []model.HelperDayPlan {
	out := []model.HelperDayPlan{}
	for _, wd := range ix.weekdays() {
		for gi, g := range ix.groups {
			byKind := map[string][]*blockRec{}
			var kindOrder []string
			for _, c := range ix.children {
				for _, b := range ix.planBlocks(c, wd, asOf, "") {
					if isHelperKind(b.b.Kind) && ix.groupOf(b.b.People) == gi {
						if _, ok := byKind[b.b.Kind]; !ok {
							kindOrder = append(kindOrder, b.b.Kind)
						}
						byKind[b.b.Kind] = append(byKind[b.b.Kind], b)
					}
				}
			}
			sort.Strings(kindOrder)
			for _, k := range kindOrder {
				bs := byKind[k]
				e := model.HelperDayPlan{Helpers: copyStrings(g), Weekday: wd, Kind: k, From: bs[0].b.From, To: bs[0].b.To, Children: ix.childrenByStart(bs)}
				for _, b := range bs {
					if b.b.From < e.From {
						e.From = b.b.From
					}
					if b.b.To > e.To {
						e.To = b.b.To
					}
				}
				out = append(out, e)
			}
		}
	}
	return out
}

// closedRanges are the closed ranges of a place: its own days, the term calendar when it follows it, and the place it is like.
func (ix *index) closedRanges(placeID string, depth int) []model.Range {
	p, ok := ix.place[placeID]
	if !ok || depth > 4 {
		return nil
	}
	out := append([]model.Range(nil), p.Closed.Days...)
	if p.Closed.TermCalendar {
		out = append(out, ix.in.TermCalendar...)
	}
	if p.Closed.Like != "" && p.Closed.Like != placeID {
		out = append(out, ix.closedRanges(p.Closed.Like, depth+1)...)
	}
	return out
}

// nextClosed is the place's next closed range that has not ended by the date, including its closures.
func (ix *index) nextClosed(placeID string, asOf model.Date) *model.Range {
	ranges := ix.closedRanges(placeID, 0)
	for _, c := range ix.in.Closures {
		if c.Place == placeID {
			ranges = append(ranges, model.Range{From: c.From, To: c.To, Label: c.Label})
		}
	}
	var best *model.Range
	for i := range ranges {
		r := ranges[i]
		if r.To < asOf {
			continue
		}
		if best == nil || r.From < best.From {
			best = &r
		}
	}
	return best
}

// nextAway finds the next stretch of days helpers are away; an adult's away days are not the helper card's.
func (ix *index) nextAway(asOf model.Date) *model.NextAway {
	for _, a := range ix.awayFrom(asOf) {
		var helpers []string
		for _, p := range a.Helpers {
			if ix.isHelper(p) {
				helpers = append(helpers, p)
			}
		}
		if len(helpers) > 0 {
			return &model.NextAway{Helpers: helpers, From: a.From, To: a.To}
		}
	}
	return nil
}

// awayFrom lists the away stretches that end on or after asOf, by first day, then last day.
func (ix *index) awayFrom(asOf model.Date) []model.Away {
	var out []model.Away
	for _, a := range ix.in.HelperAway {
		if a.To >= asOf {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out
}

// awayList is the plan's Away card: every stretch from asOf on, whoever is away.
func (ix *index) awayList(asOf model.Date) []model.AwayStretch {
	out := []model.AwayStretch{}
	for _, a := range ix.awayFrom(asOf) {
		people := copyStrings(a.Helpers)
		ix.sortByHousehold(people)
		out = append(out, model.AwayStretch{ID: a.ID, People: people, From: a.From, To: a.To})
	}
	return out
}

// Plan builds the usual week as of a date.
func Plan(in *Inputs, asOf model.Date) model.PlanView {
	ix := newIndex(in)
	ab := false
	for _, r := range ix.rules {
		if ruleActive(r, asOf) && (r.Weeks == "A" || r.Weeks == "B") {
			ab = true
		}
	}
	v := model.PlanView{Weeks: model.WeeksEvery, HelperDays: ix.helperDayPlan(asOf), NextAway: ix.nextAway(asOf), Away: ix.awayList(asOf), Places: []model.PlacePlan{}}
	usual := func(variant string) map[string][]model.UsualDay {
		m := map[string][]model.UsualDay{}
		for _, c := range ix.children {
			m[c] = ix.usualWeek(c, asOf, variant)
		}
		return m
	}
	if ab {
		v.Weeks = model.WeeksAB
		v.Usual = map[string]map[string][]model.UsualDay{"A": usual("A"), "B": usual("B")}
		v.CareDaysPerWeek = ix.careDaysPerWeek(asOf, "A")
	} else {
		v.Usual = usual("")
		v.CareDaysPerWeek = ix.careDaysPerWeek(asOf, "")
	}
	for i := range in.Places {
		p := &in.Places[i]
		pp := model.PlacePlan{Place: p.ID, Children: nonNil(p.Children), NextClosed: ix.nextClosed(p.ID, asOf)}
		v.Places = append(v.Places, pp)
	}
	return v
}

// RuleDates lists the dates from..to a rule runs on: its weekday, its dates and its A or B week. Closed days, overrides and
// absences are not applied; this is the rule's own schedule.
func RuleDates(in *Inputs, ruleID string, from, to model.Date) []model.Date {
	out := []model.Date{}
	var rule *model.Rule
	for i := range in.Rules {
		if in.Rules[i].ID == ruleID {
			rule = &in.Rules[i]
		}
	}
	if rule == nil {
		return out
	}
	r := *rule
	r.Draft = false
	for d, i := from, 0; d <= to && i < maxScanDays*2; d, i = d.AddDays(1), i+1 {
		if ruleRuns(&r, d) {
			out = append(out, d)
		}
	}
	return out
}

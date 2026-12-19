// @file day.go
// @description The day and the week (care.md "Reading the week"): every child's blocks, the day's handoffs, the helpers
// row, the status line, and the day panel of each block.
// Used by: the care API (GET /api/care/week, /day) and the Care calendar's projection.
package engine

import (
	"sort"

	"harbour/internal/care/kinds"
	"harbour/internal/care/model"
)

// dayData is a date for all children.
type dayData struct {
	date     model.Date
	recs     []*blockRec
	legs     []*leg
	handoffs []model.Handoff
}

func (ix *index) day(d model.Date) *dayData {
	if dd, ok := ix.whole[d]; ok {
		return dd
	}
	dd := &dayData{date: d}
	for _, c := range ix.children {
		dd.recs = append(dd.recs, ix.childDay(c, d).blocks...)
	}
	dd.legs = ix.legsOn(d, dd.recs)
	dd.handoffs = ix.mergeLegs(dd.legs)
	ix.whole[d] = dd
	return dd
}

func blocksOf(recs []*blockRec) []model.Block {
	out := make([]model.Block, len(recs))
	for i, r := range recs {
		out[i] = r.b
	}
	return out
}

// helperRows builds the helpers row: for each group, free, away, or busy with an entry per kind of care.
func (ix *index) helperRows(dd *dayData) []model.HelperRow {
	rows := make([]model.HelperRow, 0, len(ix.groups))
	for gi, g := range ix.groups {
		row := model.HelperRow{Helpers: copyStrings(g), Entries: []model.HelperEntry{}}
		away := true
		for _, h := range g {
			if ix.awayRow(h, dd.date) == nil {
				away = false
			}
		}
		if away {
			row.State = model.HelpersAway
			rows = append(rows, row)
			continue
		}
		type entry struct {
			from   model.Time
			kind   string
			blocks []*blockRec
		}
		byKind := map[string]*entry{}
		var kindsSeen []string
		for _, r := range dd.recs {
			if !isHelperKind(r.b.Kind) || ix.groupOf(r.b.People) != gi {
				continue
			}
			e, ok := byKind[r.b.Kind]
			if !ok {
				e = &entry{from: r.b.From, kind: r.b.Kind}
				byKind[r.b.Kind] = e
				kindsSeen = append(kindsSeen, r.b.Kind)
			}
			if r.b.From < e.from {
				e.from = r.b.From
			}
			e.blocks = append(e.blocks, r)
		}
		for _, k := range kindsSeen {
			e := byKind[k]
			row.Entries = append(row.Entries, model.HelperEntry{Kind: k, From: e.from, Children: ix.childrenByStart(e.blocks)})
		}
		sort.SliceStable(row.Entries, func(i, j int) bool { return row.Entries[i].From < row.Entries[j].From })
		row.State = model.HelpersFree
		if len(row.Entries) > 0 {
			row.State = model.HelpersBusy
		}
		rows = append(rows, row)
	}
	return rows
}

// adultsAway lists the days of [from, from+n) on which adults are away, with those adults in household order. Helpers
// are left out: the helpers row of each care day already says when they are away.
func (ix *index) adultsAway(from model.Date, n int) []model.AwayDay {
	out := []model.AwayDay{}
	for i := 0; i < n; i++ {
		d := from.AddDays(i)
		var people []string
		for _, p := range ix.in.People {
			if p.Role == model.RoleAdult && ix.awayRow(p.ID, d) != nil {
				people = append(people, p.ID)
			}
		}
		if len(people) > 0 {
			ix.sortByHousehold(people)
			out = append(out, model.AwayDay{Date: d, People: people})
		}
	}
	return out
}

// childrenByStart lists the children of the blocks by block start, then household order, without repeats.
func (ix *index) childrenByStart(blocks []*blockRec) []string {
	bs := append([]*blockRec(nil), blocks...)
	sort.SliceStable(bs, func(i, j int) bool {
		if bs[i].b.From != bs[j].b.From {
			return bs[i].b.From < bs[j].b.From
		}
		return ix.order(bs[i].b.Child) < ix.order(bs[j].b.Child)
	})
	out := []string{}
	for _, b := range bs {
		if !contains(out, b.b.Child) {
			out = append(out, b.b.Child)
		}
	}
	return out
}

func (ix *index) weekDay(d model.Date) model.Day {
	dd := ix.day(d)
	return model.Day{Date: d, Blocks: blocksOf(dd.recs), Handoffs: dd.handoffs, Helpers: ix.helperRows(dd)}
}

// Week builds the seven days from `from` (the household's first day of the week, or a Monday for the Care calendar) for
// everyone: care weekdays only.
func Week(in *Inputs, from model.Date) model.Week {
	ix := newIndex(in)
	w := model.Week{From: from, To: from.AddDays(6), Children: []model.WeekChild{}, Days: []model.Day{}, Away: ix.adultsAway(from, 7)}
	for _, c := range ix.children {
		wc := model.WeekChild{ID: c}
		if p, ok := ix.person[c]; ok {
			wc.Name, wc.Group = p.Name, p.Group
		}
		w.Children = append(w.Children, wc)
	}
	w.Status = model.Status{Children: len(ix.children), OpenHandoffs: []model.OpenHandoff{}}
	for i := 0; i < 7; i++ {
		d := from.AddDays(i)
		if !ix.isCareWeekday(d) {
			continue
		}
		day := ix.weekDay(d)
		w.Days = append(w.Days, day)
		for _, c := range ix.children {
			for _, r := range ix.childDay(c, d).blocks {
				if kinds.CountsAsCareDay(r.b.Kind) {
					w.Status.CareDays++
					break
				}
			}
		}
		for _, h := range day.Handoffs {
			if h.By == "" && h.State != model.HandoffDone {
				w.Status.OpenHandoffs = append(w.Status.OpenHandoffs, model.OpenHandoff{Date: d, Time: h.Time})
			}
		}
	}
	return w
}

// Day builds one date with the panel of each block.
func Day(in *Inputs, d model.Date) model.DayView {
	ix := newIndex(in)
	dd := ix.day(d)
	v := model.DayView{Date: d, Blocks: blocksOf(dd.recs), Handoffs: dd.handoffs, Helpers: ix.helperRows(dd), Panel: map[string]model.PanelEntry{}}
	for _, r := range dd.recs {
		e := model.PanelEntry{Drop: r.drop, Pick: r.pick}
		if p, ok := ix.place[r.b.Place]; ok {
			e.Group, e.Leader = p.Group, p.Leader
		}
		v.Panel[r.b.Key] = e
	}
	return v
}

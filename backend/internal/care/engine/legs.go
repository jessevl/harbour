// @file legs.go
// @description Legs and handoffs (care.md "How the week is built", Handoffs): the legs the day's blocks bring, the stored
// handoffs (a pick-up for an event ends that child's later pick-ups), marks, absent people, and the merge of legs with the
// same time, kind and person into the handoffs of the grid.
// Used by: day.go, gaps.go, sick.go, today.go.
package engine

import (
	"sort"

	"harbour/internal/care/model"
)

// leg is one child's drop-off or pick-up. Legs merge into handoffs for display.
type leg struct {
	key    string
	child  string
	kind   string // drop or pick
	time   model.Time
	by     string
	at     string // the place, or the kind of care when there is no place
	where  string
	event  string
	state  string // "", asked, set, done
	doneAt model.Time
	doneBy string
	stored bool
}

// at is the place of a block, or its kind when it has none: where a child is.
func (b *blockRec) at() string {
	if b.b.Place != "" {
		return b.b.Place
	}
	return b.b.Kind
}

func (ix *index) blockLegs(rec *blockRec, d model.Date) []*leg {
	var out []*leg
	mk := func(kind string, ref *model.HandoffRef) {
		if ref == nil {
			return
		}
		l := &leg{key: rec.src + ":" + string(d) + ":" + kind, child: rec.b.Child, kind: kind, time: ref.Time, by: string(ref.By), at: rec.at(), where: rec.b.Where, event: string(rec.b.Event)}
		if ref.State == model.AskAsked {
			l.state = model.AskAsked
		}
		out = append(out, l)
	}
	if p, ok := ix.place[rec.b.Place]; !ok || p.CollectsFrom == "" {
		mk("drop", rec.drop)
	}
	mk("pick", rec.pick)
	return out
}

// storedApplies reports whether a stored handoff is on the date: its own day, or its weekday between its start and end.
func storedApplies(h *model.StoredHandoff, d model.Date) bool {
	if h.Date != "" {
		return h.Date == d
	}
	return h.Weekday == d.Weekday() && (h.Start == "" || d >= h.Start) && (h.End == "" || d <= h.End)
}

// storedLegs are the legs of the stored handoffs on the date: one per child, all under the stored handoff's key.
func (ix *index) storedLegs(d model.Date, blocks []*blockRec) []*leg {
	var out []*leg
	for i := range ix.in.Handoffs {
		h := &ix.in.Handoffs[i]
		if !storedApplies(h, d) {
			continue
		}
		for _, c := range h.Children {
			l := &leg{key: "x:" + h.ID + ":" + string(d), child: c, kind: h.Kind, time: h.Time, by: string(h.By), event: h.Event, stored: true}
			for _, b := range blocks {
				if b.b.Child == c && b.b.From.Minutes() <= h.Time.Minutes() && h.Time.Minutes() < b.b.To.Minutes() {
					l.at = b.at()
					break
				}
			}
			out = append(out, l)
		}
	}
	return out
}

// legsOn builds the day's legs for all children: from blocks and stored handoffs, then marks and absences.
func (ix *index) legsOn(d model.Date, blocks []*blockRec) []*leg {
	var legs []*leg
	for _, b := range blocks {
		legs = append(legs, ix.blockLegs(b, d)...)
	}
	stored := ix.storedLegs(d, blocks)
	// A stored pick-up means the child has left care: their later pick-ups from blocks are gone.
	if len(stored) > 0 {
		kept := legs[:0]
		for _, l := range legs {
			gone := false
			if l.kind == "pick" {
				for _, s := range stored {
					if s.kind == "pick" && s.child == l.child && s.time.Minutes() < l.time.Minutes() {
						gone = true
					}
				}
			}
			if !gone {
				kept = append(kept, l)
			}
		}
		legs = append(kept, stored...)
	}
	// A day a person deleted from the calendar has no such leg any more.
	present := legs[:0]
	for _, l := range legs {
		if m, ok := ix.marks[l.key]; !ok || m.State != model.MarkGone {
			present = append(present, l)
		}
	}
	legs = present
	for _, l := range legs {
		if m, ok := ix.marks[l.key]; ok {
			if m.PersonSet {
				l.by = m.Person
			}
			if m.Time != "" {
				l.time = m.Time
			}
			switch m.State {
			case model.MarkAsked:
				l.state = model.AskAsked
			case model.MarkYes:
				l.state = "set"
			case model.MarkNo:
				l.by, l.state = "", ""
			case model.MarkDone:
				l.state, l.doneAt, l.doneBy = model.HandoffDone, m.At, m.By
			}
		}
		if l.by != "" && l.state != model.HandoffDone && ix.awayRow(l.by, d) != nil {
			l.by, l.state = "", ""
		}
	}
	return legs
}

// mergeLegs merges legs with the same time, kind and person into handoffs, ordered by time, drop-offs first, then first child.
func (ix *index) mergeLegs(legs []*leg) []model.Handoff {
	type groupKey struct {
		time model.Time
		kind string
		by   string
	}
	groups := map[groupKey][]*leg{}
	var keys []groupKey
	for _, l := range legs {
		k := groupKey{l.time, l.kind, l.by}
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], l)
	}
	out := make([]model.Handoff, 0, len(keys))
	for _, k := range keys {
		ls := groups[k]
		sort.SliceStable(ls, func(i, j int) bool { return ix.order(ls[i].child) < ix.order(ls[j].child) })
		h := model.Handoff{Time: k.time, Kind: k.kind, By: model.Who(k.by), Legs: []string{}, Children: []string{}, At: []string{}}
		allDone, anyAsked := true, false
		sameWhere := ls[0].where
		var latest *leg
		for _, l := range ls {
			h.Legs = append(h.Legs, l.key)
			if !contains(h.Children, l.child) {
				h.Children = append(h.Children, l.child)
			}
			if l.at != "" && !contains(h.At, l.at) {
				h.At = append(h.At, l.at)
			}
			if l.where != sameWhere {
				sameWhere = ""
			}
			if h.Event == "" && l.event != "" {
				h.Event = model.Opt(l.event)
			}
			if l.state == model.HandoffDone {
				if latest == nil || l.doneAt >= latest.doneAt {
					latest = l
				}
			} else {
				allDone = false
			}
			if l.state == model.AskAsked {
				anyAsked = true
			}
		}
		h.Where = sameWhere
		switch {
		case allDone:
			h.State = model.HandoffDone
			h.DoneAt, h.DoneBy = model.Opt(latest.doneAt), model.Opt(latest.doneBy)
		case anyAsked:
			h.State = model.HandoffAsked
		case k.by == "":
			h.State = model.HandoffOpen
		default:
			h.State = model.HandoffSet
		}
		out = append(out, h)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Time != b.Time {
			return a.Time < b.Time
		}
		if a.Kind != b.Kind {
			return a.Kind == "drop"
		}
		return ix.order(a.Children[0]) < ix.order(b.Children[0])
	})
	return out
}

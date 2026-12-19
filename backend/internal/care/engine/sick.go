// @file sick.go
// @description Sick days (care.md "Sick days"): who can stay with the child, the handoffs that could move, the
// mail to the place, and the rows a sick day writes. A sick day is never a swap.
// Used by: GET and POST /api/care/sick.
package engine

import (
	"errors"
	"fmt"
	"sort"

	"harbour/internal/care/model"
)

// ErrNothingToReplace is returned when a sick child has no block at a place that day.
var ErrNothingToReplace = errors.New("care: the child has no care at a place that day")

// childLegs merges the day's legs of one child alone: what moves with them when they stay home.
func (ix *index) childHandoffs(child string, dd *dayData) []model.Handoff {
	var legs []*leg
	for _, l := range dd.legs {
		if l.child == child {
			legs = append(legs, l)
		}
	}
	return ix.mergeLegs(legs)
}

// freeUntil gives when a group of helpers is next committed on the date after start, or false when they are busy at start.
func (ix *index) freeUntil(group []string, d model.Date, start model.Time) (model.Time, bool) {
	dd := ix.day(d)
	until := ix.in.Day.End
	for _, h := range group {
		if ix.awayRow(h, d) != nil {
			return "", false
		}
	}
	for _, r := range dd.recs {
		if !intersects(r.b.People, group) {
			continue
		}
		if r.b.From.Minutes() <= start.Minutes() && start.Minutes() < r.b.To.Minutes() {
			return "", false
		}
		if r.b.From.Minutes() > start.Minutes() && r.b.From.Minutes() < until.Minutes() {
			until = r.b.From
		}
	}
	for _, l := range dd.legs {
		if !contains(group, l.by) {
			continue
		}
		if l.time.Minutes() <= start.Minutes() {
			return "", false
		}
		if l.time.Minutes() < until.Minutes() {
			until = l.time
		}
	}
	return until, true
}

func (ix *index) adultFacts(person string, d model.Date) []model.Fact {
	events := ix.busyEvents(person, d)
	if len(events) == 0 {
		return []model.Fact{}
	}
	allOffice := true
	for _, e := range events {
		if e.Category != "office" {
			allOffice = false
		}
	}
	if allOffice {
		return []model.Fact{{"kind": "office"}}
	}
	return []model.Fact{meetingsFact(events)}
}

func sickSubject(ix *index, child string, d model.Date) string {
	name := ix.name(child)
	if d == ix.in.Today {
		return name + " is ill today"
	}
	return name + " is ill on " + d.Day().Format("Monday 2 January")
}

func (ix *index) sickMails(child string, d model.Date, blocks []*blockRec) []model.MailSpec {
	var out []model.MailSpec
	seen := map[string]bool{}
	for _, b := range blocks {
		p, ok := ix.place[b.b.Place]
		if !ok || p.Mail == "" || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		out = append(out, model.MailSpec{Template: "sick", To: []string{p.Mail}, Subject: sickSubject(ix, child, d), Place: p.ID})
	}
	return out
}

func placeBlocks(cd *childDay) []*blockRec {
	var out []*blockRec
	for _, b := range cd.blocks {
		if isPlaceKind(b.b.Kind) {
			out = append(out, b)
		}
	}
	return out
}

// Sick builds the sick sheet for a child on a date: the child's blocks, who can stay (helpers free at the first block's start
// first, then the adults), the handoffs that could move, and the mail to the place.
func Sick(in *Inputs, child string, d model.Date, viewer string) model.SickView {
	_ = viewer
	ix := newIndex(in)
	cd := ix.childDay(child, d)
	dd := ix.day(d)
	v := model.SickView{Blocks: []model.Block{}, Options: []model.SickOption{}, Moves: ix.childHandoffs(child, dd)}
	for _, b := range cd.blocks {
		v.Blocks = append(v.Blocks, b.b)
	}
	start := ix.in.Day.Start
	if len(cd.blocks) > 0 {
		start = cd.blocks[0].b.From
	}
	for _, g := range ix.groups {
		if until, ok := ix.freeUntil(g, d, start); ok {
			v.Options = append(v.Options, model.SickOption{Kind: "helper", Helpers: copyStrings(g), Facts: []model.Fact{{"kind": "free-until", "time": until}}})
		}
	}
	for _, a := range ix.adultsFor(d) {
		v.Options = append(v.Options, model.SickOption{Kind: "adult", Person: a, Facts: ix.adultFacts(a, d)})
	}
	if len(v.Options) > 0 {
		v.Options[0].Selected = true
	}
	if mails := ix.sickMails(child, d, placeBlocks(cd)); len(mails) > 0 {
		v.Mail = &mails[0]
	}
	return v
}

// ApplySick makes the rows for a sick day: one override that replaces the child's blocks at places with one block from
// the first start to the last end, at home with the adult or with the helpers (then in state "asked", with an ask to them);
// with move off, each leg someone else holds is kept as a stored handoff; and a prepared mail to each place when asked.
func ApplySick(in *Inputs, req model.SickRequest) (model.SickChanges, error) {
	ix := newIndex(in)
	cd := ix.childDay(req.Child, req.Date)
	replaced := placeBlocks(cd)
	if len(replaced) == 0 {
		return model.SickChanges{}, fmt.Errorf("sick day of %s on %s: %w", req.Child, req.Date, ErrNothingToReplace)
	}
	spec := &model.BlockSpec{From: replaced[0].b.From, To: replaced[0].b.To}
	var replaces []string
	var halves []string
	for _, b := range replaced {
		if b.b.From < spec.From {
			spec.From = b.b.From
		}
		if b.b.To > spec.To {
			spec.To = b.b.To
		}
		halves = unionHalves(halves, b.b.Halves)
		if b.rule != nil {
			replaces = append(replaces, b.rule.ID)
		} else if b.ovID != "" {
			replaces = append(replaces, b.ovID)
		}
	}
	spec.Halves = halves
	changes := model.SickChanges{Override: model.Override{Date: req.Date, Child: req.Child, Reason: model.ReasonSick, Replaces: replaces, Block: spec}, Handoffs: []model.StoredHandoff{}, Mails: []model.MailSpec{}}
	var stayers []string
	switch req.Stays.Kind {
	case "helper":
		if len(req.Stays.Helpers) == 0 {
			return model.SickChanges{}, errors.New("sick day: no helpers named")
		}
		spec.Kind, spec.People = "helper-ours", copyStrings(req.Stays.Helpers)
		changes.Override.State = model.AskAsked
		stayers = req.Stays.Helpers
		changes.Ask = &model.Ask{To: copyStrings(req.Stays.Helpers), Kind: "sick", Date: req.Date, Child: req.Child, State: model.AskAsked}
	case "adult":
		if !ix.isAdult(req.Stays.Person) {
			return model.SickChanges{}, fmt.Errorf("sick day: %q is not an adult of the household", req.Stays.Person)
		}
		spec.Kind, spec.People = "home", []string{req.Stays.Person}
		stayers = []string{req.Stays.Person}
	default:
		return model.SickChanges{}, fmt.Errorf("sick day: unknown stay %q", req.Stays.Kind)
	}
	if !req.Move {
		for _, b := range replaced {
			for _, l := range ix.blockLegs(b, req.Date) {
				if !contains(stayers, l.by) {
					changes.Handoffs = append(changes.Handoffs, model.StoredHandoff{Date: req.Date, Time: l.time, Kind: l.kind, Children: []string{req.Child}, By: model.Who(l.by)})
				}
			}
		}
		sort.SliceStable(changes.Handoffs, func(i, j int) bool { return changes.Handoffs[i].Time < changes.Handoffs[j].Time })
	}
	if req.TellPlace {
		changes.Mails = ix.sickMails(req.Child, req.Date, replaced)
		if changes.Mails == nil {
			changes.Mails = []model.MailSpec{}
		}
	}
	return changes, nil
}

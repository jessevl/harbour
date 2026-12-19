// @file today.go
// @description Care today's steps: the day's handoffs with their check-ins,
// which step is current, whom to ask.
// Used by: the care vectors and the fuzz test; no route serves it.
package engine

import (
	"harbour/internal/care/model"
)

// currentWindow is how far ahead a step counts as the one to do now: the first step not done that is due within an hour.
const currentWindow = 60

// askable lists the helpers of the block the child is in who hold no other leg that day: whom "Ask …" can go to.
func (ix *index) askable(h model.Handoff, dd *dayData) []string {
	var out []string
	for _, rec := range dd.recs {
		if !contains(h.Children, rec.b.Child) || !isHelperKind(rec.b.Kind) {
			continue
		}
		if rec.b.From.Minutes() > h.Time.Minutes() || h.Time.Minutes() >= rec.b.To.Minutes() {
			continue
		}
		for _, p := range rec.b.People {
			if contains(out, p) {
				continue
			}
			busy := false
			for _, l := range dd.legs {
				if l.by == p && !contains(h.Legs, l.key) {
					busy = true
				}
			}
			if !busy {
				out = append(out, p)
			}
		}
	}
	ix.sortByHousehold(out)
	return out
}

// Today builds care today for a date: the handoffs as steps with their state (done, open, asked or later), the first one not
// done and due within the hour marked current, and for steps nobody holds, the helpers who could be asked.
func Today(in *Inputs, d model.Date, now model.Time) []model.Step {
	ix := newIndex(in)
	dd := ix.day(d)
	steps := make([]model.Step, 0, len(dd.handoffs))
	currentSet := false
	for _, h := range dd.handoffs {
		s := model.Step{Legs: h.Legs, Time: h.Time, Kind: h.Kind, By: h.By, Children: h.Children, At: h.At, Where: h.Where, Event: h.Event, DoneAt: h.DoneAt, DoneBy: h.DoneBy}
		switch {
		case h.State == model.HandoffDone:
			s.State = model.StepDone
		case h.Time.Minutes() > now.Minutes()+currentWindow:
			s.State = model.StepLater
		case h.State == model.HandoffAsked:
			s.State = model.StepAsked
		default:
			s.State = model.StepOpen
		}
		if s.State != model.StepDone && s.State != model.StepLater && !currentSet {
			s.Current, currentSet = true, true
		}
		if h.By == "" && s.State != model.StepDone {
			s.Askable = ix.askable(h, dd)
		}
		steps = append(steps, s)
	}
	return steps
}

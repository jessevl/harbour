// @file adults.go
// @description What the sick sheet knows about the adults on a date: their busy events at the viewer's level, which of them has a home day that weekday, and the order they are offered in ("Jelle stays home").
// Used by: sick.go.
package engine

import (
	"sort"

	"harbour/internal/care/model"
)

// busyMinutes and the events of a person on a date, from the adults' events at the viewer's level.
func (ix *index) busyEvents(person string, d model.Date) []model.BusyEvent {
	var out []model.BusyEvent
	for _, e := range ix.in.Events {
		if e.Person == person && e.Date == d && e.Busy {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

func (ix *index) busyMinutes(person string, d model.Date) int {
	n := 0
	for _, e := range ix.busyEvents(person, d) {
		n += e.End.Minutes() - e.Start.Minutes()
	}
	return n
}

// hasHomeDay reports whether the plan has the adult at home on the date's weekday.
func (ix *index) hasHomeDay(person string, d model.Date) bool {
	for _, r := range ix.rules {
		if r.Kind == "home" && r.Weekday == d.Weekday() && ruleActive(r, d) && contains(r.People, person) {
			return true
		}
	}
	return false
}

// adultsFor orders the adults for staying home: a home day that weekday first, then the fewest busy minutes, then household
// order. An adult who is away that day cannot stay home and is left out.
func (ix *index) adultsFor(d model.Date) []string {
	var adults []string
	for _, p := range ix.in.People {
		if p.Role == model.RoleAdult && ix.awayRow(p.ID, d) == nil {
			adults = append(adults, p.ID)
		}
	}
	sort.SliceStable(adults, func(i, j int) bool {
		hi, hj := ix.hasHomeDay(adults[i], d), ix.hasHomeDay(adults[j], d)
		if hi != hj {
			return hi
		}
		return ix.busyMinutes(adults[i], d) < ix.busyMinutes(adults[j], d)
	})
	return adults
}

func meetingsFact(events []model.BusyEvent) model.Fact {
	starts := make([]model.Time, len(events))
	for i, e := range events {
		starts[i] = e.Start
	}
	return model.Fact{"kind": "meetings", "count": len(events), "starts": starts}
}

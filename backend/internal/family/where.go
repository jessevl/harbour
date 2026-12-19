// @file where.go
// @description Where: where a person is at a moment, derived only from what the caller may see of their events (family.md Today).
// Used by: today.go.
//
// A pure function over the range answer's instances, so the levels are tested with a table. The level of an instance
// already says how much the caller may know: place at Everything, the coarse place at Busy and place and at Titles, nothing at Busy.
package family

import (
	"sort"
	"strings"
	"time"

	"harbour/internal/calendar"
)

// Whereabouts is where one person is: a kind (place, online, office, out, busy, home), a label and when it ends.
type Whereabouts struct {
	Kind  string  `json:"kind"`
	Label string  `json:"label"`
	Until *string `json:"until"`
}

var home = Whereabouts{Kind: "home", Label: "Home"}

type timed struct {
	in         calendar.InstanceJSON
	start, end time.Time
}

// Where says where person is at the instant at. The instances are one day's of the caller's range answer; names maps
// a place card's UID to its name (nil: the first part of the location is used). Rules, in order (family.md): a timed
// event in progress; before 09:00, the day's first timed event that starts before 12:00; an all-day event with a
// place; else home. A drop-off or pick-up is a moment of care, not a place: it is left out.
func Where(instances []calendar.InstanceJSON, person string, at time.Time, names map[string]string) Whereabouts {
	loc := at.Location()
	dayStart := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, loc)
	dayEnd := addDays(dayStart, 1)
	noon := dayStart.Add(12 * time.Hour)
	nine := dayStart.Add(9 * time.Hour)

	var ts []timed
	var allDay []calendar.InstanceJSON
	for _, in := range instances {
		if in.Status == "cancelled" || in.Handoff != "" || !contains(in.Lanes, person) {
			continue
		}
		start, err1 := time.Parse(time.RFC3339, in.Start)
		end, err2 := time.Parse(time.RFC3339, in.End)
		if err1 != nil || err2 != nil {
			continue
		}
		if in.AllDay {
			if start.Before(dayEnd) && end.After(dayStart) {
				allDay = append(allDay, in)
			}
			continue
		}
		ts = append(ts, timed{in, start, end})
	}
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].start.Before(ts[j].start) })

	for _, t := range ts {
		if !at.Before(t.start) && at.Before(t.end) {
			return describe(t.in, names, untilOf(t.end, loc))
		}
	}
	if at.Before(nine) {
		for _, t := range ts {
			if t.start.Before(noon) && t.end.After(at) {
				return describe(t.in, names, untilOf(t.end, loc))
			}
		}
	}
	for _, in := range allDay {
		if hasPlace(in) {
			return describe(in, names, nil)
		}
	}
	return home
}

func untilOf(end time.Time, loc *time.Location) *string {
	s := end.In(loc).Format("15:04")
	return &s
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// hasPlace says whether the caller was given a place for the instance.
func hasPlace(in calendar.InstanceJSON) bool {
	switch in.Level {
	case "everything":
		return in.Place != "" || in.Location != ""
	case "busy-place", "titles":
		return coarse(in.Location) != ""
	}
	return false
}

// coarse is the place category Harbour keeps at the lower levels, or "".
func coarse(s string) string {
	switch s {
	case "online", "office", "out":
		return s
	}
	return ""
}

// describe turns an instance into a Whereabouts at the level the caller has for it.
func describe(in calendar.InstanceJSON, names map[string]string, until *string) Whereabouts {
	switch in.Level {
	case "everything":
		return Whereabouts{Kind: "place", Label: placeLabel(in, names), Until: until}
	case "busy-place", "titles":
		// Titles includes busy-place: the instance carries the coarse place (online, office or out) when the event has a
		// location; one without a location reads as Busy.
		if c := coarse(in.Location); c != "" {
			return Whereabouts{Kind: c, Label: strings.ToUpper(c[:1]) + c[1:], Until: until}
		}
	}
	return Whereabouts{Kind: "busy", Label: "Busy", Until: until}
}

// placeLabel is the place card's name, else the first part of the location before a comma, else the event's title.
func placeLabel(in calendar.InstanceJSON, names map[string]string) string {
	if n := names[in.Place]; n != "" && in.Place != "" {
		return n
	}
	if first, _, _ := strings.Cut(in.Location, ","); strings.TrimSpace(first) != "" {
		return strings.TrimSpace(first)
	}
	return in.Summary
}

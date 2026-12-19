// @file instances.go
// @description Turns stored objects into the instances the views draw: expansion by recur, the viewer's redaction per instance, lanes, hue and reminder times.
// Used by: range.go, events.go (the answer of a create), search.go, withus.go.
//
// Instances are built from the stored text, never from the index: the index only narrows the window. Each instance
// is redacted at the level of its own component (an override can be private on its own), and an instance the viewer
// may not see at all is left out.
package calendar

import (
	"context"
	"fmt"
	"strings"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/recur"
	"harbour/internal/videolink"
	"harbour/internal/visibility"
)

// InstanceJSON is one occurrence of an event as a view draws it.
type InstanceJSON struct {
	Key          string   `json:"key"`
	Object       string   `json:"object"`
	Collection   string   `json:"collection"`
	RecurrenceID *string  `json:"recurrenceId"`
	Override     bool     `json:"override"`
	Start        string   `json:"start"`
	End          string   `json:"end"`
	AllDay       bool     `json:"allDay"`
	Summary      string   `json:"summary"`
	Location     string   `json:"location,omitempty"`
	Place        string   `json:"place,omitempty"`
	For          []string `json:"for,omitempty"`
	Car          bool     `json:"car"`
	// Travel is the minutes of travel time before the start; absent for none.
	Travel    int         `json:"travel,omitempty"`
	Lanes     []string    `json:"lanes"`
	Status    string      `json:"status"`
	Transp    string      `json:"transp"`
	Level     string      `json:"level"`
	Hue       string      `json:"hue"`
	ReadOnly  bool        `json:"readOnly"`
	Reminders []string    `json:"reminders"`
	Source    *SourceJSON `json:"source"`
	// Open is true for an event that still needs a person: a drop-off or pick-up nobody does yet.
	Open bool `json:"open,omitempty"`
	// Plan names the care plan that wrote the event ("From Nina's care plan"); nil for any other event.
	Plan *PlanJSON `json:"plan,omitempty"`
	// Handoff is "drop" or "pick" for a drop-off or pick-up (X-HARBOUR-HANDOFF), so the status line can say "1 pick-up
	// without a person".
	Handoff string `json:"handoff,omitempty"`
	// Video is the join address of the event's video call (videolink: Teams, Meet, Zoom, Whereby, Jitsi), for a viewer
	// who sees the event in full.
	Video string `json:"video,omitempty"`
	// Guests is the number of people invited besides the organiser; the Work view reads it (a meeting the person organises is work).
	Guests int `json:"guests,omitempty"`

	// Not part of the answer: what the status line and the people filter need.
	start, end time.Time
	cancelled  bool
	laneFamily bool // lanes is the "everyone" fallback of a Family event with nobody named
	family     bool // the collection is the family space
}

// window is one object of a window with its parsed text and its instances.
type window struct {
	OV        objectView
	Root      *contentline.Component
	Instances []InstanceJSON
}

// expand builds the instances of one object that overlap [from, to) for the viewer.
func (s *Service) expand(v visibility.Viewer, f facts, ov objectView, root *contentline.Component, from, to time.Time, tz *time.Location, closed func(recur.Date) bool) ([]InstanceJSON, error) {
	opt := recur.Options{From: from, To: to, Display: tz}
	if closed != nil {
		opt.ClosedDay = closed
	}
	raw, err := recur.Expand(root, opt)
	if err != nil {
		return nil, fmt.Errorf("expand %s: %w", ov.Obj.Href, err)
	}
	master, overrides, err := ical.Read(root, tz)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ov.Obj.Href, err)
	}
	comps := overrideComponents(root)
	byComp := map[*contentline.Component]ical.Event{}
	for i, o := range overrides {
		if i < len(comps) {
			byComp[comps[i]] = o.Event
		}
	}
	work := ov.Coll.C.Work
	var out []InstanceJSON
	videos := map[*contentline.Component]string{} // a series' instances share their component: read its text once
	for _, in := range raw {
		if in.Orphan {
			continue
		}
		ev, lvl := master, ov.Level
		if in.Override {
			if oe, ok := byComp[in.Component]; ok {
				ev = oe
				lvl = visibility.Min(lvl, s.vis.ComponentLevel(v, &ov.Coll.C, ov.Coll.Level, in.Component))
			}
		}
		if lvl < visibility.Busy {
			continue
		}
		red := visibility.RedactEventAt(ev, lvl, visibility.PlaceCategory(in.Component, work))
		ij := s.instance(v, f, ov, red, lvl, in, tz)
		if lvl == visibility.Everything && in.Component != nil {
			link, ok := videos[in.Component]
			if !ok {
				link = videolink.Of(in.Component).URL
				videos[in.Component] = link
			}
			ij.Video = link
		}
		out = append(out, ij)
	}
	return out, nil
}

// instance shapes one recur instance. ev is already redacted for lvl.
func (s *Service) instance(v visibility.Viewer, f facts, ov objectView, ev ical.Event, lvl visibility.Level, in recur.Instance, tz *time.Location) InstanceJSON {
	c := ov.Coll.C
	ij := InstanceJSON{
		Object: ov.Obj.ID, Collection: c.ID, Override: in.Override,
		Start: in.Start.In(tz).Format(time.RFC3339), End: in.End.In(tz).Format(time.RFC3339), AllDay: in.DateOnly,
		Guests:  len(ev.Attendees),
		Summary: ev.Summary, Location: ev.Location, Place: ev.Place, For: ev.For, Car: ev.Car, Travel: ev.Travel,
		Status: orDefault(ev.Status, "confirmed"), Transp: transpOf(ev.Transp, in.DateOnly), Level: lvl.String(),
		ReadOnly: ov.Coll.ReadOnly || lvl < visibility.Everything, Reminders: []string{},
		start: in.Start, end: in.End, cancelled: in.Cancelled || strings.EqualFold(ev.Status, "cancelled"), family: c.Owner == "",
	}
	if ij.cancelled {
		ij.Status = "cancelled"
	}
	if !in.RecurrenceID.IsZero() {
		rid := in.RecurrenceID.In(tz).Format(time.RFC3339)
		ij.RecurrenceID = &rid
		ij.Key = ov.Obj.ID + "/" + rid
	} else {
		ij.Key = ov.Obj.ID
	}

	// Lanes: the people named, else the owner of a personal calendar, else everyone. A person who left the household
	// has no lane: an event only for them is the household's again, and a handoff only theirs is open ("Who?").
	forPeople := f.present(ev.For)
	switch {
	case len(forPeople) > 0:
		ij.Lanes = forPeople
	case c.Owner != "":
		ij.Lanes = []string{c.Owner}
	default:
		ij.Lanes, ij.laneFamily = f.everyone(), true
	}
	ij.Hue = s.hueOf(f, c.Hue, c.Owner, forPeople)
	if lvl >= visibility.Titles {
		ij.Open = needsPerson(in.Component, forPeople, ev.For, f)
		day := in.Start
		if !in.RecurrenceID.IsZero() {
			day = in.RecurrenceID
		}
		ij.Plan = s.planOf(in.Component, day.In(tz).Format(time.DateOnly))
		// Only adults change the plan's drop-offs and pick-ups (planguard.go).
		if ij.Plan != nil && v.Role != household.RoleAdult {
			ij.ReadOnly = true
		}
		ij.Handoff = handoffOf(in.Component)
	}

	if lvl == visibility.Everything {
		ij.Reminders = reminderTimes(ev.Reminders, in)
		if ev.Source != "" {
			ij.Source = s.sourceOf(v, ev.Source)
		}
	}
	return ij
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// hueOf is the colour of a block: an event for one person takes that person's colour, an event for two or more is
// gray (the dots on the block say who), and an event for nobody takes the personal calendar's colour, or gray on Family.
func (s *Service) hueOf(f facts, collHue, owner string, forPeople []string) string {
	switch {
	case len(forPeople) > 1:
		return "gray"
	case len(forPeople) == 1:
		if p := f.person(forPeople[0]); p != nil {
			return p.GetString("hue")
		}
	}
	if owner == "" {
		return "gray"
	}
	return collHue
}

// masterStart is the instant of the master's DTSTART.
func masterStart(root *contentline.Component, tz *time.Location) (time.Time, bool) {
	for _, c := range root.Children {
		if c.Name == "VEVENT" && c.Get("RECURRENCE-ID") == nil && c.Get("DTSTART") != nil {
			ts, _, _, err := recur.DateTime(c.Get("DTSTART"), root, tz)
			if err == nil && len(ts) > 0 {
				return ts[0], true
			}
		}
	}
	return time.Time{}, false
}

// reminderTimes are the absolute times of an instance's alarms.
func reminderTimes(rs []ical.Reminder, in recur.Instance) []string {
	out := []string{}
	for _, r := range rs {
		var t time.Time
		if strings.HasPrefix(r.Trigger, "-") || strings.HasPrefix(r.Trigger, "+") || strings.HasPrefix(r.Trigger, "P") {
			days, d, ok := parseISODuration(r.Trigger)
			if !ok {
				continue
			}
			base := in.Start
			if r.Related == "end" {
				base = in.End
			}
			t = base.AddDate(0, 0, days).Add(d) // a day is a calendar day (RFC 5545), so -P1D keeps the clock time across a DST change
		} else {
			p, err := time.Parse("2006-01-02T15:04:05Z", r.Trigger)
			if err != nil {
				continue
			}
			t = p
		}
		out = append(out, t.UTC().Format(time.RFC3339))
	}
	return out
}

// parseISODuration reads -PT15M, PT1H30M, -P1D and P1W into whole days (nominal, from D and W) and the exact rest.
func parseISODuration(s string) (int, time.Duration, bool) {
	neg := false
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if !strings.HasPrefix(s, "P") {
		return 0, 0, false
	}
	s = s[1:]
	var d time.Duration
	days := 0
	inTime := false
	num := 0
	have := false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			num, have = num*10+int(r-'0'), true
		case r == 'T':
			inTime = true
		case !have:
			return 0, 0, false
		default:
			unit := time.Duration(0)
			switch {
			case r == 'W' && !inTime:
				days += 7 * num
				num, have = 0, false
				continue
			case r == 'D' && !inTime:
				days += num
				num, have = 0, false
				continue
			case r == 'H' && inTime:
				unit = time.Hour
			case r == 'M' && inTime:
				unit = time.Minute
			case r == 'S' && inTime:
				unit = time.Second
			default:
				return 0, 0, false
			}
			d += time.Duration(num) * unit
			num, have = 0, false
		}
	}
	if neg {
		days, d = -days, -d
	}
	return days, d, true
}

// loadWindow reads the objects of the collections that overlap [from, to) and expands them for the viewer.
func (s *Service) loadWindow(ctx context.Context, v visibility.Viewer, f facts, colls []view, from, to time.Time, tz *time.Location) ([]window, error) {
	byID := map[string]view{}
	ids := make([]string, 0, len(colls))
	var live []view
	for _, c := range colls {
		if c.C.Computed != "" {
			if c.C.Computed == calstore.RemoteKind || c.C.Computed == CareKind { // a live-only connector calendar: read from memory below (live.go); so is the Care calendar (care.Projection)
				byID[c.C.ID] = c
				live = append(live, c)
			}
			continue
		}
		byID[c.C.ID] = c
		ids = append(ids, c.C.ID)
	}
	if len(ids) == 0 && len(live) == 0 {
		return nil, nil
	}
	objs, err := s.store.Window(ctx, ids, from, to)
	if err != nil {
		return nil, err
	}
	for _, c := range live {
		lo, err := s.liveObjects(ctx, v.User, &c.C, from, to)
		if err != nil {
			return nil, err
		}
		objs = append(objs, lo...)
	}
	closed := s.closedDays(ctx, f)
	var out []window
	for _, o := range objs {
		cv := byID[o.Collection]
		lvl := s.vis.ObjectLevel(v, &cv.C, cv.Level, o.Index)
		if lvl < visibility.Busy {
			continue
		}
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue // an unreadable object is skipped, never fatal for the window
		}
		ov := objectView{Obj: o, Coll: cv, Level: lvl}
		insts, err := s.expand(v, f, ov, root, from, to, tz, closed)
		if err != nil || len(insts) == 0 {
			continue
		}
		out = append(out, window{OV: ov, Root: root, Instances: insts})
	}
	return out, nil
}

// transpOf is what an event does to its people's time: its TRANSP when it has one, else transparent for an all-day
// event (a reminder, a bin day, a holiday: the way Google and Apple read it) and opaque for a timed one. A trip or a
// day off is busy when its TRANSP says OPAQUE.
func transpOf(transp string, allDay bool) string {
	if transp != "" {
		return transp
	}
	if allDay {
		return "transparent"
	}
	return "opaque"
}

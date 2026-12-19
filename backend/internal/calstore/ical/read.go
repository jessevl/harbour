// @file read.go
// @description Reads a parsed VCALENDAR into the JSON event model: the master, and each override with the instant it replaces.
// Used by: internal/calendar, internal/visibility (RedactEvent twins), apply.go (conflict checks).
package ical

import (
	"strconv"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/recur"
)

// eventComponents lists the VEVENT children (not VTIMEZONE).
func eventComponents(root *contentline.Component) []*contentline.Component {
	var out []*contentline.Component
	for _, c := range root.Children {
		if c.Name == "VEVENT" {
			out = append(out, c)
		}
	}
	return out
}

// split returns the master (no RECURRENCE-ID; else the first component) and the overrides.
func split(root *contentline.Component) (master *contentline.Component, overrides []*contentline.Component) {
	for _, c := range eventComponents(root) {
		if c.Get("RECURRENCE-ID") == nil && master == nil {
			master = c
		} else {
			overrides = append(overrides, c)
		}
	}
	if master == nil && len(overrides) > 0 {
		master, overrides = overrides[0], overrides[1:]
	}
	return master, overrides
}

// Read returns the master event and its overrides.
func Read(root *contentline.Component, display *time.Location) (master Event, overrides []Override, err error) {
	if display == nil {
		display = time.UTC
	}
	m, ovs := split(root)
	if m == nil {
		return Event{}, nil, invalid("valid-calendar-data", "no VEVENT in the object")
	}
	master = readComponent(root, m, display)
	for _, o := range ovs {
		ov := Override{Event: readComponent(root, o, display)}
		if l := o.Get("RECURRENCE-ID"); l != nil {
			if ts, _, _, err := recur.DateTime(l, root, display); err == nil && len(ts) > 0 {
				ov.RecurrenceID = ts[0].In(display).Format(time.RFC3339)
			}
		}
		overrides = append(overrides, ov)
	}
	return master, overrides, nil
}

func readComponent(root, c *contentline.Component, display *time.Location) Event {
	text := func(name string) string {
		if l := c.Get(name); l != nil {
			return l.Text()
		}
		return ""
	}
	raw := func(name string) string {
		if l := c.Get(name); l != nil {
			return strings.TrimSpace(l.Value)
		}
		return ""
	}
	ev := Event{
		UID: text("UID"), Summary: text("SUMMARY"), Description: text("DESCRIPTION"), Location: text("LOCATION"),
		Place: raw(props.PropPlace), RRule: strings.TrimPrefix(raw("RRULE"), "RRULE:"), URL: raw("URL"), Conference: raw("CONFERENCE"),
		Source: raw(props.PropSource),
		Status: strings.ToLower(raw("STATUS")), Transp: strings.ToLower(raw("TRANSP")), Class: strings.ToLower(raw("CLASS")),
		TermOnly: strings.EqualFold(raw(props.PropTermOnly), "TRUE"),
		Car:      strings.EqualFold(raw(props.PropCar), "TRUE"),
		Travel:   travelOf(c),
	}
	if l := c.Get("DTSTART"); l != nil {
		if vs := dtValues(l); len(vs) > 0 {
			dt := valueToDT(vs[0], l)
			ev.Start = &dt
			ev.AllDay = dt.Date != ""
		}
	}
	if l := c.Get("DTEND"); l != nil {
		if vs := dtValues(l); len(vs) > 0 {
			dt := valueToDT(vs[0], l)
			ev.End = &dt
		}
	} else if l := c.Get("DURATION"); l != nil && ev.Start != nil {
		if dt, ok := addDuration(*ev.Start, l.Value, root, display); ok {
			ev.End = &dt
		}
	}
	for _, name := range []string{"EXDATE", "RDATE"} {
		var list []DateTime
		for _, l := range c.All(name) {
			if name == "EXDATE" && hasAuto(l) {
				continue
			}
			for _, v := range dtValues(l) {
				list = append(list, inStartForm(valueToDT(v, l), ev.Start, root, display))
			}
		}
		if name == "EXDATE" {
			ev.ExDates = list
		} else {
			ev.RDates = list
		}
	}
	for _, l := range c.All(props.PropFor) {
		for _, p := range l.TextList() {
			if p = strings.TrimSpace(p); p != "" {
				ev.For = append(ev.For, p)
			}
		}
	}
	ev.Reminders = readReminders(c)
	for _, l := range c.All("ATTENDEE") {
		ev.Attendees = append(ev.Attendees, readPerson(l))
	}
	if l := c.Get("ORGANIZER"); l != nil {
		p := readPerson(l)
		ev.Organizer = &p
	}
	if n, err := strconv.Atoi(raw("SEQUENCE")); err == nil {
		ev.Sequence = n
	}
	ev.Created = isoStamp(raw("CREATED"))
	ev.LastModified = isoStamp(raw("LAST-MODIFIED"))
	return ev
}

func hasAuto(l *contentline.Line) bool {
	v, ok := l.Param(props.ParamAuto)
	return ok && strings.EqualFold(v, props.AutoTerm)
}

// inStartForm shows an exception time in the form of the event's start when the zones differ.
func inStartForm(dt DateTime, start *DateTime, root *contentline.Component, display *time.Location) DateTime {
	if start == nil || start.Date != "" || dt.Date != "" {
		return dt
	}
	if dt.TZID == start.TZID && strings.HasSuffix(dt.DateTime, "Z") == strings.HasSuffix(start.DateTime, "Z") {
		return dt
	}
	t, _, err := instant(dt, root, display)
	if err != nil {
		return dt
	}
	return formatLike(t, *start, root, display)
}

func readPerson(l *contentline.Line) Person {
	p := Person{Email: strings.TrimSpace(l.Value)}
	if len(p.Email) >= 7 && strings.EqualFold(p.Email[:7], "mailto:") {
		p.Email = p.Email[7:]
	}
	p.Name, _ = l.Param("CN")
	if v, ok := l.Param("PARTSTAT"); ok {
		p.Partstat = strings.ToLower(v)
	}
	if v, ok := l.Param("ROLE"); ok {
		p.Role = strings.ToLower(v)
	}
	return p
}

// isoStamp turns 20261102T080000Z into 2026-11-02T08:00:00Z; anything else is returned as it is.
func isoStamp(v string) string {
	if t, err := time.Parse("20060102T150405Z", v); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	return v
}

// modelledAlarm reports whether a VALARM is one the model lists: ACTION DISPLAY or AUDIO with a TRIGGER.
func modelledAlarm(a *contentline.Component) bool {
	act := a.Get("ACTION")
	if act == nil || a.Get("TRIGGER") == nil {
		return false
	}
	v := strings.ToUpper(strings.TrimSpace(act.Value))
	return v == "DISPLAY" || v == "AUDIO"
}

// alarmID is the alarm's UID, else X-WR-ALARMUID, else its position among the modelled alarms.
func alarmID(a *contentline.Component, n int) string {
	for _, name := range []string{"UID", "X-WR-ALARMUID"} {
		if l := a.Get(name); l != nil && strings.TrimSpace(l.Value) != "" {
			return strings.TrimSpace(l.Value)
		}
	}
	return "#" + strconv.Itoa(n)
}

func readReminders(c *contentline.Component) []Reminder {
	var out []Reminder
	n := 0
	for _, a := range c.Find("VALARM") {
		if !modelledAlarm(a) {
			continue
		}
		out = append(out, readAlarm(a, alarmID(a, n)))
		n++
	}
	return out
}

func readAlarm(a *contentline.Component, id string) Reminder {
	t := a.Get("TRIGGER")
	r := Reminder{ID: id, Trigger: strings.TrimSpace(t.Value)}
	if vt, _ := t.Param("VALUE"); strings.EqualFold(vt, "DATE-TIME") {
		r.Trigger = isoStamp(r.Trigger)
	} else if rel, ok := t.Param("RELATED"); ok && strings.EqualFold(rel, "END") {
		r.Related = "end"
	} else {
		r.Related = "start"
	}
	return r
}

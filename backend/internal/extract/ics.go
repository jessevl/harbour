// @file ics.go
// @description Reads a plain calendar file that came with a message (a school year, a club season: METHOD:PUBLISH or no method) for its events. The finding carries all of them; the person picks which to add. Nothing is created here.
//
// Like imip.go this is a small reader: UID, SUMMARY, LOCATION, DTSTART, DTEND and RRULE of each VEVENT, the calendar's X-WR-CALNAME, with line unfolding. It only chooses what to offer; what is stored later is the file's own text for the events picked (mail/accept_ics.go), so nothing the reader skips is lost.
package extract

import (
	"sort"
	"strings"
	"time"
)

// maxIcsEvents bounds one finding: a file with more is cut (the calendar's import has the same cap).
const maxIcsEvents = 300

var icalText = strings.NewReplacer(`\,`, ",", `\;`, ";", `\n`, " ", `\N`, " ", `\`, `\`)

// parseICalEvents reads the events of the message's calendar part (ReadCalendarFile in the household's zone).
func (a *analysis) parseICalEvents(s string) (name string, events []IcsEvent) {
	return ReadCalendarFile(s, a.loc)
}

// FileMethod is the METHOD of a calendar file, upper case, or "" when it has none.
func FileMethod(s string) string { return icalMethod(s) }

// ReadCalendarFile reads every VEVENT of a calendar file that has a UID and a start, and the calendar's X-WR-CALNAME;
// a UTC time is given in loc. Overrides of a repeating event (RECURRENCE-ID), cancelled events and a second event with
// the same UID are not offered. The mail's calendar-file finding and the calendar's import read files with it.
func ReadCalendarFile(s string, loc *time.Location) (name string, events []IcsEvent) {
	var cur *IcsEvent
	var skip bool
	depth := 0
	seen := map[string]bool{}
	for _, l := range unfold(s) {
		prop, value, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		prop, params, _ := strings.Cut(prop, ";")
		prop = strings.ToUpper(prop)
		switch {
		case prop == "BEGIN":
			if depth == 0 && strings.EqualFold(value, "VEVENT") {
				cur, skip, depth = &IcsEvent{}, false, 1
			} else if depth > 0 {
				depth++
			}
		case prop == "END":
			if depth == 0 {
				continue
			}
			if depth--; depth > 0 {
				continue
			}
			if cur != nil && !skip && cur.UID != "" && cur.Start != "" && !seen[cur.UID] {
				seen[cur.UID] = true
				events = append(events, *cur)
			}
			cur = nil
		case depth == 0 && prop == "X-WR-CALNAME":
			name = strings.TrimSpace(icalText.Replace(value))
		case depth != 1 || cur == nil:
		case prop == "UID":
			cur.UID = strings.TrimSpace(value)
		case prop == "SUMMARY":
			cur.Title = strings.TrimSpace(icalText.Replace(value))
		case prop == "LOCATION":
			if t := strings.TrimSpace(icalText.Replace(value)); t != "" {
				cur.Location = ptr(t)
			}
		case prop == "DTSTART":
			cur.Start = icalTime(value, params, loc)
			cur.AllDay = len(strings.TrimSpace(value)) == 8
		case prop == "DTEND":
			if e := icalTime(value, params, loc); e != "" {
				cur.End = ptr(e)
			}
		case prop == "RRULE":
			cur.RRule = ptr(strings.TrimSpace(value))
		case prop == "RECURRENCE-ID":
			skip = true
		case prop == "STATUS" && strings.EqualFold(strings.TrimSpace(value), "CANCELLED"):
			skip = true
		}
	}
	return name, events
}

// pastDay says an event is over before the reference day; a repeating event is never past.
func (a *analysis) pastDay(e IcsEvent) bool { return PastEvent(e, a.refDay) }

// PastEvent says an event of a file is over before day (a date at midnight UTC); a repeating event is never past.
func PastEvent(e IcsEvent, day time.Time) bool {
	if e.RRule != nil {
		return false
	}
	last := e.Start
	if e.End != nil {
		last = *e.End
	}
	d, ok := parseDay(last[:min(len(last), 10)])
	if !ok {
		return false
	}
	if e.AllDay && e.End != nil {
		d = d.AddDate(0, 0, -1) // the end of an all-day event is exclusive
	}
	return d.Before(day)
}

// icsFinding makes the one finding of a message that carries a plain calendar file (no METHOD, or PUBLISH) with at
// least one event that is not over; none otherwise. Its key is the calendar's name, so a file sent again in the same
// thread replaces the earlier one. It is known when every event is already stored under its UID and
// says the same (stored.go).
func (a *analysis) icsFinding() (Finding, bool) {
	if a.m.Calendar == nil {
		return Finding{}, false
	}
	if m := icalMethod(*a.m.Calendar); m != "" && m != "PUBLISH" {
		return Finding{}, false
	}
	name, all := a.parseICalEvents(*a.m.Calendar)
	var events []IcsEvent
	for _, e := range all {
		if !a.pastDay(e) {
			events = append(events, e)
		}
	}
	if len(events) == 0 {
		return Finding{}, false
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Start < events[j].Start })
	if len(events) > maxIcsEvents {
		events = events[:maxIcsEvents]
	}
	file := readFileEvents(*a.m.Calendar, a.loc)
	known := 0
	for i := range events {
		f, read := file[events[i].UID]
		if s := a.storedAs(events[i].UID); s != nil && s.says(events[i].Start, events[i].End, f, read, true) {
			events[i].Known = true
			known++
		}
	}
	f := Finding{Kind: KindIcs, Message: a.m.ID, State: StateOffered, Confidence: 1,
		Key: "ics|" + strings.ToLower(name), Ics: &IcsData{Name: name, Events: events}}
	if known == len(events) {
		f.State = StateKnown
	}
	return f, true
}

// ptrEq compares a stored event's end ("" for none) with a file's.
func ptrEq(stored string, end *string) bool {
	if end == nil {
		return stored == ""
	}
	return stored == *end
}

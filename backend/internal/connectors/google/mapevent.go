// @file mapevent.go
// @description Google events to iCalendar: one VCALENDAR per series (the master with its RRULE and a EXDATE for each cancelled instance, each changed instance as an override with its RECURRENCE-ID), times written in the zone Google names, and every field iCalendar lacks kept as an X-HARBOUR-GOOGLE line.
// Used by: calendar.go; golden tests in testdata.
//
// Google's `recurrence` lines are RFC 5545 already and go in as they are. An instance that was changed or cancelled is a separate
// event with a recurringEventId and an originalStartTime; a cancelled one becomes an EXDATE of its master.
package google

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"harbour/internal/contentline"
)

// extraFields are the event fields kept as X-HARBOUR-GOOGLE lines, in the order they are written.
var extraFields = []string{"colorId", "conferenceData", "hangoutLink", "guestsCanInviteOthers", "guestsCanModify", "guestsCanSeeOtherGuests", "eventType", "source", "attachments", "extendedProperties"}

func icsLine(name, value string, params ...string) *contentline.Line {
	l := contentline.NewLine(name, value)
	for i := 0; i+1 < len(params); i += 2 {
		l.SetParam(params[i], params[i+1])
	}
	return l
}

// timeLine writes a start, end, RECURRENCE-ID or EXDATE value in loc: a DATE for an all-day event, UTC with a Z, or local with a TZID.
func timeLine(name string, t time.Time, allDay bool, loc *time.Location) *contentline.Line {
	t = t.In(loc)
	switch {
	case allDay:
		return icsLine(name, t.Format("20060102"), "VALUE", "DATE")
	case loc.String() == "UTC":
		return icsLine(name, t.Format("20060102T150405")+"Z")
	}
	return icsLine(name, t.Format("20060102T150405"), "TZID", loc.String())
}

// versionOf is the remote version of a series: the master's ETag (what If-Match needs) and a hash of the instances' ETags.
func versionOf(master obj, excs []obj) string {
	tags := []string{}
	for _, x := range excs {
		tags = append(tags, str(x["id"])+"="+str(x["etag"]))
	}
	sort.Strings(tags)
	sum := sha256.Sum256([]byte(strings.Join(tags, "\n")))
	return str(master["etag"]) + "#" + hex.EncodeToString(sum[:6])
}

// masterEtag splits a version into the ETag If-Match needs.
func masterEtag(version string) string {
	if i := strings.LastIndexByte(version, '#'); i >= 0 {
		return version[:i]
	}
	return version
}

// eventToICS maps a master (or single) event and its instances to a VCALENDAR.
func eventToICS(master obj, excs []obj) ([]byte, error) {
	uid := str(master["iCalUID"])
	if uid == "" {
		uid = str(master["id"])
	}
	if uid == "" {
		return nil, fmt.Errorf("an event without an id")
	}
	root := contentline.NewComponent("VCALENDAR")
	root.Add(icsLine("VERSION", "2.0"))
	root.Add(icsLine("PRODID", "-//Harbour//Google Calendar//EN"))
	ev, err := vevent(master, uid)
	if err != nil {
		return nil, err
	}
	_, mloc, mAllDay, _ := gtime(sub(master, "start"))
	if rec := asList(master["recurrence"]); len(rec) > 0 {
		lines, err := recurrenceLines(rec)
		if err != nil {
			return nil, err
		}
		for _, l := range lines {
			ev.Add(l)
		}
		var exdates []time.Time
		for _, x := range excs {
			if str(x["status"]) == "cancelled" {
				if t, _, _, ok := gtime(sub(x, "originalStartTime")); ok {
					exdates = append(exdates, t)
				}
			}
		}
		sort.Slice(exdates, func(i, j int) bool { return exdates[i].Before(exdates[j]) })
		for _, t := range exdates {
			ev.Add(timeLine("EXDATE", t, mAllDay, mloc))
		}
	}
	root.AddChild(ev)
	for _, x := range excs {
		if str(x["status"]) == "cancelled" {
			continue
		}
		xe, err := vevent(x, uid)
		if err != nil {
			return nil, err
		}
		if t, _, allDay, ok := gtime(sub(x, "originalStartTime")); ok {
			xe.Add(timeLine("RECURRENCE-ID", t, allDay, mloc))
		}
		root.AddChild(xe)
	}
	return root.Bytes(), nil
}

// recurrenceLines parses Google's recurrence strings ("RRULE:FREQ=WEEKLY", "EXDATE;TZID=Europe/Amsterdam:20261119T190000") into lines.
func recurrenceLines(rec []any) ([]*contentline.Line, error) {
	var b strings.Builder
	b.WriteString("BEGIN:VEVENT\r\n")
	for _, r := range rec {
		s := strings.TrimSpace(str(r))
		if s == "" || strings.ContainsAny(s, "\r\n") {
			continue
		}
		b.WriteString(s + "\r\n")
	}
	b.WriteString("END:VEVENT\r\n")
	c, err := contentline.Parse([]byte(b.String()))
	if err != nil {
		return nil, fmt.Errorf("unreadable recurrence: %w", err)
	}
	return c.Lines, nil
}

// vevent maps the properties of one event.
func vevent(e obj, uid string) (*contentline.Component, error) {
	ev := contentline.NewComponent("VEVENT")
	ev.Add(icsLine("UID", contentline.Escape(uid)))
	stamp := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if t, err := time.Parse(time.RFC3339, str(e["updated"])); err == nil {
		stamp = t.UTC()
	}
	ev.Add(icsLine("DTSTAMP", stamp.Format("20060102T150405")+"Z"))
	start, loc, allDay, ok1 := gtime(sub(e, "start"))
	end, _, _, ok2 := gtime(sub(e, "end"))
	if !ok1 {
		return nil, fmt.Errorf("event %s: unreadable start", str(e["id"]))
	}
	if !ok2 {
		end = start
	}
	ev.Add(timeLine("DTSTART", start, allDay, loc))
	ev.Add(timeLine("DTEND", end, allDay, loc))
	for _, f := range []struct{ field, name string }{{"summary", "SUMMARY"}, {"description", "DESCRIPTION"}, {"location", "LOCATION"}} {
		if s := str(e[f.field]); s != "" {
			ev.Add(contentline.NewTextLine(f.name, s))
		}
	}
	if str(e["status"]) == "tentative" {
		ev.Add(icsLine("STATUS", "TENTATIVE"))
	}
	if str(e["transparency"]) == "transparent" {
		ev.Add(icsLine("TRANSP", "TRANSPARENT"))
	}
	switch str(e["visibility"]) {
	case "private":
		ev.Add(icsLine("CLASS", "PRIVATE"))
	case "confidential":
		ev.Add(icsLine("CLASS", "CONFIDENTIAL"))
	}
	extra := map[string]any{}
	if rem := sub(e, "reminders"); rem != nil {
		for _, o := range asList(rem["overrides"]) {
			if m, ok := o.(map[string]any); ok && str(m["method"]) == "popup" {
				a := contentline.NewComponent("VALARM")
				a.Add(icsLine("ACTION", "DISPLAY"))
				a.Add(contentline.NewTextLine("DESCRIPTION", "Reminder"))
				a.Add(icsLine("TRIGGER", fmt.Sprintf("-PT%dM", intOf(m["minutes"]))))
				ev.AddChild(a)
			}
		}
		if rem["useDefault"] == true || hasNonPopup(rem) {
			extra["reminders"] = rem
		}
	}
	if o := sub(e, "organizer"); str(o["email"]) != "" {
		l := icsLine("ORGANIZER", "mailto:"+str(o["email"]))
		if n := str(o["displayName"]); n != "" {
			l.SetParam("CN", n)
		}
		ev.Add(l)
	}
	for _, a := range asList(e["attendees"]) {
		am, ok := a.(map[string]any)
		if !ok || str(am["email"]) == "" {
			continue
		}
		l := icsLine("ATTENDEE", "mailto:"+str(am["email"]))
		if n := str(am["displayName"]); n != "" {
			l.SetParam("CN", n)
		}
		role := "REQ-PARTICIPANT"
		if am["optional"] == true {
			role = "OPT-PARTICIPANT"
		}
		l.SetParam("ROLE", role)
		partstat := map[string]string{"accepted": "ACCEPTED", "declined": "DECLINED", "tentative": "TENTATIVE"}[str(am["responseStatus"])]
		if partstat == "" {
			partstat = "NEEDS-ACTION"
		}
		l.SetParam("PARTSTAT", partstat)
		ev.Add(l)
	}
	for _, f := range extraFields {
		if v, ok := e[f]; ok && v != nil && !emptyField(f, v) {
			extra[f] = v
		}
	}
	names := make([]string, 0, len(extra))
	for n := range extra {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		l := contentline.NewTextLine("X-HARBOUR-GOOGLE", jsonText(extra[n]))
		l.SetParam("X-FIELD", n)
		ev.Add(l)
	}
	return ev, nil
}

func hasNonPopup(rem obj) bool {
	for _, o := range asList(rem["overrides"]) {
		if m, ok := o.(map[string]any); ok && str(m["method"]) != "popup" {
			return true
		}
	}
	return false
}

// emptyField is a field that says nothing: the default event type, or an empty list.
func emptyField(name string, v any) bool {
	switch name {
	case "eventType":
		return str(v) == "default"
	}
	switch x := v.(type) {
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

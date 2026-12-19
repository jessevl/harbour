// @file mapevent.go
// @description Graph events to iCalendar: one VCALENDAR per series (the master with its RRULE and EXDATEs, each exception as an override with its RECURRENCE-ID), times written in the event's own zone, HTML bodies reduced to text, and every field iCalendar lacks kept as an X-HARBOUR-GRAPH line.
// Used by: pull.go; golden tests in testdata/graph.
//
// Graph is asked for UTC (Prefer: outlook.timezone="UTC"); each time is then written in the zone the event was created in
// (originalStartTimeZone, Windows names mapped through recur.Zone), so a Dutch meeting stays 10:00 Europe/Berlin after a
// DST change. An all-day event is written as a DATE in that zone.
package msgraph

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/recur"
)

// graphFields are the fields kept as X-HARBOUR-GRAPH lines, in the order they are written.
var graphFields = []string{"importance", "isOnlineMeeting", "onlineMeeting", "onlineMeetingProvider", "responseRequested", "hideAttendees"}

// eventZone is the zone an event was created in.
func eventZone(e obj) *time.Location {
	tz := str(e["originalStartTimeZone"])
	if tz == "" {
		return time.UTC
	}
	return recur.Zone(tz, nil, time.UTC)
}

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

var (
	tagRe   = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	breakRe = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/li|/tr|/h[1-6])\b[^>]*>`)
	anyTag  = regexp.MustCompile(`(?s)<[^>]*>`)
	blanks  = regexp.MustCompile(`\n{3,}`)
)

// htmlToText reduces an HTML body to text without a parser: tags go, block ends become line breaks, entities are decoded.
func htmlToText(s string) string {
	s = tagRe.ReplaceAllString(s, "")
	s = breakRe.ReplaceAllString(s, "\n")
	s = anyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.TrimSpace(blanks.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

// bodyText is the DESCRIPTION of an event.
func bodyText(e obj) string {
	b := sub(e, "body")
	if strings.EqualFold(str(b["contentType"]), "html") {
		return htmlToText(str(b["content"]))
	}
	return strings.TrimSpace(str(b["content"]))
}

// versionOf is the remote version of a series: the master's ETag (what If-Match needs) and a hash of the exceptions' ETags.
func versionOf(master obj, excs []obj) string {
	tags := []string{}
	for _, x := range excs {
		tags = append(tags, str(x["id"])+"="+str(x["@odata.etag"]))
	}
	for _, c := range asList(master["cancelledOccurrences"]) {
		tags = append(tags, str(c))
	}
	sort.Strings(tags)
	sum := sha256.Sum256([]byte(strings.Join(tags, "\n")))
	return str(master["@odata.etag"]) + "#" + hex.EncodeToString(sum[:6])
}

// masterEtag splits a version into the ETag If-Match needs.
func masterEtag(version string) string {
	if i := strings.LastIndexByte(version, '#'); i >= 0 {
		return version[:i]
	}
	return version
}

// eventToICS maps a master (or single) event and its exceptions to a VCALENDAR.
func eventToICS(master obj, excs []obj) ([]byte, error) {
	uid := str(master["iCalUId"])
	if uid == "" {
		uid = str(master["id"])
	}
	if uid == "" {
		return nil, fmt.Errorf("an event without an id")
	}
	root := contentline.NewComponent("VCALENDAR")
	root.Add(icsLine("VERSION", "2.0"))
	root.Add(icsLine("PRODID", "-//Harbour//Microsoft Graph//EN"))
	loc := eventZone(master)
	allDay := isTrue(master, "isAllDay")
	ev, err := vevent(master, uid, loc, allDay)
	if err != nil {
		return nil, err
	}
	if rec := sub(master, "recurrence"); rec != nil {
		if rule := rruleOf(rec, allDay, loc); rule != "" {
			ev.Add(icsLine("RRULE", rule))
		}
		var exdates []time.Time
		for _, c := range asList(master["cancelledOccurrences"]) {
			if t, ok := occurrenceDate(str(c), master, loc); ok {
				exdates = append(exdates, t)
			}
		}
		for _, x := range excs {
			if isTrue(x, "isCancelled") {
				if t, ok := originalStart(x); ok {
					exdates = append(exdates, t)
				}
			}
		}
		sort.Slice(exdates, func(i, j int) bool { return exdates[i].Before(exdates[j]) })
		for _, t := range exdates {
			ev.Add(timeLine("EXDATE", t, allDay, loc))
		}
	}
	root.AddChild(ev)
	for _, x := range excs {
		if isTrue(x, "isCancelled") {
			continue
		}
		xe, err := vevent(x, uid, loc, isTrue(x, "isAllDay"))
		if err != nil {
			return nil, err
		}
		if t, ok := originalStart(x); ok {
			xe.Add(timeLine("RECURRENCE-ID", t, allDay, loc))
		}
		root.AddChild(xe)
	}
	return root.Bytes(), nil
}

func originalStart(x obj) (time.Time, bool) {
	t, err := time.Parse("2006-01-02T15:04:05Z", strings.TrimSuffix(strings.Split(str(x["originalStart"]), ".")[0], "Z")+"Z")
	return t, err == nil
}

// occurrenceDate turns "OID.<series>.2026-11-24" into the occurrence's start: that date at the master's time of day in its zone.
func occurrenceDate(id string, master obj, loc *time.Location) (time.Time, bool) {
	if len(id) < 10 {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation("2006-01-02", id[len(id)-10:], loc)
	if err != nil {
		return time.Time{}, false
	}
	start, ok := graphTime(sub(master, "start"))
	if !ok {
		return time.Time{}, false
	}
	s := start.In(loc)
	return time.Date(d.Year(), d.Month(), d.Day(), s.Hour(), s.Minute(), s.Second(), 0, loc), true
}

// vevent maps the properties of one event.
func vevent(e obj, uid string, loc *time.Location, allDay bool) (*contentline.Component, error) {
	ev := contentline.NewComponent("VEVENT")
	ev.Add(icsLine("UID", contentline.Escape(uid)))
	stamp := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if t, err := time.Parse(time.RFC3339, str(e["lastModifiedDateTime"])); err == nil {
		stamp = t.UTC()
	}
	ev.Add(icsLine("DTSTAMP", stamp.Format("20060102T150405")+"Z"))
	start, ok1 := graphTime(sub(e, "start"))
	end, ok2 := graphTime(sub(e, "end"))
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("event %s: unreadable start or end", str(e["id"]))
	}
	if allDay && !end.After(start) {
		end = start.AddDate(0, 0, 1)
	}
	ev.Add(timeLine("DTSTART", start, allDay, loc))
	ev.Add(timeLine("DTEND", end, allDay, loc))
	if s := str(e["subject"]); s != "" {
		ev.Add(contentline.NewTextLine("SUMMARY", s))
	}
	if d := bodyText(e); d != "" {
		ev.Add(contentline.NewTextLine("DESCRIPTION", d))
	}
	if l := str(sub(e, "location")["displayName"]); l != "" {
		ev.Add(contentline.NewTextLine("LOCATION", l))
	}
	extra := map[string]any{}
	switch showAs := str(e["showAs"]); showAs {
	case "free":
		ev.Add(icsLine("TRANSP", "TRANSPARENT"))
	case "tentative":
		ev.Add(icsLine("STATUS", "TENTATIVE"))
	case "oof", "workingElsewhere":
		extra["showAs"] = showAs
	}
	if isTrue(e, "isCancelled") {
		ev.Set(icsLine("STATUS", "CANCELLED"))
	}
	switch s := str(e["sensitivity"]); s {
	case "private":
		ev.Add(icsLine("CLASS", "PRIVATE"))
	case "confidential":
		ev.Add(icsLine("CLASS", "CONFIDENTIAL"))
	case "personal":
		extra["sensitivity"] = s
	}
	if isTrue(e, "isReminderOn") {
		a := contentline.NewComponent("VALARM")
		a.Add(icsLine("ACTION", "DISPLAY"))
		a.Add(contentline.NewTextLine("DESCRIPTION", "Reminder"))
		a.Add(icsLine("TRIGGER", fmt.Sprintf("-PT%dM", intOf(e["reminderMinutesBeforeStart"]))))
		ev.AddChild(a)
	}
	if cats := asList(e["categories"]); len(cats) > 0 {
		parts := make([]string, 0, len(cats))
		for _, c := range cats {
			parts = append(parts, contentline.Escape(str(c)))
		}
		ev.Add(icsLine("CATEGORIES", strings.Join(parts, ",")))
	}
	if o := sub(sub(e, "organizer"), "emailAddress"); str(o["address"]) != "" {
		l := icsLine("ORGANIZER", "mailto:"+str(o["address"]))
		if n := str(o["name"]); n != "" {
			l.SetParam("CN", n)
		}
		ev.Add(l)
	}
	for _, a := range asList(e["attendees"]) {
		am := a.(map[string]any)
		ea := sub(am, "emailAddress")
		if str(ea["address"]) == "" {
			continue
		}
		l := icsLine("ATTENDEE", "mailto:"+str(ea["address"]))
		if n := str(ea["name"]); n != "" {
			l.SetParam("CN", n)
		}
		role := map[string]string{"optional": "OPT-PARTICIPANT", "resource": "NON-PARTICIPANT"}[str(am["type"])]
		if role == "" {
			role = "REQ-PARTICIPANT"
		}
		l.SetParam("ROLE", role)
		l.SetParam("PARTSTAT", map[string]string{"accepted": "ACCEPTED", "declined": "DECLINED", "tentativelyAccepted": "TENTATIVE", "notResponded": "NEEDS-ACTION", "none": "NEEDS-ACTION"}[str(sub(am, "status")["response"])])
		ev.Add(l)
	}
	if b := sub(e, "body"); strings.EqualFold(str(b["contentType"]), "html") && str(b["content"]) != "" {
		extra["body"] = map[string]any{"contentType": "html", "content": str(b["content"])}
	}
	for _, f := range graphFields {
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
		l := contentline.NewTextLine("X-HARBOUR-GRAPH", jsonText(extra[n]))
		l.SetParam("X-FIELD", n)
		ev.Add(l)
	}
	return ev, nil
}

// emptyField is a field that says nothing: the default importance, an unknown meeting provider, a false flag that is the default.
func emptyField(name string, v any) bool {
	switch name {
	case "importance":
		return str(v) == "normal"
	case "onlineMeetingProvider":
		return str(v) == "unknown" || str(v) == ""
	case "isOnlineMeeting", "hideAttendees":
		return v == false
	case "responseRequested":
		return v == true
	}
	return false
}

// minutesOf reads "-PT15M", "-PT1H" or "-P1D" from a trigger as minutes before the start.
func minutesOf(trigger string) (int, bool) {
	t := strings.TrimPrefix(strings.TrimSpace(trigger), "-")
	if t == trigger || !strings.HasPrefix(t, "P") {
		return 0, false
	}
	total, num := 0, ""
	for _, c := range strings.TrimPrefix(t, "P") {
		switch {
		case c >= '0' && c <= '9':
			num += string(c)
		case c == 'T':
		default:
			n, _ := strconv.Atoi(num)
			num = ""
			switch c {
			case 'W':
				total += n * 7 * 24 * 60
			case 'D':
				total += n * 24 * 60
			case 'H':
				total += n * 60
			case 'M':
				total += n
			case 'S':
			default:
				return 0, false
			}
		}
	}
	return total, true
}

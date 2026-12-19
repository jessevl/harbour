// @file mapevent_push.go
// @description iCalendar to Graph events: the master's payload (with the recurrence Graph can express), each override's payload and the cancelled occurrences, for the push of an event changed in Harbour.
// Used by: push.go.
//
// Attendees and the organizer are not sent: a PATCH that carries attendees can send invitations, and a person
// editing a private line of their own would trigger it. What is settable and kept in X-HARBOUR-GRAPH goes back as it was; the
// read-only `onlineMeeting` does not.
package msgraph

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/recur"
)

// settableFields are the X-HARBOUR-GRAPH fields a write may carry (onlineMeeting is read-only at Graph).
var settableFields = []string{"importance", "isOnlineMeeting", "onlineMeetingProvider", "responseRequested", "hideAttendees"}

type override struct {
	RID     time.Time
	Payload obj
}

// pushEvent is a stored event ready for Graph.
type pushEvent struct {
	Master    obj
	Overrides []override
	Exdates   []time.Time
	Series    bool
}

// graphDT writes a DTSTART or DTEND value as a dateTimeTimeZone, in the zone it was written in.
func graphDT(l *contentline.Line, root *contentline.Component) (obj, time.Time, bool, error) {
	ts, dateOnly, floating, err := recur.DateTime(l, root, time.UTC)
	if err != nil || len(ts) == 0 {
		return nil, time.Time{}, false, fmt.Errorf("unreadable %s", l.Name)
	}
	t := ts[0]
	if dateOnly {
		return obj{"dateTime": t.Format("2006-01-02") + "T00:00:00", "timeZone": "UTC"}, t, true, nil
	}
	tzid, has := l.Param("TZID")
	if !has || floating {
		return obj{"dateTime": t.UTC().Format("2006-01-02T15:04:05"), "timeZone": "UTC"}, t, false, nil
	}
	zone := recur.Zone(tzid, root, time.UTC)
	return obj{"dateTime": t.In(zone).Format("2006-01-02T15:04:05"), "timeZone": zone.String()}, t, false, nil
}

// graphFieldsOf reads the X-HARBOUR-GRAPH lines of a component.
func graphFieldsOf(c *contentline.Component) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, l := range c.All("X-HARBOUR-GRAPH") {
		if name, ok := l.Param("X-FIELD"); ok && name != "" {
			out[name] = json.RawMessage(l.Text())
		}
	}
	return out
}

func eventPayload(root, c *contentline.Component) (obj, error) {
	p := obj{}
	text := func(n string) string {
		if l := c.Get(n); l != nil {
			return l.Text()
		}
		return ""
	}
	fields := graphFieldsOf(c)
	desc := text("DESCRIPTION")
	p["subject"] = text("SUMMARY")
	p["body"] = obj{"contentType": "text", "content": desc}
	if raw, ok := fields["body"]; ok {
		var b obj
		if json.Unmarshal(raw, &b) == nil && htmlToText(str(b["content"])) == strings.TrimSpace(desc) {
			p["body"] = b // the description was not edited: the HTML goes back as it was
		}
	}
	startLine := c.Get("DTSTART")
	if startLine == nil {
		return nil, fmt.Errorf("an event without DTSTART")
	}
	start, _, allDay, err := graphDT(startLine, root)
	if err != nil {
		return nil, err
	}
	p["start"], p["isAllDay"] = start, allDay
	switch {
	case c.Get("DTEND") != nil:
		end, _, _, err := graphDT(c.Get("DTEND"), root)
		if err != nil {
			return nil, err
		}
		p["end"] = end
	default:
		end := obj{"timeZone": start["timeZone"]}
		wall, _ := time.Parse("2006-01-02T15:04:05", str(start["dateTime"]))
		if allDay {
			wall = wall.AddDate(0, 0, 1)
		}
		end["dateTime"] = wall.Format("2006-01-02T15:04:05")
		p["end"] = end
	}
	p["location"] = obj{"displayName": text("LOCATION")}
	showAs := "busy"
	switch {
	case strings.EqualFold(text("TRANSP"), "TRANSPARENT"):
		showAs = "free"
	case strings.EqualFold(text("STATUS"), "TENTATIVE"):
		showAs = "tentative"
	default:
		var s string
		if json.Unmarshal(fields["showAs"], &s) == nil && s != "" {
			showAs = s
		}
	}
	p["showAs"] = showAs
	switch strings.ToUpper(text("CLASS")) {
	case "PRIVATE":
		p["sensitivity"] = "private"
	case "CONFIDENTIAL":
		p["sensitivity"] = "confidential"
	default:
		p["sensitivity"] = "normal"
		var s string
		if json.Unmarshal(fields["sensitivity"], &s) == nil && s != "" {
			p["sensitivity"] = s
		}
	}
	p["isReminderOn"] = false
	for _, a := range c.Find("VALARM") {
		if tr := a.Get("TRIGGER"); tr != nil {
			if m, ok := minutesOf(tr.Value); ok {
				p["isReminderOn"], p["reminderMinutesBeforeStart"] = true, m
				break
			}
		}
	}
	cats := []string{}
	for _, l := range c.All("CATEGORIES") {
		cats = append(cats, l.TextList()...)
	}
	p["categories"] = cats
	for _, f := range settableFields {
		if raw, ok := fields[f]; ok {
			var v any
			if json.Unmarshal(raw, &v) == nil {
				p[f] = v
			}
		}
	}
	return p, nil
}

// icsToGraph maps a stored VCALENDAR to what Graph takes.
func icsToGraph(data []byte) (*pushEvent, error) {
	root, err := contentline.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("unreadable event: %w", err)
	}
	pe := &pushEvent{}
	var master *contentline.Component
	for _, ev := range root.Find("VEVENT") {
		if ev.Get("RECURRENCE-ID") == nil && master == nil {
			master = ev
		}
	}
	if master == nil {
		return nil, fmt.Errorf("a series without its master")
	}
	payload, err := eventPayload(root, master)
	if err != nil {
		return nil, err
	}
	pe.Master = payload
	if rr := master.Get("RRULE"); rr != nil {
		tz := str(sub(payload, "start")["timeZone"])
		wall, _ := time.Parse("2006-01-02T15:04:05", str(sub(payload, "start")["dateTime"]))
		rec, ok := recurrenceOf(strings.TrimPrefix(rr.Value, "RRULE:"), wall, tz)
		if !ok {
			return nil, errNoPattern
		}
		payload["recurrence"] = rec
		pe.Series = true
	}
	for _, l := range master.All("EXDATE") {
		ts, _, _, err := recur.DateTime(l, root, time.UTC)
		if err == nil {
			pe.Exdates = append(pe.Exdates, ts...)
		}
	}
	for _, ev := range root.Find("VEVENT") {
		rid := ev.Get("RECURRENCE-ID")
		if rid == nil {
			continue
		}
		ts, _, _, err := recur.DateTime(rid, root, time.UTC)
		if err != nil || len(ts) == 0 {
			continue
		}
		p, err := eventPayload(root, ev)
		if err != nil {
			return nil, err
		}
		pe.Overrides = append(pe.Overrides, override{RID: ts[0], Payload: p})
		pe.Series = true
	}
	return pe, nil
}

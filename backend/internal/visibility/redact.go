// @file redact.go
// @description Redaction: what each level keeps of a stored calendar object (RedactCalendar) and of its JSON model (RedactEvent), the place category, and the ETag a lower level gets.
// Used by: internal/dav (every calendar answer), internal/calendar (range, objects, search, preview).
//
// RedactCalendar builds a new tree from the stored one. Kept lines keep their raw bytes, so a busy answer to a phone
// is still the client's own formatting. Everything returns the stored tree itself unless a hidden
// override or a private one has to go. RedactEvent is the JSON twin; a test asserts the two agree on every golden fixture.
package visibility

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/props"
)

// RedactionVersion is part of the ETag of a redacted object; raise it when the rules above change.
const RedactionVersion = 2

// X-APPLE-TRAVEL-DURATION is kept at titles with X-HARBOUR-TRAVEL, so both tell the same travel time.
// busyKeep are the lines every level keeps.
var busyKeep = map[string]bool{
	"UID": true, "DTSTAMP": true, "DTSTART": true, "DTEND": true, "DURATION": true, "RRULE": true, "RDATE": true,
	"EXDATE": true, "RECURRENCE-ID": true, "SEQUENCE": true, "STATUS": true, "TRANSP": true,
}

// titlesProps are the registry properties kept at titles: those whose level is "titles".
var titlesProps = func() map[string]bool {
	m := map[string]bool{}
	for _, p := range props.All {
		if p.Level == "titles" {
			m[p.Name] = true
		}
	}
	return m
}()

var meetingHosts = []string{"teams.microsoft.com", "teams.live.com", "zoom.us", "meet.google.com", "whereby.com", "webex.com", "meet.jit.si"}

// PlaceCategory reduces a component's location to "online", "office", "out" or "".
func PlaceCategory(comp *contentline.Component, work bool) string {
	for _, name := range []string{"CONFERENCE", "X-MICROSOFT-SKYPETEAMSMEETINGURL", "X-GOOGLE-CONFERENCE"} {
		if comp.Get(name) != nil {
			return "online"
		}
	}
	text := func(name string) string {
		if l := comp.Get(name); l != nil {
			return l.Text()
		}
		return ""
	}
	return placeCategory(text("LOCATION"), text("DESCRIPTION"), text("URL"), work)
}

func placeCategory(location, description, url string, work bool) string {
	for _, s := range []string{location, description, url} {
		low := strings.ToLower(s)
		for _, h := range meetingHosts {
			if strings.Contains(low, h) {
				return "online"
			}
		}
	}
	switch {
	case strings.TrimSpace(location) == "":
		return ""
	case work:
		return "office"
	}
	return "out"
}

// RedactedETag is the ETag served for an object at a level below everything: it changes with the stored ETag, the
// level and the redaction version, so a phone refetches when any of them does. Hidden has none.
func RedactedETag(stored string, level Level) string {
	switch level {
	case Everything:
		return stored
	case Hidden:
		return ""
	}
	sum := sha256.Sum256([]byte(stored + "|" + level.String() + "|v" + string(rune('0'+RedactionVersion))))
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// RedactCalendar returns the object as the viewer sees it at objLevel, or nil when it is hidden. Each VEVENT is judged
// by its own lines (ComponentLevel); an override that is hidden becomes an EXDATE of the master.
func RedactCalendar(root *contentline.Component, objLevel Level, c *calstore.Collection, v Viewer, s *Service) *contentline.Component {
	if objLevel == Hidden || root == nil {
		return nil
	}
	type kept struct {
		comp  *contentline.Component
		level Level
	}
	var comps []kept
	var hiddenIDs []*contentline.Line // RECURRENCE-ID lines of hidden overrides
	var master *contentline.Component
	allEverything := true
	for _, ch := range root.Children {
		if ch.Name != "VEVENT" {
			continue
		}
		lv := objLevel
		if s != nil {
			lv = Min(objLevel, s.ComponentLevel(v, c, objLevel, ch))
		}
		if lv == Hidden {
			allEverything = false
			if rid := ch.Get("RECURRENCE-ID"); rid != nil {
				hiddenIDs = append(hiddenIDs, rid)
			}
			continue
		}
		if lv != Everything {
			allEverything = false
		}
		comps = append(comps, kept{ch, lv})
		if master == nil && ch.Get("RECURRENCE-ID") == nil {
			master = ch
		}
	}
	if len(comps) == 0 {
		return nil
	}
	if allEverything && objLevel == Everything {
		return root
	}

	out := root.Clone()
	out.Remove(func(l *contentline.Line) bool {
		switch strings.ToUpper(l.Name) {
		case "VERSION", "PRODID", "CALSCALE":
			return false
		}
		return true
	})
	// Rebuild the children: the components that stay (redacted), then the time zones they refer to.
	keptSet := map[*contentline.Component]Level{}
	for _, k := range comps {
		keptSet[k.comp] = k.level
	}
	var tzs []*contentline.Component
	for _, ch := range root.Children {
		if ch.Name == "VTIMEZONE" {
			tzs = append(tzs, ch)
		}
	}
	for _, ch := range append([]*contentline.Component(nil), out.Children...) {
		out.RemoveChild(ch)
	}
	var redacted []*contentline.Component
	for _, k := range comps {
		rc := k.comp.Clone()
		if k.level != Everything {
			redactComponent(rc, k.level, c.Work)
		}
		redacted = append(redacted, rc)
	}
	// A hidden override leaves the series with an EXDATE, so phones do not show the occurrence it replaced.
	for _, rid := range hiddenIDs {
		for _, rc := range redacted {
			if rc.Get("RECURRENCE-ID") != nil || (rc.Get("RRULE") == nil && rc.Get("RDATE") == nil) {
				continue
			}
			ex := contentline.NewLine("EXDATE", rid.Value)
			for _, p := range rid.Params {
				ex.SetParam(p.Name, p.Values...)
			}
			rc.Add(ex)
			break
		}
	}
	// Time zones stay when a kept line names them.
	used := map[string]bool{}
	for _, rc := range redacted {
		collectTZIDs(rc, used)
	}
	for _, tz := range tzs {
		if id := tz.Get("TZID"); id != nil && used[id.Value] {
			out.AddChild(tz.Clone())
		}
	}
	for _, rc := range redacted {
		out.AddChild(rc)
	}
	return out
}

func collectTZIDs(c *contentline.Component, used map[string]bool) {
	for _, l := range c.Lines {
		if id, ok := l.Param("TZID"); ok {
			used[id] = true
		}
	}
	for _, ch := range c.Children {
		collectTZIDs(ch, used)
	}
}

// redactComponent drops the lines and children a level does not keep, in place.
func redactComponent(c *contentline.Component, level Level, work bool) {
	cat := ""
	if level == BusyPlace || level == Titles { // titles includes busy-place: the coarse place, never the real location
		cat = PlaceCategory(c, work)
	}
	c.Remove(func(l *contentline.Line) bool {
		name := strings.ToUpper(l.Name)
		switch {
		case busyKeep[name]:
			return false
		case level == Titles && (name == "SUMMARY" || name == "X-APPLE-TRAVEL-DURATION" || titlesProps[name]):
			return false
		}
		return true
	})
	for _, ch := range append([]*contentline.Component(nil), c.Children...) {
		c.RemoveChild(ch) // VALARMs and anything else
	}
	if level != Titles {
		c.Set(contentline.NewTextLine("SUMMARY", "Busy"))
	}
	if cat != "" {
		c.Set(contentline.NewTextLine("LOCATION", cat))
	}
}

// RedactEvent is the JSON twin of RedactCalendar for one event of the model. The place category is read from the
// event's own fields (location, description and URL); use RedactEventAt with PlaceCategory when the stored component
// is at hand, since a conference property cannot be seen in the model.
func RedactEvent(ev ical.Event, level Level, work bool) ical.Event {
	return RedactEventAt(ev, level, placeCategory(ev.Location, ev.Description, ev.URL, work))
}

// RedactEventAt is RedactEvent with the place category already known (PlaceCategory of the stored component).
func RedactEventAt(ev ical.Event, level Level, category string) ical.Event {
	if level == Everything {
		return ev
	}
	out := ical.Event{
		UID: ev.UID, Start: ev.Start, End: ev.End, AllDay: ev.AllDay, RRule: ev.RRule, ExDates: ev.ExDates, RDates: ev.RDates,
		Status: ev.Status, Transp: ev.Transp, Sequence: ev.Sequence, Summary: "Busy",
	}
	if level == Hidden {
		return ical.Event{}
	}
	if level == BusyPlace || level == Titles { // titles includes busy-place: the coarse place, never the real location
		out.Location = category
	}
	if level == Titles {
		out.Summary = ev.Summary
		out.For = ev.For
		out.Car = ev.Car
		out.Travel = ev.Travel
	}
	return out
}

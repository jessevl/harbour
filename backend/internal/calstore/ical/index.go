// @file index.go
// @description Validate (the RFC 4791 preconditions for a stored object), ReadIndex (the index columns of an event, from its text) and SourceMessage (its `sourceMessage` column alone).
// Used by: internal/calstore (Put), internal/calendar (the events of a thread), migrations (036e), tests.
package ical

import (
	"strings"
	"time"
	"unicode/utf8"

	"harbour/internal/calstore/idx"
	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/recur"
)

// Validate checks a parsed object against the collection's component ("VEVENT"). The errors are
// *InvalidError values named after the CalDAV preconditions.
func Validate(root *contentline.Component, component string) error {
	if root.Name != "VCALENDAR" {
		return invalid("valid-calendar-data", "the object is a %s, not a VCALENDAR", root.Name)
	}
	if v := root.Get("VERSION"); v != nil && strings.TrimSpace(v.Value) != "2.0" {
		return invalid("valid-calendar-data", "VERSION %s is not 2.0", v.Value)
	}
	if root.Get("METHOD") != nil {
		return invalid("valid-calendar-object-resource", "a stored object has no METHOD")
	}
	if err := root.Check(); err != nil {
		return invalid("valid-calendar-data", "%v", err)
	}
	var uid string
	masters := 0
	n := 0
	for _, c := range root.Children {
		if c.Name == "VTIMEZONE" {
			continue
		}
		if c.Name != component {
			return invalid("supported-calendar-component", "%s is not allowed in this collection (only %s)", c.Name, component)
		}
		n++
		u := c.Get("UID")
		if u == nil || strings.TrimSpace(u.Value) == "" {
			return invalid("valid-calendar-data", "a %s has no UID", c.Name)
		}
		if uid == "" {
			uid = u.Value
		} else if u.Value != uid {
			return invalid("valid-calendar-object-resource", "the components have different UIDs")
		}
		if c.Get("RECURRENCE-ID") == nil {
			masters++
		}
	}
	if n == 0 {
		return invalid("valid-calendar-data", "no %s in the object", component)
	}
	if masters > 1 {
		return invalid("valid-calendar-object-resource", "more than one %s without RECURRENCE-ID", component)
	}
	return nil
}

// UID returns the object's UID ("" when there is none).
func UID(root *contentline.Component) string {
	if m, _ := split(root); m != nil {
		if u := m.Get("UID"); u != nil {
			return strings.TrimSpace(u.Value)
		}
	}
	return ""
}

// ReadIndex reads the index columns of an event from its master component. A recurrence rule that recur cannot read
// does not fail the write: the object is indexed as recurring without an end, which is a superset for any query.
func ReadIndex(root *contentline.Component, display *time.Location) (idx.Index, error) {
	if display == nil {
		display = time.UTC
	}
	var ix idx.Index
	m, _ := split(root)
	if m == nil {
		return ix, invalid("valid-calendar-data", "no component in the object")
	}
	text := func(name string) string {
		if l := m.Get(name); l != nil {
			return l.Text()
		}
		return ""
	}
	ix.Summary = capText(text("SUMMARY"), 1000)
	ix.Location = capText(text("LOCATION"), 1000)
	ix.Notes = capText(text("DESCRIPTION"), 10_000)
	if l := m.Get(props.PropPlace); l != nil {
		ix.Place = strings.TrimSpace(l.Value)
	}
	ix.SourceMessage = sourceOf(m)
	ix.Transp = upperOr(m, "TRANSP", "OPAQUE")
	ix.Status = upperOr(m, "STATUS", "")
	ix.Class = upperOr(m, "CLASS", "PUBLIC")
	for _, l := range m.All(props.PropFor) {
		for _, p := range l.TextList() {
			if p = strings.TrimSpace(p); p != "" {
				ix.For = append(ix.For, p)
			}
		}
	}

	if l := m.Get("DTSTART"); l != nil {
		if ts, dateOnly, _, err := recur.DateTime(l, root, display); err == nil && len(ts) > 0 {
			ix.DTStart, ix.AllDay = ts[0], dateOnly
			ix.TZID, _ = l.Param("TZID")
			ix.DTEnd = ix.DTStart
			switch {
			case m.Get("DTEND") != nil:
				if te, _, _, err := recur.DateTime(m.Get("DTEND"), root, display); err == nil && len(te) > 0 {
					ix.DTEnd = te[0]
				}
			case m.Get("DURATION") != nil:
				if neg, days, d, ok := parseDur(m.Get("DURATION").Value); ok && !neg {
					ix.DTEnd = ix.DTStart.AddDate(0, 0, days).Add(d)
				}
			case dateOnly:
				ix.DTEnd = ix.DTStart.AddDate(0, 0, 1)
			}
		}
	}
	if s, e, recurs, err := recur.Span(root, display); err == nil {
		ix.RangeStart, ix.RangeEnd, ix.Recurs = s, e, recurs
	} else if !ix.DTStart.IsZero() {
		ix.RangeStart, ix.RangeEnd = ix.DTStart, ix.DTEnd
		if m.Get("RRULE") != nil || m.Get("RDATE") != nil {
			ix.Recurs, ix.RangeEnd = true, recur.Unbounded
		}
	}
	return ix, nil
}

func upperOr(m *contentline.Component, name, def string) string {
	if l := m.Get(name); l != nil && strings.TrimSpace(l.Value) != "" {
		return strings.ToUpper(strings.TrimSpace(l.Value))
	}
	return def
}

// capText cuts s to at most n bytes without splitting a UTF-8 sequence.
func capText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// SourceMessage is the Message-ID in an event's X-HARBOUR-SOURCE (the mail it was made from), as the `sourceMessage`
// index column holds it; "" when there is none. Migration 036e backfills the column with it.
func SourceMessage(root *contentline.Component) string {
	m, _ := split(root)
	if m == nil {
		return ""
	}
	return sourceOf(m)
}

func sourceOf(m *contentline.Component) string {
	if l := m.Get(props.PropSource); l != nil {
		return capText(BareMessageID(l.Value), 998)
	}
	return ""
}

// BareMessageID is a Message-ID without its angle brackets and spaces, the one form `sourceMessage` is compared in:
// Harbour writes X-HARBOUR-SOURCE in both forms, and mail caches Message-IDs as the message carries them.
func BareMessageID(s string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(s), "<>"))
}

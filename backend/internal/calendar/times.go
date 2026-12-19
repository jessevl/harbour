// @file times.go
// @description Small time helpers of the event endpoints: JSON date-times to instants, instants back in the form of another value, and the line edits a series split needs (RRULE ends, EXDATE and RDATE filtering).
// Used by: events.go, split.go.
package calendar

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/recur"
)

var emptyRoot = contentline.NewComponent("VCALENDAR")

// instantOf turns a JSON start, end or exception time into an instant. A floating value is read in tz.
func instantOf(dt ical.DateTime, root *contentline.Component, tz *time.Location) (t time.Time, dateOnly bool, err error) {
	if root == nil {
		root = emptyRoot
	}
	switch {
	case dt.Date != "":
		d, err := time.Parse("2006-01-02", dt.Date)
		if err != nil {
			return t, true, fmt.Errorf("%q is not a date", dt.Date)
		}
		return recur.Resolve(d.Year(), d.Month(), d.Day(), 0, 0, 0, tz), true, nil
	case dt.DateTime == "":
		return t, false, fmt.Errorf("a time needs a date or a dateTime")
	}
	s := dt.DateTime
	if strings.HasSuffix(s, "Z") {
		u, err := time.Parse("2006-01-02T15:04:05Z", s)
		if err != nil {
			return t, false, fmt.Errorf("%q is not a date-time", s)
		}
		return u, false, nil
	}
	w, err := time.Parse("2006-01-02T15:04:05", s)
	if err != nil {
		return t, false, fmt.Errorf("%q is not a date-time (YYYY-MM-DDTHH:MM:SS)", s)
	}
	loc := tz
	if dt.TZID != "" {
		loc = recur.Zone(dt.TZID, root, tz)
	}
	return recur.Resolve(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), loc), false, nil
}

// likeStart writes the instant t in the form of like: a date, UTC, a zone, or floating.
func likeStart(t time.Time, like ical.DateTime, root *contentline.Component, tz *time.Location) ical.DateTime {
	switch {
	case like.Date != "":
		return ical.DateTime{Date: t.In(tz).Format("2006-01-02")}
	case strings.HasSuffix(like.DateTime, "Z"):
		return ical.DateTime{DateTime: t.UTC().Format("2006-01-02T15:04:05") + "Z"}
	case like.TZID != "":
		return ical.DateTime{DateTime: t.In(recur.Zone(like.TZID, root, tz)).Format("2006-01-02T15:04:05"), TZID: like.TZID}
	}
	return ical.DateTime{DateTime: t.In(tz).Format("2006-01-02T15:04:05")}
}

// masterOf is the VEVENT without a RECURRENCE-ID.
func masterOf(root *contentline.Component) *contentline.Component {
	for _, c := range root.Children {
		if c.Name == "VEVENT" && c.Get("RECURRENCE-ID") == nil {
			return c
		}
	}
	return nil
}

// touch sets DTSTAMP and LAST-MODIFIED and raises SEQUENCE, as every JSON write does.
func touch(c *contentline.Component) {
	stamp := ical.Now().UTC().Format("20060102T150405Z")
	set := func(name, v string) {
		if l := c.Get(name); l != nil {
			l.Value = v
		} else {
			c.Add(contentline.NewLine(name, v))
		}
	}
	set("DTSTAMP", stamp)
	set("LAST-MODIFIED", stamp)
	n := 0
	if l := c.Get("SEQUENCE"); l != nil {
		n, _ = strconv.Atoi(strings.TrimSpace(l.Value))
	}
	set("SEQUENCE", strconv.Itoa(n+1))
}

// ruleParts splits an RRULE value into its parts in order.
func ruleParts(v string) []string {
	var out []string
	for _, p := range strings.Split(strings.TrimSpace(v), ";") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ruleCount returns the COUNT of a rule (0 when it has none).
func ruleCount(v string) int {
	for _, p := range ruleParts(v) {
		if strings.HasPrefix(strings.ToUpper(p), "COUNT=") {
			n, _ := strconv.Atoi(p[6:])
			return n
		}
	}
	return 0
}

// withEnd returns the rule with its COUNT and UNTIL replaced by count (when > 0) or until (when not empty).
func withEnd(v string, count int, until string) string {
	var out []string
	for _, p := range ruleParts(v) {
		u := strings.ToUpper(p)
		if strings.HasPrefix(u, "COUNT=") || strings.HasPrefix(u, "UNTIL=") {
			continue
		}
		out = append(out, p)
	}
	switch {
	case count > 0:
		out = append(out, "COUNT="+strconv.Itoa(count))
	case until != "":
		out = append(out, "UNTIL="+until)
	}
	return strings.Join(out, ";")
}

// untilBefore is an UNTIL value that ends the series just before t, written in the type of DTSTART (RFC 5545 §3.3.10).
func untilBefore(t time.Time, like ical.DateTime, tz *time.Location) string {
	switch {
	case like.Date != "":
		return t.In(tz).AddDate(0, 0, -1).Format("20060102")
	case strings.HasSuffix(like.DateTime, "Z") || like.TZID != "":
		return t.Add(-time.Second).UTC().Format("20060102T150405Z")
	}
	return t.Add(-time.Second).In(tz).Format("20060102T150405")
}

// filterDates keeps the values of the EXDATE or RDATE lines of c for which keep is true; emptied lines go.
func filterDates(root, c *contentline.Component, name string, tz *time.Location, keep func(time.Time) bool) {
	for _, l := range c.All(name) {
		var kept []string
		changed := false
		for _, raw := range strings.Split(strings.TrimSpace(l.Value), ",") {
			one := l.Clone()
			one.Value = raw
			ts, _, _, err := recur.DateTime(one, root, tz)
			if err != nil || len(ts) == 0 || keep(ts[0]) {
				kept = append(kept, raw)
			} else {
				changed = true
			}
		}
		switch {
		case !changed:
		case len(kept) == 0:
			line := l
			c.Remove(func(x *contentline.Line) bool { return x == line })
		default:
			l.Value = strings.Join(kept, ",")
		}
	}
}

// ridOf is the RECURRENCE-ID instant of an override.
func ridOf(root, c *contentline.Component, tz *time.Location) (time.Time, bool) {
	l := c.Get("RECURRENCE-ID")
	if l == nil {
		return time.Time{}, false
	}
	ts, _, _, err := recur.DateTime(l, root, tz)
	if err != nil || len(ts) == 0 {
		return time.Time{}, false
	}
	return ts[0], true
}

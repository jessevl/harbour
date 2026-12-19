// @file tz.go
// @description The household's time zone as a VTIMEZONE inside a VCALENDAR, for `calendar-timezone`, and the hue colours of calendars as Apple's `#RRGGBBFF`.
// Used by: props.go.
//
// The VTIMEZONE lists the transitions of the last year and the next five as RDATEs, so it needs no RRULE reading in the
// client and is exact for any zone Go knows. Hue strokes are the light values of Frameer's hue tokens
// (frontend/src/styles/hues.css); coral is never a hue.
package dav

import (
	"fmt"
	"strings"
	"time"
)

var hueStroke = map[string]string{
	"gray": "8C857D", "brown": "A0714F", "orange": "D9772B", "yellow": "C99A06", "green": "3E9A5B",
	"teal": "2A9690", "blue": "3F7FD1", "purple": "7F62D1", "pink": "CF5C8E", "red": "CC4B3E",
}

// hueColor is the calendar-color of a hue ("#RRGGBBFF"). An unknown hue is gray.
func hueColor(hue string) string {
	c, ok := hueStroke[hue]
	if !ok {
		c = hueStroke["gray"]
	}
	return "#" + c + "FF"
}

func tzOffset(sec int) string {
	sign := '+'
	if sec < 0 {
		sign, sec = '-', -sec
	}
	return fmt.Sprintf("%c%02d%02d", sign, sec/3600, sec%3600/60)
}

type tzKey struct {
	dst      bool
	from, to int
	name     string
}

// vtimezoneCalendar renders a VCALENDAR holding only the VTIMEZONE of loc.
func vtimezoneCalendar(loc *time.Location) string {
	now := time.Now().In(loc)
	t := time.Date(now.Year()-1, 1, 1, 0, 0, 0, 0, loc)
	last := time.Date(now.Year()+6, 1, 1, 0, 0, 0, 0, loc)
	type group struct {
		key    tzKey
		first  string
		rdates []string
	}
	var groups []*group
	byKey := map[tzKey]*group{}
	// Transitions are found by scanning day by day and bisecting to the second: Time.ZoneBounds is not used, because
	// its answer for dates past the zone table is not reliable across platforms. The scan is bounded by the years.
	for step := 0; t.Before(last) && step < 3000; step++ {
		nextDay := t.AddDate(0, 0, 1)
		_, fromOff := t.Zone()
		if _, toOff := nextDay.Zone(); toOff == fromOff && t.IsDST() == nextDay.IsDST() {
			t = nextDay
			continue
		}
		lo, hi := t, nextDay
		for hi.Sub(lo) > time.Second {
			mid := lo.Add(hi.Sub(lo) / 2)
			if _, o := mid.Zone(); o == fromOff && mid.IsDST() == t.IsDST() {
				lo = mid
			} else {
				hi = mid
			}
		}
		end := hi
		next := end.In(loc)
		name, toOff := next.Zone()
		local := end.Add(time.Duration(fromOff) * time.Second).UTC().Format("20060102T150405")
		k := tzKey{dst: next.IsDST(), from: fromOff, to: toOff, name: name}
		g := byKey[k]
		if g == nil {
			g = &group{key: k, first: local}
			byKey[k] = g
			groups = append(groups, g)
		}
		g.rdates = append(g.rdates, local)
		t = end
	}
	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\r\n") }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Harbour//DAV//EN")
	line("BEGIN:VTIMEZONE")
	line("TZID:" + loc.String())
	if len(groups) == 0 {
		name, off := now.Zone()
		line("BEGIN:STANDARD")
		line("DTSTART:19700101T000000")
		line("TZOFFSETFROM:" + tzOffset(off))
		line("TZOFFSETTO:" + tzOffset(off))
		line("TZNAME:" + name)
		line("END:STANDARD")
	}
	for _, g := range groups {
		kind := "STANDARD"
		if g.key.dst {
			kind = "DAYLIGHT"
		}
		line("BEGIN:" + kind)
		line("DTSTART:" + g.first)
		line("TZOFFSETFROM:" + tzOffset(g.key.from))
		line("TZOFFSETTO:" + tzOffset(g.key.to))
		line("TZNAME:" + g.key.name)
		line("RDATE:" + strings.Join(g.rdates, ","))
		line("END:" + kind)
	}
	line("END:VTIMEZONE")
	line("END:VCALENDAR")
	return b.String()
}

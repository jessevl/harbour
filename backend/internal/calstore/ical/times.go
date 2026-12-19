// @file times.go
// @description Conversions between iCalendar date and date-time values and the JSON DateTime, plus ISO 8601 durations.
// Used by: read.go, apply.go, index.go.
//
// Values are converted by their text, not through time.Time, so a value read and written back keeps its wall clock,
// its TZID and its form (date, local, UTC or floating). Instants come from recur.DateTime, which owns zone rules.
package ical

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/recur"
)

// dtValues splits the value of a date-time line (EXDATE and RDATE may hold lists).
func dtValues(l *contentline.Line) []string {
	var out []string
	for _, v := range strings.Split(l.Value, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// valueToDT turns one value of line l into the JSON form.
func valueToDT(v string, l *contentline.Line) DateTime {
	if vt, _ := l.Param("VALUE"); strings.EqualFold(vt, "DATE") || (len(v) == 8 && !strings.Contains(v, "T")) {
		if len(v) >= 8 {
			return DateTime{Date: v[0:4] + "-" + v[4:6] + "-" + v[6:8]}
		}
	}
	if len(v) < 15 {
		return DateTime{DateTime: v}
	}
	out := DateTime{DateTime: v[0:4] + "-" + v[4:6] + "-" + v[6:8] + "T" + v[9:11] + ":" + v[11:13] + ":" + v[13:15]}
	if strings.HasSuffix(v, "Z") || strings.HasSuffix(v, "z") {
		out.DateTime += "Z"
	} else if tz, ok := l.Param("TZID"); ok {
		out.TZID = tz
	}
	return out
}

// icsValue is the iCalendar text of a JSON value, and whether it is a DATE.
func icsValue(dt DateTime) (value string, date bool, err error) {
	switch {
	case dt.Date != "":
		t, err := time.Parse("2006-01-02", dt.Date)
		if err != nil {
			return "", false, fmt.Errorf("bad date %q", dt.Date)
		}
		return t.Format("20060102"), true, nil
	case dt.DateTime != "":
		s := dt.DateTime
		utc := strings.HasSuffix(s, "Z")
		s = strings.TrimSuffix(s, "Z")
		layout := "2006-01-02T15:04:05"
		if len(s) == 16 {
			layout = "2006-01-02T15:04"
		}
		t, err := time.Parse(layout, s)
		if err != nil {
			return "", false, fmt.Errorf("bad date-time %q", dt.DateTime)
		}
		v := t.Format("20060102T150405")
		if utc {
			v += "Z"
		}
		return v, false, nil
	}
	return "", false, fmt.Errorf("empty date-time")
}

// setDT writes dt into line l (value and the VALUE and TZID parameters); other parameters are kept.
func setDT(l *contentline.Line, dt DateTime) error {
	v, date, err := icsValue(dt)
	if err != nil {
		return err
	}
	l.Value = v
	switch {
	case date:
		l.SetParam("VALUE", "DATE")
		l.SetParam("TZID")
	case dt.TZID != "" && !strings.HasSuffix(v, "Z"):
		l.SetParam("VALUE")
		l.SetParam("TZID", dt.TZID)
	default:
		l.SetParam("VALUE")
		l.SetParam("TZID")
	}
	return nil
}

func newDTLine(name string, dt DateTime) (*contentline.Line, error) {
	l := contentline.NewLine(name, "")
	return l, setDT(l, dt)
}

// instant resolves a JSON value to an instant. Dates and floating values are placed in display.
func instant(dt DateTime, root *contentline.Component, display *time.Location) (t time.Time, dateOnly bool, err error) {
	l, err := newDTLine("X", dt)
	if err != nil {
		return t, false, err
	}
	ts, dateOnly, _, err := recur.DateTime(l, root, display)
	if err != nil || len(ts) == 0 {
		return t, false, fmt.Errorf("cannot read %v: %v", dt, err)
	}
	return ts[0], dateOnly, nil
}

// formatLike writes the instant t in the form of like: a date, UTC, a zone, or floating.
func formatLike(t time.Time, like DateTime, root *contentline.Component, display *time.Location) DateTime {
	switch {
	case like.Date != "":
		return DateTime{Date: t.In(display).Format("2006-01-02")}
	case strings.HasSuffix(like.DateTime, "Z"):
		return DateTime{DateTime: t.UTC().Format("2006-01-02T15:04:05") + "Z"}
	case like.TZID != "":
		loc := recur.Zone(like.TZID, root, display)
		return DateTime{DateTime: t.In(loc).Format("2006-01-02T15:04:05"), TZID: like.TZID}
	}
	return DateTime{DateTime: t.In(display).Format("2006-01-02T15:04:05")}
}

// parseDur reads an ISO 8601 duration such as -PT15M, P1D, PT1H30M or P2W.
func parseDur(s string) (neg bool, days int, d time.Duration, ok bool) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if !strings.HasPrefix(s, "P") {
		return false, 0, 0, false
	}
	s = s[1:]
	inTime := false
	num := ""
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			num += string(r)
		case r == 'T':
			inTime = true
		default:
			n, err := strconv.Atoi(num)
			if err != nil {
				return false, 0, 0, false
			}
			num = ""
			switch {
			case r == 'W' && !inTime:
				days += 7 * n
			case r == 'D' && !inTime:
				days += n
			case r == 'H' && inTime:
				d += time.Duration(n) * time.Hour
			case r == 'M' && inTime:
				d += time.Duration(n) * time.Minute
			case r == 'S' && inTime:
				d += time.Duration(n) * time.Second
			default:
				return false, 0, 0, false
			}
		}
	}
	return neg, days, d, num == ""
}

// formatDur writes whole days as PnD and the rest as PTnHnMnS.
func formatDur(d time.Duration) string {
	sign := ""
	if d < 0 {
		sign, d = "-", -d
	}
	if d == 0 {
		return "PT0S"
	}
	if d%(24*time.Hour) == 0 {
		return fmt.Sprintf("%sP%dD", sign, d/(24*time.Hour))
	}
	h, m, sec := int(d/time.Hour), int(d%time.Hour/time.Minute), int(d%time.Minute/time.Second)
	out := sign + "PT"
	if h > 0 {
		out += fmt.Sprintf("%dH", h)
	}
	if m > 0 {
		out += fmt.Sprintf("%dM", m)
	}
	if sec > 0 {
		out += fmt.Sprintf("%dS", sec)
	}
	return out
}

// addDuration adds a DURATION to a start value, in the start's own form. Days move the wall clock, the rest is exact.
func addDuration(start DateTime, dur string, root *contentline.Component, display *time.Location) (DateTime, bool) {
	neg, days, d, ok := parseDur(dur)
	if !ok {
		return DateTime{}, false
	}
	sign := 1
	if neg {
		sign = -1
	}
	t, dateOnly, err := instant(start, root, display)
	if err != nil {
		return DateTime{}, false
	}
	if dateOnly {
		return DateTime{Date: t.In(display).AddDate(0, 0, sign*days).Format("2006-01-02")}, true
	}
	loc := display
	if start.TZID != "" {
		loc = recur.Zone(start.TZID, root, display)
	} else if strings.HasSuffix(start.DateTime, "Z") {
		loc = time.UTC
	}
	lt := t.In(loc)
	if days != 0 {
		lt = recur.Resolve(lt.Year(), lt.Month(), lt.Day()+sign*days, lt.Hour(), lt.Minute(), lt.Second(), loc)
	}
	lt = lt.Add(time.Duration(sign) * d)
	return formatLike(lt, start, root, display), true
}

// durationBetween is the DURATION text from start to end.
func durationBetween(start, end DateTime, root *contentline.Component, display *time.Location) (string, bool) {
	a, ad, err1 := instant(start, root, display)
	b, _, err2 := instant(end, root, display)
	if err1 != nil || err2 != nil {
		return "", false
	}
	if ad {
		days := int(b.Sub(a).Round(24*time.Hour) / (24 * time.Hour))
		return fmt.Sprintf("P%dD", days), true
	}
	return formatDur(b.Sub(a)), true
}

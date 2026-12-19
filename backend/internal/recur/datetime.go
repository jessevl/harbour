// @file datetime.go
// @description Reads iCalendar DATE and DATE-TIME values (lists included) and DURATION values into instants, keeping the wall clock as written.
// Used by: expand.go, span.go, internal/calstore/ical (through DateTime).
package recur

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"harbour/internal/contentline"
)

// Date is a civil date.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// dtVal is one parsed value: the instant, and the wall clock as it was written.
type dtVal struct {
	t    time.Time // the instant, in the value's zone
	wall time.Time // the written wall clock placed in UTC; differs from t's clock only in a DST gap
}

// DateTime reads DTSTART, DTEND, RECURRENCE-ID, EXDATE and RDATE values (lists included). A DATE gives midnight in
// display with dateOnly set; a DATE-TIME with Z is UTC; one with a TZID is resolved in that zone (Zone); one with
// neither is floating and placed in display. PERIOD values give their start.
func DateTime(l *contentline.Line, root *contentline.Component, display *time.Location) (ts []time.Time, dateOnly, floating bool, err error) {
	vals, dateOnly, floating, err := readDateTimes(l, root, display)
	if err != nil {
		return nil, false, false, err
	}
	ts = make([]time.Time, len(vals))
	for i, v := range vals {
		ts[i] = v.t
	}
	return ts, dateOnly, floating, nil
}

func readDateTimes(l *contentline.Line, root *contentline.Component, display *time.Location) (vals []dtVal, dateOnly, floating bool, err error) {
	if l == nil {
		return nil, false, false, errors.New("recur: missing date-time property")
	}
	if display == nil {
		display = time.UTC
	}
	value := strings.TrimSpace(l.Value)
	if value == "" {
		return nil, false, false, fmt.Errorf("recur: empty %s", l.Name)
	}
	valueType, _ := l.Param("VALUE")
	tzid, _ := l.Param("TZID")
	var zone *time.Location // resolved lazily: most values are UTC or dates
	n := strings.Count(value, ",") + 1
	vals = make([]dtVal, 0, n)
	for i := 0; value != ""; i++ {
		item := value
		if c := strings.IndexByte(value, ','); c >= 0 {
			item, value = value[:c], value[c+1:]
		} else {
			value = ""
		}
		if s := strings.IndexByte(item, '/'); s >= 0 { // PERIOD: the start is what an RDATE adds
			item = item[:s]
		}
		y, mo, d, h, mi, s, hasTime, utc, ok := parseCivil(strings.TrimSpace(item))
		if !ok {
			return nil, false, false, fmt.Errorf("recur: bad %s value %q", l.Name, item)
		}
		if i == 0 {
			dateOnly = !hasTime || strings.EqualFold(valueType, "DATE")
			floating = hasTime && !utc && tzid == ""
		}
		var loc *time.Location
		switch {
		case !hasTime:
			loc = display
		case utc:
			loc = time.UTC
		case tzid != "":
			if zone == nil {
				zone = Zone(tzid, root, display)
			}
			loc = zone
		default:
			loc = display
		}
		wall := time.Date(y, mo, d, h, mi, s, 0, time.UTC)
		vals = append(vals, dtVal{t: Resolve(y, mo, d, h, mi, s, loc), wall: wall})
	}
	return vals, dateOnly, floating, nil
}

// parseCivil reads YYYYMMDD, YYYYMMDDTHHMMSS and YYYYMMDDTHHMMSSZ without allocating.
func parseCivil(s string) (y int, mo time.Month, d, h, mi, sec int, hasTime, utc, ok bool) {
	switch len(s) {
	case 8:
	case 15:
		hasTime = true
	case 16:
		hasTime, utc = true, true
		if s[15] != 'Z' && s[15] != 'z' {
			return
		}
	default:
		return
	}
	num := func(from, to int) (int, bool) {
		v := 0
		for i := from; i < to; i++ {
			c := s[i]
			if c < '0' || c > '9' {
				return 0, false
			}
			v = v*10 + int(c-'0')
		}
		return v, true
	}
	var okY, okM, okD bool
	y, okY = num(0, 4)
	var m int
	m, okM = num(4, 6)
	d, okD = num(6, 8)
	if !okY || !okM || !okD || m < 1 || m > 12 || d < 1 || d > daysIn(y, time.Month(m)) {
		return
	}
	mo = time.Month(m)
	if hasTime {
		if s[8] != 'T' && s[8] != 't' {
			return
		}
		var o1, o2, o3 bool
		h, o1 = num(9, 11)
		mi, o2 = num(11, 13)
		sec, o3 = num(13, 15)
		if !o1 || !o2 || !o3 || h > 23 || mi > 59 || sec > 60 {
			return
		}
		if sec == 60 { // a leap second has no instant of its own
			sec = 59
		}
	}
	ok = true
	return
}

func daysIn(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// parseDuration reads an RFC 5545 DURATION; a day counts 24 hours and a week 7 days.
func parseDuration(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" || (s[0] != 'P' && s[0] != 'p') {
		return 0, false
	}
	s = s[1:]
	if strings.HasSuffix(s, "T") || strings.HasSuffix(s, "t") {
		return 0, false
	}
	var total time.Duration
	inTime := false
	seen := false
	for s != "" {
		if s[0] == 'T' || s[0] == 't' {
			inTime = true
			s = s[1:]
			continue
		}
		i, v := 0, int64(0)
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			v = v*10 + int64(s[i]-'0')
			if v > 1<<40 {
				return 0, false
			}
			i++
		}
		if i == 0 || i == len(s) {
			return 0, false
		}
		var unit time.Duration
		switch s[i] | 0x20 {
		case 'w':
			unit = 7 * 24 * time.Hour
		case 'd':
			unit = 24 * time.Hour
		case 'h':
			unit = time.Hour
		case 'm':
			unit = time.Minute
		case 's':
			unit = time.Second
		default:
			return 0, false
		}
		if (unit < 24*time.Hour) != inTime {
			return 0, false
		}
		total += time.Duration(v) * unit
		seen = true
		s = s[i+1:]
	}
	if !seen {
		return 0, false
	}
	if neg {
		total = -total
	}
	return total, true
}

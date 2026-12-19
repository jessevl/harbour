// @file zone.go
// @description Time zone resolution for TZID values (IANA, Windows names, VTIMEZONE matching) and RFC 5545 wall clock resolution in DST gaps and overlaps.
// Used by: datetime.go, expand.go, span.go.
//
// Go's time.Date does not follow RFC 5545 3.3.5 at DST edges (it gives 01:30 for a nonexistent 02:30 in New York, and
// the second occurrence for an ambiguous time in Amsterdam), so every wall clock goes through Resolve.
package recur

import (
	"fmt"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // CGO_ENABLED=0 images may have no zoneinfo

	"harbour/internal/contentline"
)

// Resolve turns a wall clock into an instant with RFC 5545 §3.3.5: a time in a gap uses the offset before the gap,
// an ambiguous time is the first occurrence. Out-of-range fields normalise as time.Date does. A nil loc is UTC.
func Resolve(y int, mo time.Month, d, h, mi, s int, loc *time.Location) time.Time {
	if loc == nil || loc == time.UTC {
		return time.Date(y, mo, d, h, mi, s, 0, time.UTC)
	}
	w := time.Date(y, mo, d, h, mi, s, 0, time.UTC).Unix() // the wall clock read as if it were UTC
	before := offsetAt(loc, w-86400)
	after := offsetAt(loc, w+86400)
	if before == after {
		return time.Unix(w-int64(before), 0).In(loc)
	}
	// A transition lies within a day of the wall clock: try both offsets and keep the ones that hold.
	okBefore := offsetAt(loc, w-int64(before)) == before
	okAfter := offsetAt(loc, w-int64(after)) == after
	switch {
	case okBefore && okAfter: // overlap: the first occurrence is the earlier instant
		if before > after {
			return time.Unix(w-int64(before), 0).In(loc)
		}
		return time.Unix(w-int64(after), 0).In(loc)
	case okAfter:
		return time.Unix(w-int64(after), 0).In(loc)
	default: // the offset before the transition, which in a gap is the RFC answer
		return time.Unix(w-int64(before), 0).In(loc)
	}
}

func offsetAt(loc *time.Location, unix int64) int {
	_, off := time.Unix(unix, 0).In(loc).Zone()
	return off
}

var zoneCache sync.Map // name -> *time.Location

func loadIANA(name string) *time.Location {
	if v, ok := zoneCache.Load(name); ok {
		return v.(*time.Location)
	}
	if name == "" || name == "Local" || strings.ContainsAny(name, `\ `) || strings.Contains(name, "..") || strings.HasPrefix(name, "/") {
		return nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	zoneCache.Store(name, loc)
	return loc
}

// Zone resolves a TZID: IANA, then CLDR Windows names, then a VTIMEZONE in root whose STANDARD and DAYLIGHT
// offsets and RRULE months match a candidate zone (the display zone first, then Europe/*, America/*, Australia/*),
// else display. It never returns nil.
func Zone(tzid string, root *contentline.Component, display *time.Location) *time.Location {
	if display == nil {
		display = time.UTC
	}
	tzid = strings.TrimSpace(tzid)
	if loc := loadIANA(tzid); loc != nil {
		return loc
	}
	if name, ok := windowsZones[tzid]; ok {
		if loc := loadIANA(name); loc != nil {
			return loc
		}
	}
	// Some clients write a path before the name ("/mozilla.org/20070129_1/Europe/Amsterdam").
	if strings.HasPrefix(tzid, "/") {
		parts := strings.Split(tzid, "/")
		for n := 2; n >= 1; n-- {
			if n < len(parts) {
				if loc := loadIANA(strings.Join(parts[len(parts)-n:], "/")); loc != nil {
					return loc
				}
			}
		}
	}
	if root != nil {
		if loc := fromVTimezone(tzid, root, display); loc != nil {
			return loc
		}
	}
	return display
}

// IANAName is the IANA name a client can use for a TZID (what the grid places its times in, see Zone): the TZID
// itself when it is one, else the IANA zone a Windows name, a path or a VTIMEZONE resolves to (the display zone when
// nothing matches, as Zone does). It is false for a zone no IANA name stands for (a VTIMEZONE of one fixed offset,
// or a display zone without a name); then the time is best handed out as UTC.
func IANAName(tzid string, root *contentline.Component, display *time.Location) (string, bool) {
	if loc := loadIANA(strings.TrimSpace(tzid)); loc != nil {
		return loc.String(), true
	}
	name := Zone(tzid, root, display).String()
	if loadIANA(name) == nil {
		return "", false
	}
	return name, true
}

// transition is a change of offset in the year: the month it happens in and the offset it moves to.
type transition struct {
	month  time.Month
	offset int
}

func fromVTimezone(tzid string, root *contentline.Component, display *time.Location) *time.Location {
	for _, vtz := range root.Find("VTIMEZONE") {
		if l := vtz.Get("TZID"); l == nil || strings.TrimSpace(l.Value) != tzid {
			continue
		}
		if l := vtz.Get("X-LIC-LOCATION"); l != nil {
			if loc := loadIANA(strings.TrimSpace(l.Value)); loc != nil {
				return loc
			}
		}
		var want []transition
		fixed, haveFixed := 0, false
		for _, name := range [...]string{"STANDARD", "DAYLIGHT"} {
			for _, c := range vtz.Find(name) {
				to := c.Get("TZOFFSETTO")
				if to == nil {
					continue
				}
				off, ok := parseOffset(to.Value)
				if !ok {
					continue
				}
				if !haveFixed || name == "STANDARD" {
					fixed, haveFixed = off, true
				}
				if m := transitionMonth(c); m != 0 {
					want = append(want, transition{m, off})
				}
			}
		}
		if len(want) < 2 { // no repeating change: a fixed offset
			if haveFixed {
				return time.FixedZone(tzid, fixed)
			}
			return nil
		}
		key := fmt.Sprintf("%s|%v|%s", tzid, want, display)
		if v, ok := vtzCache.Load(key); ok {
			return v.(*time.Location)
		}
		for _, cand := range candidateZones(display) {
			if sameTransitions(zoneTransitions(cand), want) {
				vtzCache.Store(key, cand)
				return cand
			}
		}
		return nil
	}
	return nil
}

var vtzCache sync.Map // matching key -> *time.Location

// transitionMonth reads the month a STANDARD or DAYLIGHT component starts in: BYMONTH of its RRULE, else the month of its DTSTART.
func transitionMonth(c *contentline.Component) time.Month {
	if r := c.Get("RRULE"); r != nil {
		for _, part := range strings.Split(r.Value, ";") {
			if v, ok := strings.CutPrefix(strings.ToUpper(part), "BYMONTH="); ok {
				if n := atoiSmall(v); n >= 1 && n <= 12 {
					return time.Month(n)
				}
			}
		}
		return 0
	}
	if l := c.Get("DTSTART"); l != nil {
		if _, mo, _, _, _, _, _, _, ok := parseCivil(strings.TrimSpace(l.Value)); ok {
			return mo
		}
	}
	return 0
}

func atoiSmall(s string) int {
	if s == "" {
		return -1
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' || n > 1_000_000 {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// parseOffset reads +hhmm or +hhmmss.
func parseOffset(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if (len(s) != 5 && len(s) != 7) || (s[0] != '+' && s[0] != '-') {
		return 0, false
	}
	n := atoiSmall(s[1:])
	if n < 0 {
		return 0, false
	}
	var h, m, sec int
	if len(s) == 5 {
		h, m = n/100, n%100
	} else {
		h, m, sec = n/10000, n/100%100, n%100
	}
	off := h*3600 + m*60 + sec
	if s[0] == '-' {
		off = -off
	}
	return off, true
}

// zoneTransitions lists the offset changes of a zone in 2026 (a year the rules of every candidate are settled for).
func zoneTransitions(loc *time.Location) []transition {
	var out []transition
	prev := offsetAt(loc, time.Date(2025, 12, 31, 12, 0, 0, 0, time.UTC).Unix())
	for day := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC); day.Year() == 2026; day = day.AddDate(0, 0, 1) {
		if off := offsetAt(loc, day.Unix()); off != prev {
			out = append(out, transition{day.Month(), off})
			prev = off
		}
	}
	return out
}

func sameTransitions(have, want []transition) bool {
	if len(have) != len(want) {
		return false
	}
	for _, w := range want {
		found := false
		for _, h := range have {
			if h == w {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// candidateNames is searched, in order, after the display zone.
var candidateNames = []string{
	"Europe/Amsterdam", "Europe/London", "Europe/Dublin", "Europe/Lisbon", "Europe/Paris", "Europe/Berlin", "Europe/Madrid",
	"Europe/Rome", "Europe/Zurich", "Europe/Stockholm", "Europe/Helsinki", "Europe/Athens", "Europe/Istanbul",
	"Europe/Moscow", "Europe/Kyiv", "Europe/Warsaw",
	"America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "America/Phoenix", "America/Anchorage",
	"America/Toronto", "America/Vancouver", "America/Halifax", "America/Mexico_City", "America/Sao_Paulo",
	"America/Argentina/Buenos_Aires", "America/Bogota",
	"Australia/Sydney", "Australia/Melbourne", "Australia/Brisbane", "Australia/Adelaide", "Australia/Perth",
	"Australia/Darwin", "Pacific/Auckland",
	"Asia/Tokyo", "Asia/Shanghai", "Asia/Singapore", "Asia/Kolkata", "Asia/Dubai", "Africa/Johannesburg",
}

var candidates = sync.OnceValue(func() []*time.Location {
	out := make([]*time.Location, 0, len(candidateNames))
	for _, n := range candidateNames {
		if loc := loadIANA(n); loc != nil {
			out = append(out, loc)
		}
	}
	return out
})

func candidateZones(display *time.Location) []*time.Location {
	return append([]*time.Location{display}, candidates()...)
}

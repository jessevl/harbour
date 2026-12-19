// match_zones.go: time-zone phrases after a time: "9:00 New York time", "9am ET", "15:00 CET". The typed clock is then that
// zone's own clock and the event keeps the zone as its TZID. A city needs "time" after it; an abbreviation needs a clock or
// an hour right before it. Mirrors frontend/src/lib/when/match/zones.ts.

package when

import "strings"

var zoneCities = map[string]string{
	"new york": "America/New_York", "eastern": "America/New_York",
	"los angeles": "America/Los_Angeles", "san francisco": "America/Los_Angeles", "pacific": "America/Los_Angeles",
	"chicago": "America/Chicago", "central": "America/Chicago", "toronto": "America/Toronto",
	"london": "Europe/London", "amsterdam": "Europe/Amsterdam", "berlin": "Europe/Berlin", "paris": "Europe/Paris",
	"madrid": "Europe/Madrid", "rome": "Europe/Rome", "brussels": "Europe/Brussels",
	"tokyo": "Asia/Tokyo", "singapore": "Asia/Singapore", "dubai": "Asia/Dubai", "sydney": "Australia/Sydney",
}

var zoneAbbreviations = map[string]string{
	"et": "America/New_York", "est": "America/New_York", "edt": "America/New_York",
	"ct": "America/Chicago", "cst": "America/Chicago", "cdt": "America/Chicago",
	"pt": "America/Los_Angeles", "pst": "America/Los_Angeles", "pdt": "America/Los_Angeles",
	"gmt": "Europe/London", "bst": "Europe/London", "utc": "UTC",
}

// Short names, taken only after "in" or after a clock at the end of the line.
var zoneShort = map[string]string{"ny": "America/New_York", "nyc": "America/New_York", "sf": "America/Los_Angeles"}

// Names of a region rather than a city: zones only with "time" after them, never bare at the end.
var zoneRegions = set("eastern central pacific")

var centralEurope = set("Europe/Amsterdam Europe/Brussels Europe/Berlin Europe/Paris Europe/Madrid Europe/Rome Europe/Vienna Europe/Zurich Europe/Stockholm Europe/Copenhagen Europe/Oslo Europe/Prague Europe/Warsaw")

func (e *env) isClock(i int) bool {
	if i < 0 || i >= len(e.tokens) {
		return false
	}
	n := e.norm(i)
	return e.kind(i) == kTime || e.kind(i) == kNumber || n == "am" || n == "pm"
}

func zoneAt(e *env, i int) (candidate, bool) {
	w := e.norm(i)
	found := func(end int, tzid string) (candidate, bool) {
		return candidate{kind: "zone", start: i, end: end, pri: prioZone, data: cdata{role: "zone", tzid: tzid}}, true
	}
	if (w == "cet" || w == "cest") && e.isClock(i-1) {
		tz := "Europe/Berlin"
		if e.ctx.TZ != nil && centralEurope[e.ctx.TZ.String()] {
			tz = e.ctx.TZ.String()
		}
		return found(i+1, tz)
	}
	if abbr, ok := zoneAbbreviations[w]; ok && e.isClock(i-1) {
		return found(i+1, abbr)
	}
	for _, words := range []int{2, 1} {
		if i+words >= len(e.tokens) {
			continue
		}
		parts := make([]string, words)
		for k := range parts {
			parts[k] = e.norm(i + k)
		}
		if city, ok := zoneCities[strings.Join(parts, " ")]; ok && e.norm(i+words) == "time" {
			return found(i+words+1, city)
		}
	}
	return namedZone(e, i)
}

// namedZone is a city (or NY, SF) said after "in" ("in New York"), or bare at the end of the line right after the clock
// ("15:00 to 16:00 New York"). "in" goes with it out of the title. Mirrors named() in zones.ts.
func namedZone(e *env, i int) (candidate, bool) {
	for _, words := range []int{2, 1} {
		if i+words > len(e.tokens) {
			continue
		}
		parts := make([]string, words)
		for k := range parts {
			parts[k] = e.norm(i + k)
		}
		name := strings.Join(parts, " ")
		tzid, ok := zoneCities[name]
		if !ok {
			tzid, ok = zoneShort[name]
		}
		if !ok {
			continue
		}
		make := func(lead int) (candidate, bool) {
			return candidate{kind: "zone", start: i, end: i + words, lead: lead, pri: prioZone, data: cdata{role: "zone", tzid: tzid}}, true
		}
		if i > 0 && e.norm(i-1) == "in" {
			return make(1)
		}
		if e.isClock(i-1) && !zoneRegions[name] {
			rest := true
			for k := i + words; k < len(e.tokens); k++ {
				if e.kind(k) != kPunct {
					rest = false
					break
				}
			}
			if rest {
				return make(0)
			}
		}
	}
	return candidate{}, false
}

func matchZones(e *env) []candidate {
	var out []candidate
	for i := range e.tokens {
		if c, ok := zoneAt(e, i); ok {
			out = append(out, c)
		}
	}
	return out
}

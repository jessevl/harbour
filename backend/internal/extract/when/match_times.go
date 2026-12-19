// match_times.go: time phrases: clock forms (16:45, 16.45, 4pm, 4:45pm, 16u, 16 uur, half vijf), a bare hour after "at" or
// "om" ("at 5" is 17:00), ranges with "to" or "tot", qualifiers kept inside the span, "all day" / "hele dag", and
// durations ("for 2 hours", "2 uur lang"), each its own span. A "tot" before a date is an until, so it ends no range.
// Mirrors frontend/src/lib/when/match/times.ts.

package when

import (
	"regexp"
	"strings"
)

var (
	clockPattern = regexp.MustCompile(`^(\d{1,2})(?:[:.](\d{2}))?([aApP][mM])?$`)
	hourUPattern = regexp.MustCompile(`^(\d{1,2})[uU]$`)
)

// afternoon: a bare hour 1..7 means the afternoon: "at 5" is 17:00, "half vijf" is 16:30.
func afternoon(h int) int {
	if h >= 1 && h <= 7 {
		return h + 12
	}
	return h
}

func numberAt(e *env, i int) int {
	if e.kind(i) == kNumber {
		return atoi(e.txt(i))
	}
	if v, ok := numberWords[e.norm(i)]; ok && i < len(e.tokens) {
		return v
	}
	return -1
}

func twelveHour(h int, pm bool) int {
	switch {
	case pm && h == 12:
		return 12
	case pm:
		return h + 12
	case h == 12:
		return 0
	}
	return h
}

// atomAt reads one clock time at i; ok is false when there is none.
func atomAt(e *env, i int, bare bool) (end, minutes int, ok bool) {
	if i >= len(e.tokens) {
		return 0, 0, false
	}
	switch e.kind(i) {
	case kTime:
		if m := clockPattern.FindStringSubmatch(e.txt(i)); m != nil {
			h := atoi(m[1])
			min := 0
			if m[2] != "" {
				min = atoi(m[2])
			}
			if m[3] != "" {
				if h < 1 || h > 12 {
					return 0, 0, false
				}
				h = twelveHour(h, strings.EqualFold(m[3], "pm"))
			}
			if h > 23 || min > 59 {
				return 0, 0, false
			}
			return i + 1, h*60 + min, true
		}
		if m := hourUPattern.FindStringSubmatch(e.txt(i)); m != nil && atoi(m[1]) <= 23 {
			return i + 1, atoi(m[1]) * 60, true
		}
		return 0, 0, false
	case kNumber:
		h := atoi(e.txt(i))
		next := e.norm(i + 1)
		if next == "am" || next == "pm" {
			if h < 1 || h > 12 {
				return 0, 0, false
			}
			return i + 2, twelveHour(h, next == "pm") * 60, true
		}
		if next == "uur" && h >= 0 && h <= 24 && e.norm(i+2) != "lang" {
			return i + 2, hourOf(h) * 60, true
		}
		if bare && h >= 1 && h <= 24 {
			return i + 1, hourOf(h) * 60, true
		}
		return 0, 0, false
	}
	if e.norm(i) == "half" {
		h := numberAt(e, i+1)
		if h < 1 || h > 12 {
			return 0, 0, false
		}
		hour := 12
		if h > 1 {
			hour = afternoon(h - 1)
		}
		return i + 2, hour*60 + 30, true
	}
	return 0, 0, false
}

func hourOf(h int) int {
	if h == 24 {
		return 0
	}
	return afternoon(h)
}

func durationAt(e *env, i int) (candidate, bool) {
	if i >= len(e.tokens) {
		return candidate{}, false
	}
	forward := e.norm(i) == "for"
	at := i
	if forward {
		at = i + 1
	}
	n := numberAt(e, at)
	unit, found := durationUnits[e.norm(at+1)]
	if n < 1 || n > 99 || !found {
		return candidate{}, false
	}
	if !forward && e.norm(i+2) != "lang" {
		return candidate{}, false
	}
	return candidate{kind: "time", start: i, end: i + 3, pri: prioTime, data: cdata{role: "duration", minutes: n * unit}}, true
}

func timeAt(e *env, i int) (candidate, bool) {
	if i >= len(e.tokens) {
		return candidate{}, false
	}
	t := e.norm(i)
	if (t == "all" && e.norm(i+1) == "day") || (t == "hele" && e.norm(i+1) == "dag") {
		return candidate{kind: "time", start: i, end: i + 2, pri: prioTime, data: cdata{role: "time", start: -1, end: -1, allDay: true}}, true
	}
	q, hasQ := timeQualifiers[t]
	var end, first int
	var ok bool
	if hasQ {
		end, first, ok = atomAt(e, i+1, q.bare)
	} else {
		end, first, ok = atomAt(e, i, false)
	}
	if !ok {
		return candidate{}, false
	}
	endMin := -1
	if rangeSeparators[e.norm(end)] {
		if _, isDate := parseDateAt(e, end+1); !isDate {
			if e2, m2, ok2 := atomAt(e, end+1, false); ok2 {
				end, endMin = e2, m2
			}
		}
	}
	return candidate{kind: "time", start: i, end: end, pri: prioTime, data: cdata{role: "time", start: first, end: endMin, hint: q.hint}}, true
}

func matchTimes(e *env) []candidate {
	var out []candidate
	for i := range e.tokens {
		if d, ok := durationAt(e, i); ok {
			out = append(out, d)
		}
		if c, ok := timeAt(e, i); ok {
			out = append(out, c)
		}
	}
	return out
}

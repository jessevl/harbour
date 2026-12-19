// derive.go: turns the chosen spans into fields: start and end (a time with no date is today, or tomorrow when it has
// passed; an explicit "today" keeps a past time and warns), the first occurrence of a repeat, the RRULE (parts in the order
// FREQ, INTERVAL, BYDAY, BYMONTHDAY), who it is for in household order, the calendar.
// Mirrors frontend/src/lib/when/derive.ts.

package when

import (
	"sort"
	"strconv"
	"strings"
)

var dayCodes = []string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}

func rruleOf(r cdata, ordinalDay int) string {
	s := "FREQ=" + r.freq
	if r.interval > 1 {
		s += ";INTERVAL=" + strconv.Itoa(r.interval)
	}
	if len(r.wds) > 0 {
		parts := make([]string, len(r.wds))
		for i, w := range r.wds {
			if r.nth != 0 {
				parts[i] = strconv.Itoa(r.nth)
			}
			parts[i] += dayCodes[w]
		}
		s += ";BYDAY=" + strings.Join(parts, ",")
	} else if r.freq == "MONTHLY" && ordinalDay != 0 {
		s += ";BYMONTHDAY=" + strconv.Itoa(ordinalDay)
	}
	return s
}

// firstOccurrence is the first date on or after from that fits the repeat.
func firstOccurrence(r cdata, from int) int {
	if r.freq == "WEEKLY" && len(r.wds) > 0 {
		wd := weekdayOf(from)
		best := 7
		for _, w := range r.wds {
			if d := (w - wd + 7) % 7; d < best {
				best = d
			}
		}
		return from + best
	}
	if r.freq == "MONTHLY" && r.nth != 0 && len(r.wds) > 0 {
		w := r.wds[0]
		y, m, _ := civilFromDays(from)
		for k := 0; k < 14; k++ {
			dim := daysInMonth(y, m)
			first := daysFromCivil(y, m, 1)
			var day int
			if r.nth > 0 {
				day = first + (w-weekdayOf(first)+7)%7 + 7*(r.nth-1)
			} else {
				last := daysFromCivil(y, m, dim)
				day = last - (weekdayOf(last)-w+7)%7
			}
			if day >= from && day < first+dim {
				return day
			}
			m++
			if m > 12 {
				m = 1
				y++
			}
		}
	}
	return from
}

func find(sel []candidate, role string) *cdata {
	for i := range sel {
		if sel[i].data.role == role {
			return &sel[i].data
		}
	}
	return nil
}

func derive(e *env, sel []candidate) Result {
	date, tm, dur, rep := find(sel, "date"), find(sel, "time"), find(sel, "duration"), find(sel, "repeat")
	r := Result{TZID: e.ctx.TZ.String(), Warnings: []string{}, For: []string{}}
	if e.ctx.TZ == nil {
		r.TZID = "UTC"
	}

	if z := find(sel, "zone"); z != nil {
		r.TZID = z.tzid
	}

	startMin, hint := -1, ""
	if tm != nil {
		startMin, hint = tm.start, tm.hint
	}
	if startMin < 0 && date != nil && date.word == "tonight" && !(tm != nil && tm.allDay) {
		startMin, hint = 19*60, "around"
	}
	allDay := (tm != nil && tm.allDay) || (startMin < 0 && (date != nil || rep != nil))
	if allDay {
		startMin = -1
	}

	days, haveDays := 0, false
	ahead := startMin < 0 || startMin > e.nowMin
	switch {
	case rep != nil && date == nil:
		from := e.today
		if !ahead {
			from++
		}
		days, haveDays = firstOccurrence(*rep, from), true
	case date != nil:
		days, haveDays = date.days, true
		if startMin >= 0 && date.days == e.today && startMin <= e.nowMin {
			if date.bareWd >= 0 {
				days += 7
			} else if date.word == "today" && startMin < e.nowMin {
				r.Warnings = append(r.Warnings, "past-time")
			}
		}
	case startMin >= 0:
		days, haveDays = e.today, true
		if !ahead {
			days++
		}
	case allDay:
		days, haveDays = e.today, true
	}
	if date != nil && date.mismatch {
		r.Warnings = append([]string{"weekday-mismatch"}, r.Warnings...)
	}

	endMin := -1
	if tm != nil {
		endMin = tm.end
	}
	if endMin < 0 && dur != nil && startMin >= 0 {
		endMin = startMin + dur.minutes
	}
	endDays := days
	if haveDays && endMin >= 0 && startMin >= 0 {
		if endMin >= 1440 {
			endDays = days + endMin/1440
			endMin %= 1440
		} else if endMin <= startMin {
			endDays = days + 1
		}
	}

	ordinal := 0
	if date != nil {
		ordinal = date.ordinalDay
	}
	if rep != nil {
		rp := &Repeat{RRule: rruleOf(*rep, ordinal), TermOnly: find(sel, "term") != nil}
		if u := find(sel, "until"); u != nil {
			rp.Until = fmtDate(u.days)
		}
		r.Repeat = rp
	}

	ids := map[string]bool{}
	withAuthor := false
	for _, c := range sel {
		if c.data.role == "for" {
			for _, id := range c.data.ids {
				ids[id] = true
			}
			withAuthor = withAuthor || c.data.withAuthor
		}
	}
	if withAuthor {
		ids[e.ctx.Author] = true
	}
	for _, p := range e.ctx.People {
		if ids[p.ID] {
			r.For = append(r.For, p.ID)
			delete(ids, p.ID)
		}
	}
	extra := make([]string, 0, len(ids))
	for id := range ids {
		extra = append(extra, id)
	}
	sort.Strings(extra)
	r.For = append(r.For, extra...)

	if haveDays {
		if startMin < 0 {
			r.Start = fmtDate(days)
		} else {
			r.Start = fmtDateTime(days, startMin)
		}
		if !allDay && endMin >= 0 {
			r.End = fmtDateTime(endDays, endMin)
		}
	}
	r.AllDay = allDay
	r.TimeHint = hint

	for i := range sel {
		if sel[i].data.role == "place" {
			c := sel[i]
			r.Place = &PlaceRef{Ref: c.data.ref, Text: e.text[e.tokens[c.start].start:e.tokens[c.end-1].end]}
		}
	}
	r.Calendar = "family"
	if cal := find(sel, "calendar"); cal != nil {
		r.Calendar = cal.calendar
	} else if len(r.For) == 0 || (len(r.For) == 1 && r.For[0] == e.ctx.Author) {
		r.Calendar = "personal"
	}
	return r
}

// match_dates.go: date phrases: today, tomorrow, "day after tomorrow", "in 3 days", tonight, weekdays (this, next, bare),
// day-month forms in either order, dd/mm and dd-mm-yyyy, and "the 20th". A weekday followed by a day-month is that date,
// flagged when the weekday disagrees. Weeks start on Monday. A day and month already past mean next year. Mirrors
// frontend/src/lib/when/match/dates.ts.

package when

import (
	"strconv"
	"strings"
)

type dateMatch struct {
	end  int
	data cdata
}

const noView = -1 << 30

// viewedWeek is the first day of the viewed week as days since 1970-01-01, or noView when none is given or it holds today.
func viewedWeek(start string, today int) int {
	if len(start) != 10 {
		return noView
	}
	y, errY := strconv.Atoi(start[:4])
	m, errM := strconv.Atoi(start[5:7])
	d, errD := strconv.Atoi(start[8:])
	if errY != nil || errM != nil || errD != nil {
		return noView
	}
	first := daysFromCivil(y, m, d)
	if today >= first && today < first+7 {
		return noView
	}
	return first
}

// weekdayDate is the date of weekday wd; next means in the week after this one, which starts on Monday.
func weekdayDate(e *env, wd int, next bool) int {
	if !next && e.view != noView {
		return e.view + (wd-weekdayOf(e.view)+7)%7
	}
	todayWd := weekdayOf(e.today)
	if next {
		return e.today - todayWd + 7 + wd
	}
	return e.today + (wd-todayWd+7)%7
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 1 << 30
	}
	return n
}

func dayOf(e *env, i int) int {
	k := e.kind(i)
	if k != kNumber && k != kOrdinal {
		return 0
	}
	digits := e.txt(i)
	for j := 0; j < len(digits); j++ {
		if digits[j] < '0' || digits[j] > '9' {
			digits = digits[:j]
			break
		}
	}
	n := atoi(digits)
	if n >= 1 && n <= 31 {
		return n
	}
	return 0
}

// resolveDayMonth returns the date, or -1 when the day does not exist in that month. year 0 means "this year, or next
// when already past".
func resolveDayMonth(e *env, d, m, year int) int {
	explicit := year != 0
	if !explicit {
		year, _, _ = civilFromDays(e.today)
	}
	if d > daysInMonth(year, m) {
		return -1
	}
	days := daysFromCivil(year, m, d)
	// A date that passed in the last 45 days stays this year ("11 nov" on 30 November); older ones mean next year.
	if explicit || days >= e.today || (e.typed && days >= e.today-45) {
		return days
	}
	if d > daysInMonth(year+1, m) {
		return -1
	}
	return daysFromCivil(year+1, m, d)
}

func yearAt(e *env, i int) int {
	if e.kind(i) != kNumber || len(e.txt(i)) != 4 {
		return 0
	}
	y := atoi(e.txt(i))
	if y >= 2000 && y <= 2199 {
		return y
	}
	return 0
}

// dayMonthAt reads "13 November [2027]" or "November 13".
func dayMonthAt(e *env, i int) (end, days int, ok bool) {
	if i >= len(e.tokens) {
		return 0, 0, false
	}
	if d := dayOf(e, i); d != 0 {
		if m, found := months[e.norm(i+1)]; found && e.kind(i+1) == kWord {
			y := yearAt(e, i+2)
			if days = resolveDayMonth(e, d, m, y); days < 0 {
				return 0, 0, false
			}
			end = i + 2
			if y != 0 {
				end++
			}
			return end, days, true
		}
	}
	if m, found := months[e.norm(i)]; found && e.kind(i) == kWord {
		if d := dayOf(e, i+1); d != 0 {
			if days = resolveDayMonth(e, d, m, 0); days < 0 {
				return 0, 0, false
			}
			return i + 2, days, true
		}
	}
	return 0, 0, false
}

func dateNumAt(e *env, i int) (dateMatch, bool) {
	parts := strings.FieldsFunc(e.txt(i), func(r rune) bool { return r == '/' || r == '-' })
	if len(parts) < 2 {
		return dateMatch{}, false
	}
	d, m := atoi(parts[0]), atoi(parts[1])
	year := 0
	if len(parts) > 2 {
		year = atoi(parts[2])
	}
	if m < 1 || m > 12 || d < 1 {
		return dateMatch{}, false
	}
	days := resolveDayMonth(e, d, m, year)
	if days < 0 {
		return dateMatch{}, false
	}
	return dateMatch{i + 1, dateData(days)}, true
}

// ordinalDate is the next date with day-of-month d, this month or after; -1 when none is found.
func ordinalDate(e *env, d int) int {
	y, m, _ := civilFromDays(e.today)
	for k := 0; k < 14; k++ {
		if d <= daysInMonth(y, m) && daysFromCivil(y, m, d) >= e.today {
			return daysFromCivil(y, m, d)
		}
		m++
		if m > 12 {
			m = 1
			y++
		}
	}
	return -1
}

func parseDateAt(e *env, i int) (dateMatch, bool) {
	if i >= len(e.tokens) {
		return dateMatch{}, false
	}
	n := e.norm(i)
	switch e.kind(i) {
	case kDateNum:
		return dateNumAt(e, i)
	case kWord:
		switch {
		case n == "today" || n == "vandaag":
			d := dateData(e.today)
			d.word = "today"
			return dateMatch{i + 1, d}, true
		case n == "tonight" || n == "vanavond":
			d := dateData(e.today)
			d.word = "tonight"
			return dateMatch{i + 1, d}, true
		case n == "tomorrow" || n == "morgen":
			return dateMatch{i + 1, dateData(e.today + 1)}, true
		case n == "overmorgen":
			return dateMatch{i + 1, dateData(e.today + 2)}, true
		case n == "day" && e.norm(i+1) == "after" && e.norm(i+2) == "tomorrow":
			return dateMatch{i + 3, dateData(e.today + 2)}, true
		case (n == "in" || n == "over") && e.kind(i+1) == kNumber:
			count := atoi(e.txt(i + 1))
			unit := e.norm(i + 2)
			if count > 100000 {
				return dateMatch{}, false
			}
			if dayWords[unit] {
				return dateMatch{i + 3, dateData(e.today + count)}, true
			}
			if weekWords[unit] {
				return dateMatch{i + 3, dateData(e.today + 7*count)}, true
			}
			return dateMatch{}, false
		case n == "the" && e.kind(i+1) == kOrdinal:
			d := dayOf(e, i+1)
			if d == 0 {
				return dateMatch{}, false
			}
			days := ordinalDate(e, d)
			if days < 0 {
				return dateMatch{}, false
			}
			data := dateData(days)
			data.ordinalDay = d
			return dateMatch{i + 2, data}, true
		}
		qualifier := ""
		switch n {
		case "next", "volgende":
			qualifier = "next"
		case "this", "aanstaande":
			qualifier = "this"
		}
		word := n
		if qualifier != "" {
			word = e.norm(i + 1)
		}
		if wd, ok := weekdays[word]; ok {
			at := i
			if qualifier != "" {
				at = i + 1
			}
			if qualifier == "" {
				if end, days, found := dayMonthAt(e, at+1); found {
					d := dateData(days)
					d.mismatch = weekdayOf(days) != wd
					return dateMatch{end, d}, true
				}
			}
			d := dateData(weekdayDate(e, wd, qualifier == "next"))
			d.bareWd = wd
			return dateMatch{at + 1, d}, true
		}
	}
	if end, days, ok := dayMonthAt(e, i); ok {
		return dateMatch{end, dateData(days)}, true
	}
	return dateMatch{}, false
}

func matchDates(e *env) []candidate {
	var out []candidate
	for i := range e.tokens {
		if m, ok := parseDateAt(e, i); ok {
			out = append(out, candidate{kind: "date", start: i, end: m.end, pri: prioDate, data: m.data})
		}
	}
	return out
}

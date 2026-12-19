// @file dates.go
// @description Date items of a sentence (rule 4): the date phrases extract/when found, joined into lists of days ("11 and 25 November"), ranges ("from X to Y", "X tot en met Y"), weekly repeats, "week of" dates, deadlines and from-dates; days before the message are marked past.
//
// A day-month that when rolled into next year is past when it was less than 60 days ago ("Friday 13 November" in a message
// of 16 November), and next year's otherwise ("3 January" in November).
package extract

import (
	"sort"
	"strings"
	"time"

	"harbour/internal/extract/when"
)

var rangeConnector = set(`to tot t/m until through thru - – —`)

func (a *analysis) dateItems(text string, raw []word, spans []when.DateSpan) []*ditem {
	var items []*ditem
	for i := 0; i < len(raw); i++ {
		w := raw[i]
		if w.kind != wWord {
			continue
		}
		if wd, ok := weekdayPlural(w.key); ok {
			items = append(items, a.weeklyItem(w.start, w.end, wd))
			continue
		}
		if w.fl&fEvery != 0 && i+1 < len(raw) {
			if wd, ok := weekdayIndex[raw[i+1].key]; ok {
				items = append(items, a.weeklyItem(w.start, raw[i+1].end, wd))
				i++
			}
		}
	}
	weeklyN := len(items)
	for _, sp := range spans {
		overlap := false
		for _, w := range items[:weeklyN] {
			if sp.Start < w.end && w.start < sp.End {
				overlap = true
			}
		}
		if overlap {
			continue
		}
		d, ok := parseDay(sp.Date)
		if !ok {
			continue
		}
		it := &ditem{start: sp.Start, end: sp.End, days: []time.Time{d}, bare: sp.Bare, wd: sp.Weekday}
		if sp.Rolled {
			it.past = a.refDay.Sub(d.AddDate(-1, 0, 0)) <= 60*24*time.Hour
		} else {
			it.past = d.Before(a.refDay)
		}
		if sp.DayMonth {
			it.extendList(text, d)
		}
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].start < items[j].start })
	items = a.mergeRanges(text, raw, items)
	for _, it := range items {
		pre := tail(text[:it.start], 3)
		switch {
		case it.weekly:
		case endsWithAny(pre, []string{"week of", "week van", "weken van"}):
			it.weekOf = true
		case endsWithAny(pre, deadlineWords) && !it.rng:
			it.deadline = true
		case (endsWith(pre, "from") || endsWith(pre, "vanaf") || endsWith(pre, "starting")) && !it.rng:
			it.fromDate = true
		}
		it.clampPast(a.refDay)
	}
	return items
}

// extendList reads "11 and 25 November": days before the phrase that share its month.
func (it *ditem) extendList(text string, d time.Time) {
	prefix := text[:it.start]
	var more []time.Time
	for {
		from, to, ok := listNumberBefore(prefix)
		if !ok {
			break
		}
		n := atoi(prefix[from:to])
		if n < 1 || n > 31 || n > daysIn(d.Year(), d.Month()) {
			break
		}
		more = append(more, day(d.Year(), d.Month(), n))
		it.start = from
		prefix = prefix[:from]
	}
	if len(more) == 0 {
		return
	}
	it.days = append(more, d)
	sort.Slice(it.days, func(i, j int) bool { return it.days[i].Before(it.days[j]) })
	it.past = false
}

// listNumberBefore finds "11 and " at the end of s: a day number (1 or 2 digits, an ordinal suffix allowed) and a list
// connector. It returns the digits' bounds.
func listNumberBefore(s string) (from, to int, ok bool) {
	i := len(s)
	for i > 0 && s[i-1] == ' ' {
		i--
	}
	switch {
	case i > 0 && (s[i-1] == ',' || s[i-1] == '&'):
		i--
	case i >= 3 && s[i-3:i] == "and" && (i == 3 || s[i-4] == ' '):
		i -= 3
	case i >= 2 && s[i-2:i] == "en" && (i == 2 || s[i-3] == ' '):
		i -= 2
	default:
		return 0, 0, false
	}
	for i > 0 && s[i-1] == ' ' {
		i--
	}
	for _, suf := range []string{"st", "nd", "rd", "th", "de", "e"} {
		if strings.HasSuffix(s[:i], suf) && i-len(suf) > 0 && isDigitByte(s[i-len(suf)-1]) {
			i -= len(suf)
			break
		}
	}
	to = i
	for i > 0 && isDigitByte(s[i-1]) && to-i < 2 {
		i--
	}
	if i == to || (i > 0 && isDigitByte(s[i-1])) {
		return 0, 0, false
	}
	return i, to, true
}

func isDigitByte(c byte) bool { return c >= '0' && c <= '9' }

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func daysIn(y int, m time.Month) int { return day(y, m+1, 0).Day() }

// clampPast drops the past days of a list, and moves the start of a range that has begun to today.
func (it *ditem) clampPast(ref time.Time) {
	if it.weekly || it.past {
		return
	}
	if it.rng {
		if it.last().Before(ref) {
			it.past = true
		} else if it.first().Before(ref) {
			it.days[0] = ref
		}
		return
	}
	var keep []time.Time
	for _, d := range it.days {
		if !d.Before(ref) {
			keep = append(keep, d)
		}
	}
	if len(keep) == 0 {
		it.past = true
		return
	}
	it.days = keep
}

// mergeRanges joins "X to Y", "van X tot en met Y", "X t/m Y" and "X – Y" into one range item.
func (a *analysis) mergeRanges(text string, raw []word, items []*ditem) []*ditem {
	var out []*ditem
	for i := 0; i < len(items); i++ {
		cur := items[i]
		if i+1 < len(items) && !cur.weekly && !items[i+1].weekly && cur.end <= items[i+1].start {
			between := strings.Join(tail(text[cur.end:items[i+1].start], 4), " ")
			between = strings.TrimSpace(strings.Replace(between, "tot en met", "tot", 1))
			next := items[i+1]
			if rangeConnector[between] && !next.last().Before(cur.last()) && len(cur.days) == 1 && len(next.days) == 1 {
				m := &ditem{start: cur.start, end: next.end, days: []time.Time{cur.first(), next.last()}, rng: true, past: next.past}
				for j := len(raw) - 1; j >= 0; j-- {
					if raw[j].end <= m.start {
						if raw[j].key == "from" || raw[j].key == "van" {
							m.start = raw[j].start
						}
						break
					}
				}
				out = append(out, m)
				i++
				continue
			}
		}
		out = append(out, cur)
	}
	return out
}

// weeklyItem is a weekly repeat; its one day is the next such weekday, so code that reads a day from any date item works.
func (a *analysis) weeklyItem(start, end, wd int) *ditem {
	next := a.refDay.AddDate(0, 0, (wd-weekday(a.refDay)+7)%7)
	return &ditem{start: start, end: end, days: []time.Time{next}, weekly: true, wd: wd}
}

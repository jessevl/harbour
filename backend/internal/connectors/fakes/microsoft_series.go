// @file microsoft_series.go
// @description The fake Graph's recurring series: how a changed series appears in a delta (its first occurrence), an occurrence made from its master, and the instances of a daily or weekly series in a window with its exceptions in place and its cancelled dates left out.
// Used by: microsoft_events.go.
package fakes

import (
	"strings"
	"time"
)

// firstOccurrence is how a changed series appears in a delta: its first occurrence.
func (d *msData) firstOccurrence(master *msEvent) map[string]any {
	date := master.Start.In(msLocation(master.TZ)).Format("2006-01-02")
	return d.occurrenceAt(master, date).render(d)
}

func (d *msData) occurrenceAt(master *msEvent, date string) *msEvent {
	occ := *master
	occ.Type, occ.Series, occ.Recurrence, occ.CancelledDates = "occurrence", master.ID, nil, nil
	occ.Extra = map[string]any{}
	for k, v := range master.Extra {
		occ.Extra[k] = v
	}
	occ.ID = master.ID + ".occ." + date
	if t, err := time.ParseInLocation("2006-01-02", date, msLocation(master.TZ)); err == nil {
		ms := master.Start.In(msLocation(master.TZ))
		occ.Start = time.Date(t.Year(), t.Month(), t.Day(), ms.Hour(), ms.Minute(), 0, 0, t.Location()).UTC()
		occ.End = occ.Start.Add(master.End.Sub(master.Start))
		occ.OrigStart = occ.Start
	}
	return &occ
}

// occurrences lists a series' instances in the window: its exceptions in place of their occurrences, cancelled ones left out. Daily and weekly patterns only.
func (d *msData) occurrences(master *msEvent, from, to time.Time) []*msEvent {
	pat, _ := master.Recurrence["pattern"].(map[string]any)
	rng, _ := master.Recurrence["range"].(map[string]any)
	loc := msLocation(master.TZ)
	s := master.Start.In(loc)
	interval := max(intOf(pat["interval"]), 1)
	days := map[string]bool{}
	for _, v := range asList(pat["daysOfWeek"]) {
		days[str(v)] = true
	}
	cancelled := map[string]bool{}
	for _, c := range master.CancelledDates {
		cancelled[c] = true
	}
	exc := map[string]*msEvent{}
	for _, x := range d.events {
		if x.Series == master.ID && x.Type == "exception" {
			exc[x.OrigStart.In(loc).Format("2006-01-02")] = x
		}
	}
	var out []*msEvent
	count := 0
	first := time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, loc)
	for i := 0; i < 1500; i++ {
		day := first.AddDate(0, 0, i)
		key := day.Format("2006-01-02")
		if end := str(rng["endDate"]); str(rng["type"]) == "endDate" && key > end {
			break
		}
		match := false
		switch str(pat["type"]) {
		case "daily":
			match = i%interval == 0
		case "weekly":
			week := int(day.Sub(first.AddDate(0, 0, -((int(first.Weekday())+6)%7))).Hours()/24) / 7
			match = days[strings.ToLower(day.Weekday().String())] && week%interval == 0
		default:
			return out
		}
		if !match {
			continue
		}
		count++
		if str(rng["type"]) == "numbered" && count > intOf(rng["numberOfOccurrences"]) {
			break
		}
		occ := d.occurrenceAt(master, key)
		if !occ.Start.Before(to) {
			break
		}
		if cancelled[key] {
			continue
		}
		if x := exc[key]; x != nil {
			occ = x
		}
		if overlaps(occ, from, to) {
			out = append(out, occ)
		}
	}
	return out
}

func asList(v any) []any { l, _ := v.([]any); return l }

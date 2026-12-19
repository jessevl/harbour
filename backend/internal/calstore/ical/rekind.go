// @file rekind.go
// @description Re-keys the exceptions of a repeating event after its whole series turned all-day or timed again.
// Used by: Apply (the series scope, when the start changes kind).
//
// An override's RECURRENCE-ID, an EXDATE and an RDATE have to be of the same kind as the series' DTSTART to match its
// days: a DATE for an all-day series, a time of day in the series' zone for a timed one. They keep their day.
package ical

import (
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/recur"
)

// zoneOf is the zone a value is written in: UTC, its TZID, or the display zone for floating times and dates.
func zoneOf(dt DateTime, root *contentline.Component, display *time.Location) *time.Location {
	switch {
	case strings.HasSuffix(dt.DateTime, "Z"):
		return time.UTC
	case dt.TZID != "":
		return recur.Zone(dt.TZID, root, display)
	}
	return display
}

// rekindSeries gives every RECURRENCE-ID, EXDATE and RDATE its day in the new kind (a DATE, or the new start's time of
// day in its zone). An override that was not moved follows its instance (a DATE span, or the series' new length); one
// that was moved keeps its own times.
func rekindSeries(t *target, oldStart, newStart DateTime, ovs []ovTimes) {
	oldLoc := zoneOf(oldStart, t.root, t.display)
	newLoc := zoneOf(newStart, t.root, t.display)
	toDate := newStart.Date != ""
	var tod [3]int
	if !toDate {
		nt, _, err := instant(newStart, t.root, t.display)
		if err != nil {
			return
		}
		n := nt.In(newLoc)
		tod = [3]int{n.Hour(), n.Minute(), n.Second()}
	}
	rekind := func(dt DateTime) (DateTime, bool) {
		in, date, err := instant(dt, t.root, t.display)
		if err != nil || date == toDate {
			return dt, false
		}
		if toDate {
			return DateTime{Date: in.In(oldLoc).Format("2006-01-02")}, true
		}
		y, m, d := in.In(t.display).Date()
		return formatLike(recur.Resolve(y, m, d, tod[0], tod[1], tod[2], newLoc), newStart, t.root, t.display), true
	}
	rekindLine := func(l *contentline.Line) {
		var vals []string
		for _, v := range dtValues(l) {
			if nd, ok := rekind(valueToDT(v, l)); ok {
				if nv, _, err := icsValue(nd); err == nil {
					v = nv
				}
			}
			vals = append(vals, v)
		}
		l.Value = strings.Join(vals, ",")
		switch {
		case toDate:
			l.SetParam("VALUE", "DATE")
			l.SetParam("TZID")
		case newStart.TZID != "" && !strings.HasSuffix(newStart.DateTime, "Z"):
			l.SetParam("VALUE")
			l.SetParam("TZID", newStart.TZID)
		default:
			l.SetParam("VALUE")
			l.SetParam("TZID")
		}
	}
	for _, name := range []string{"EXDATE", "RDATE"} {
		for _, l := range t.comp.All(name) {
			if name == "EXDATE" && hasAuto(l) {
				continue
			}
			rekindLine(l)
		}
	}
	// The series' new length, for an override that turns timed.
	var span time.Duration
	if ev, _, err := Read(t.root, t.display); err == nil && ev.Start != nil && ev.End != nil {
		a, _, err1 := instant(*ev.Start, t.root, t.display)
		b, _, err2 := instant(*ev.End, t.root, t.display)
		if err1 == nil && err2 == nil {
			span = b.Sub(a)
		}
	}
	for _, o := range ovs {
		rl := o.comp.Get("RECURRENCE-ID")
		if rl == nil || !o.ridValid {
			continue
		}
		rekindLine(rl)
		if !o.unmoved {
			continue
		}
		newRid, _, _, err := firstTime(rl, t.root, t.display)
		if err != nil {
			continue
		}
		sl := o.comp.Get("DTSTART")
		if sl == nil || len(dtValues(sl)) == 0 {
			continue
		}
		_ = setDT(sl, formatLike(newRid, newStart, t.root, t.display))
		el := o.comp.Get("DTEND")
		if el == nil || !o.hasEndLn {
			continue
		}
		if toDate {
			days := int((o.duration + 24*time.Hour - 1) / (24 * time.Hour))
			if days < 1 {
				days = 1
			}
			_ = setDT(el, DateTime{Date: newRid.In(t.display).AddDate(0, 0, days).Format("2006-01-02")})
		} else {
			_ = setDT(el, formatLike(newRid.Add(span), newStart, t.root, t.display))
		}
	}
}

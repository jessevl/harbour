// @file match.go
// @description Rule 8 and 9: matching an event finding against the events the reader already sees (same day, first word through the synonyms, within 30 minutes), the changes a finding would make (the car), and the confidence and key of an event finding.
//
// A matched finding without a time of its own takes the instance's start and end; without an end, the instance's end.
// Only simple weekly series (FREQ=WEEKLY;BYDAY=XX) are expanded.
package extract

import (
	"math"
	"strings"
	"time"
)

// instance is one occurrence of an existing event.
type instance struct {
	ev         *ExistingEvent
	start, end time.Time // wall clock as UTC
	allDay     bool
	recurring  bool
	wd         int
}

func parseWall(s string) (t time.Time, allDay, ok bool) {
	if t, err := time.Parse(wallLayout, s); err == nil {
		return t, false, true
	}
	if t, err := time.Parse(dateLayout, s); err == nil {
		return t, true, true
	}
	return time.Time{}, false, false
}

// weeklyDay reads "FREQ=WEEKLY;BYDAY=WE" and returns the weekday.
func weeklyDay(rrule string) (int, bool) {
	if !strings.Contains(rrule, "FREQ=WEEKLY") {
		return 0, false
	}
	for _, part := range strings.Split(rrule, ";") {
		if v, ok := strings.CutPrefix(part, "BYDAY="); ok {
			for i, d := range byday {
				if v == d {
					return i, true
				}
			}
		}
	}
	return 0, false
}

// instanceOn is the existing event's occurrence on a day.
func instanceOn(e *ExistingEvent, d time.Time) (instance, bool) {
	st, allDay, ok := parseWall(e.Start)
	if !ok {
		return instance{}, false
	}
	en, _, okEnd := parseWall(e.End)
	if !okEnd {
		en = st
	}
	dur := en.Sub(st)
	inst := instance{ev: e, allDay: allDay}
	if e.RRule != nil {
		wd, weekly := weeklyDay(*e.RRule)
		if !weekly {
			return instance{}, false
		}
		sd := day(st.Year(), st.Month(), st.Day())
		if weekday(d) != wd || d.Before(sd) {
			return instance{}, false
		}
		inst.recurring, inst.wd = true, wd
		inst.start = d.Add(st.Sub(sd))
		inst.end = inst.start.Add(dur)
		return inst, true
	}
	if sd := day(st.Year(), st.Month(), st.Day()); !sd.Equal(d) {
		return instance{}, false
	}
	inst.start, inst.end = st, en
	return inst, true
}

// match compares an event finding with the reader's events.
func (a *analysis) match(l *located) {
	e := l.f.Event
	d, ok := parseDay(e.Start[:10])
	if !ok {
		return
	}
	fw := firstWord(e.Title)
	var start time.Time
	timed := len(e.Start) > 10
	if timed {
		start, _, _ = parseWall(e.Start)
	}
	for i := range a.cx.Events {
		ex := &a.cx.Events[i]
		if firstWord(ex.Summary) != fw {
			continue
		}
		if e.RRule != nil {
			wd, weekly := weeklyDay(*e.RRule)
			if !weekly {
				continue
			}
			if ex.RRule == nil {
				continue
			}
			if exWd, ok := weeklyDay(*ex.RRule); !ok || exWd != wd {
				continue
			}
		}
		inst, ok := instanceOn(ex, d)
		if !ok || (e.RRule != nil && !inst.recurring) {
			continue
		}
		if timed && !inst.allDay && absDuration(inst.start.Sub(start)) > 30*time.Minute {
			continue
		}
		m := &Match{Event: ex.ID}
		if inst.recurring && e.RRule == nil {
			m.RecurrenceID = ptr(inst.start.Format(wallLayout))
		}
		if e.Car && !ex.Car {
			m.Changes.Car = true
		}
		e.Match = m
		if !timed {
			if inst.allDay {
				e.Start, e.AllDay = fmtDay(inst.start), true
				e.End = ptr(fmtDay(inst.end))
			} else {
				e.Start, e.AllDay = inst.start.Format(wallLayout), false
				e.End = ptr(inst.end.Format(wallLayout))
			}
		} else if e.End == nil && !inst.allDay && inst.end.After(inst.start) {
			e.End = ptr(start.Add(inst.end.Sub(inst.start)).Format(wallLayout))
		}
		if m.Changes == (Changes{}) {
			l.f.State = StateKnown
		}
		return
	}
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// score sets the confidence and the key of an event finding: 0.6, and 0.1 for a time, an event word, a place and a
// matched "for".
func (a *analysis) score(l *located) {
	e := l.f.Event
	c := 0.6
	if !e.AllDay {
		c += 0.1
	}
	if l.hasWord {
		c += 0.1
	}
	if e.Place != nil {
		c += 0.1
	}
	if len(e.For) > 0 {
		c += 0.1
	}
	l.f.Confidence = math.Round(math.Min(c, 1)*100) / 100
	l.f.Key = "event|" + e.Start[:10] + "|" + firstWord(e.Title)
}

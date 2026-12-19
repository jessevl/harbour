// @file occurrences.go
// @description Overrides of a repeating event: finding or making the override for one occurrence, and re-keying what hangs off the master when the series moves in time (a pure move out of apply.go).
// Used by: Apply (apply.go).
package ical

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/recur"
)

// ---- occurrences ------------------------------------------------------------------------------------------------

// occurrenceComponent finds the override for the instant recurrenceID (RFC 3339), or makes it from the master.
func occurrenceComponent(root, master *contentline.Component, recurrenceID string, display *time.Location) (*contentline.Component, error) {
	want, err := time.Parse(time.RFC3339, recurrenceID)
	if err != nil {
		return nil, fmt.Errorf("recurrenceId %q is not an RFC 3339 time", recurrenceID)
	}
	var last *contentline.Component = master
	for _, c := range eventComponents(root) {
		if c == master {
			continue
		}
		last = c
		if l := c.Get("RECURRENCE-ID"); l != nil {
			if ts, _, _, err := recur.DateTime(l, root, display); err == nil && len(ts) > 0 && ts[0].Equal(want) {
				return c, nil
			}
		}
	}
	if master.Get("RRULE") == nil && master.Get("RDATE") == nil {
		return nil, fmt.Errorf("the event does not repeat")
	}
	// Copy every line of the master but RRULE, RDATE and EXDATE, alarms and unknown properties included.
	ov := master.Clone()
	ov.Remove(func(l *contentline.Line) bool { return l.Name == "RRULE" || l.Name == "RDATE" || l.Name == "EXDATE" })
	ms := master.Get("DTSTART")
	if ms == nil || len(dtValues(ms)) == 0 {
		return nil, fmt.Errorf("the event has no start")
	}
	startDT := valueToDT(dtValues(ms)[0], ms)
	ridDT := formatLike(want, startDT, root, display)
	oldStart, _, err := instant(startDT, root, display)
	if err != nil {
		return nil, err
	}
	rid, err := newDTLine("RECURRENCE-ID", ridDT)
	if err != nil {
		return nil, err
	}
	ov.Set(rid)
	if err := putDT(ov, "DTSTART", ridDT); err != nil {
		return nil, err
	}
	if me := master.Get("DTEND"); me != nil && len(dtValues(me)) > 0 {
		if oldEnd, _, err := instant(valueToDT(dtValues(me)[0], me), root, display); err == nil {
			if err := putDT(ov, "DTEND", formatLike(want.Add(oldEnd.Sub(oldStart)), startDT, root, display)); err != nil {
				return nil, err
			}
		}
	}
	root.AddChildAfter(last, ov)
	return ov, nil
}

type ovTimes struct {
	comp     *contentline.Component
	rid      time.Time
	start    time.Time
	hasStart bool
	duration time.Duration
	hasEndLn bool
	ridValid bool
	unmoved  bool
}

// overrideInstants records, before a series change, which overrides still sit at their original time.
func overrideInstants(root, master *contentline.Component, display *time.Location) []ovTimes {
	var out []ovTimes
	for _, c := range eventComponents(root) {
		if c == master {
			continue
		}
		o := ovTimes{comp: c}
		if l := c.Get("RECURRENCE-ID"); l != nil {
			if ts, _, _, err := recur.DateTime(l, root, display); err == nil && len(ts) > 0 {
				o.rid, o.ridValid = ts[0], true
			}
		}
		if l := c.Get("DTSTART"); l != nil {
			if ts, _, _, err := recur.DateTime(l, root, display); err == nil && len(ts) > 0 {
				o.start, o.hasStart = ts[0], true
			}
		}
		if l := c.Get("DTEND"); l != nil && o.hasStart {
			if ts, _, _, err := recur.DateTime(l, root, display); err == nil && len(ts) > 0 {
				o.duration, o.hasEndLn = ts[0].Sub(o.start), true
			}
		}
		o.unmoved = o.ridValid && o.hasStart && o.rid.Equal(o.start)
		out = append(out, o)
	}
	return out
}

// retimeSeries re-keys what hangs off a recurring master after its time of day changed (calendars.md, scope series):
// every RECURRENCE-ID, EXDATE and RDATE keeps its date and takes the new time of day, and an override that was not
// moved follows its instance. Overrides that were moved keep their own times.
func retimeSeries(t *target, oldStart, newStart DateTime, ovs []ovTimes) {
	if t.comp.Get("RRULE") == nil && t.comp.Get("RDATE") == nil {
		return
	}
	if (newStart.Date != "") != (oldStart.Date != "") {
		rekindSeries(t, oldStart, newStart, ovs)
		return
	}
	if newStart.Date != "" {
		return
	}
	oldT, _, err1 := instant(oldStart, t.root, t.display)
	newT, _, err2 := instant(newStart, t.root, t.display)
	if err1 != nil || err2 != nil {
		return
	}
	oldWall := formatLike(oldT, newStart, t.root, t.display)
	if oldWall.DateTime[11:] == newStart.DateTime[11:] {
		return // only the date or the zone moved: the occurrences' times of day stay
	}
	loc := t.display
	switch {
	case strings.HasSuffix(newStart.DateTime, "Z"):
		loc = time.UTC
	case newStart.TZID != "":
		loc = recur.Zone(newStart.TZID, t.root, t.display)
	}
	nl := newT.In(loc)
	retime := func(dt DateTime) (DateTime, bool) {
		in, date, err := instant(dt, t.root, t.display)
		if err != nil || date {
			return dt, false
		}
		w := in.In(loc)
		moved := recur.Resolve(w.Year(), w.Month(), w.Day(), nl.Hour(), nl.Minute(), nl.Second(), loc)
		return formatLike(moved, dt, t.root, t.display), true
	}
	retimeLine := func(l *contentline.Line) {
		var vals []string
		for _, v := range dtValues(l) {
			dt := valueToDT(v, l)
			if nd, ok := retime(dt); ok {
				if nv, _, err := icsValue(nd); err == nil {
					v = nv
				}
			}
			vals = append(vals, v)
		}
		l.Value = strings.Join(vals, ",")
	}
	for _, name := range []string{"EXDATE", "RDATE"} {
		for _, l := range t.comp.All(name) {
			if name == "EXDATE" && hasAuto(l) {
				continue
			}
			retimeLine(l)
		}
	}
	for _, o := range ovs {
		rl := o.comp.Get("RECURRENCE-ID")
		if rl == nil || !o.ridValid {
			continue
		}
		retimeLine(rl)
		if !o.unmoved {
			continue
		}
		newRid, _, _, err := firstTime(rl, t.root, t.display)
		if err != nil {
			continue
		}
		if sl := o.comp.Get("DTSTART"); sl != nil && len(dtValues(sl)) > 0 {
			sdt := valueToDT(dtValues(sl)[0], sl)
			_ = setDT(sl, formatLike(newRid, sdt, t.root, t.display))
			if el := o.comp.Get("DTEND"); el != nil && o.hasEndLn && len(dtValues(el)) > 0 {
				edt := valueToDT(dtValues(el)[0], el)
				_ = setDT(el, formatLike(newRid.Add(o.duration), edt, t.root, t.display))
			}
		}
	}
}

func firstTime(l *contentline.Line, root *contentline.Component, display *time.Location) (time.Time, bool, bool, error) {
	ts, d, f, err := recur.DateTime(l, root, display)
	if err != nil || len(ts) == 0 {
		return time.Time{}, false, false, fmt.Errorf("unreadable time")
	}
	return ts[0], d, f, nil
}

// NewUUID makes a random version 4 UUID.
func NewUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

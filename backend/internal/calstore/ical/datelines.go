// @file datelines.go
// @description Text, time and date-list lines of an event: replacing a scalar line in place, DTSTART and DTEND, DURATION masters, and EXDATE and RDATE lists (a pure move out of apply.go).
// Used by: Apply (apply.go).
package ical

import (
	"encoding/json"
	"fmt"
	"strings"

	"harbour/internal/contentline"
)

// ---- lines ----------------------------------------------------------------------------------------------------

// setText replaces the value of the first line of that name (keeping its parameters), adds one, or removes all when s is empty.
func setText(c *contentline.Component, name, s string) {
	if s == "" {
		c.Remove(func(l *contentline.Line) bool { return strings.EqualFold(l.Name, name) })
		return
	}
	if l := c.Get(name); l != nil {
		l.SetText(s)
		return
	}
	c.Add(contentline.NewTextLine(name, s))
}

// setRaw is setText for values that are not TEXT.
func setRaw(c *contentline.Component, name, v string) {
	if v == "" {
		c.Remove(func(l *contentline.Line) bool { return strings.EqualFold(l.Name, name) })
		return
	}
	if l := c.Get(name); l != nil {
		l.Value = v
		return
	}
	c.Add(contentline.NewLine(name, v))
}

func setStart(t *target, to json.RawMessage) error {
	var dt *DateTime
	if err := decode(to, &dt); err != nil {
		return err
	}
	if dt == nil || dt.IsZero() {
		return fmt.Errorf("start cannot be empty")
	}
	return putDT(t.comp, "DTSTART", *dt)
}

func setEnd(t *target, to json.RawMessage) error {
	var dt *DateTime
	if err := decode(to, &dt); err != nil {
		return err
	}
	if dt == nil || dt.IsZero() {
		t.comp.Remove(func(l *contentline.Line) bool { return l.Name == "DTEND" || l.Name == "DURATION" })
		return nil
	}
	if t.comp.Get("DTEND") == nil && t.comp.Get("DURATION") != nil {
		t.pendingEnd = dt
		return nil
	}
	return putDT(t.comp, "DTEND", *dt)
}

// putDT sets a DTSTART or DTEND line in place, or adds it.
func putDT(c *contentline.Component, name string, dt DateTime) error {
	if l := c.Get(name); l != nil {
		return setDT(l, dt)
	}
	l, err := newDTLine(name, dt)
	if err != nil {
		return err
	}
	c.Add(l)
	return nil
}

// finishDuration keeps a DURATION master on DURATION when its end was changed.
func finishDuration(t *target) error {
	if t.pendingEnd == nil {
		return nil
	}
	sl := t.comp.Get("DTSTART")
	if sl == nil || len(dtValues(sl)) == 0 {
		return fmt.Errorf("end needs a start")
	}
	start := valueToDT(dtValues(sl)[0], sl)
	d, ok := durationBetween(start, *t.pendingEnd, t.root, t.display)
	if !ok {
		return fmt.Errorf("cannot compute the duration to %v", *t.pendingEnd)
	}
	setRaw(t.comp, "DURATION", d)
	return nil
}

// setDateList edits the EXDATE or RDATE lines to match the wanted list by instant: lines (and values inside a list
// line) that stay keep their bytes; values that go are removed from their line; new ones get new lines after the last.
// EXDATE lines marked X-HARBOUR-AUTO are never touched.
func setDateList(t *target, name string, to json.RawMessage) error {
	var want []DateTime
	if err := decode(to, &want); err != nil {
		return err
	}
	type key struct {
		unix int64
		date bool
	}
	keyOf := func(dt DateTime) (key, error) {
		in, date, err := instant(dt, t.root, t.display)
		if err != nil {
			return key{}, err
		}
		if date {
			return key{in.In(t.display).Unix(), true}, nil
		}
		return key{in.Unix(), false}, nil
	}
	wanted := map[key]DateTime{}
	for _, dt := range want {
		k, err := keyOf(dt)
		if err != nil {
			return err
		}
		wanted[k] = dt
	}
	have := map[key]bool{}
	var drop []*contentline.Line
	for _, l := range t.comp.All(name) {
		if name == "EXDATE" && hasAuto(l) {
			continue
		}
		vals := dtValues(l)
		var keep []string
		for _, v := range vals {
			k, err := keyOf(valueToDT(v, l))
			if err != nil {
				keep = append(keep, v) // unreadable: leave it alone
				continue
			}
			if _, ok := wanted[k]; ok && !have[k] {
				have[k] = true
				keep = append(keep, v)
			}
		}
		switch {
		case len(keep) == 0:
			drop = append(drop, l)
		case len(keep) != len(vals):
			l.Value = strings.Join(keep, ",")
		}
	}
	if len(drop) > 0 {
		set := map[*contentline.Line]bool{}
		for _, l := range drop {
			set[l] = true
		}
		t.comp.Remove(func(l *contentline.Line) bool { return set[l] })
	}
	// New values in the form of the start, one line each, in the order given.
	for _, dt := range want {
		k, _ := keyOf(dt)
		if have[k] {
			continue
		}
		have[k] = true
		l, err := newDTLine(name, dt)
		if err != nil {
			return err
		}
		t.comp.Add(l)
	}
	return nil
}

// setConference writes the one video call a person added as RFC 7986 CONFERENCE;VALUE=URI;FEATURE=VIDEO and nothing
// else: an empty value removes the CONFERENCE lines (a provider's own X- properties stay), and any other property of
// the component is untouched.
func setConference(c *contentline.Component, uri string) error {
	if uri == "" {
		c.Remove(func(l *contentline.Line) bool { return strings.EqualFold(l.Name, "CONFERENCE") })
		return nil
	}
	low := strings.ToLower(uri)
	if (!strings.HasPrefix(low, "https://") && !strings.HasPrefix(low, "http://")) || strings.ContainsAny(uri, " \t\r\n") {
		return fmt.Errorf("conference must be an http or https address")
	}
	c.Remove(func(l *contentline.Line) bool { return strings.EqualFold(l.Name, "CONFERENCE") })
	line := contentline.NewLine("CONFERENCE", uri)
	line.SetParam("VALUE", "URI")
	line.SetParam("FEATURE", "VIDEO")
	c.Add(line)
	return nil
}

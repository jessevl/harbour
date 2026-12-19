// @file apply.go
// @description Applies a JSON change (per-property merge) to a parsed VCALENDAR, touching only the lines of the changed fields.
// Used by: internal/calendar (PATCH, term time), internal/calstore.Edit callers.
//
// How a field maps to lines is as follows: a scalar replaces the value of its first line in
// place and keeps that line's parameters; a list is matched to the existing lines by value, so lines whose value
// stays keep their raw bytes (Apple's itemN groups included); times keep the line's TZID form; an override for one
// occurrence is a copy of the master's lines without RRULE, RDATE and EXDATE.
package ical

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"harbour/internal/calstore/patch"
	"harbour/internal/contentline"
	"harbour/internal/props"
)

// Now is the clock for DTSTAMP and LAST-MODIFIED; tests replace it.
var Now = time.Now

// target is the component a change is written to.
type target struct {
	root, comp *contentline.Component
	display    *time.Location
	master     bool
	pendingEnd *DateTime // an end to write as DURATION
}

type fieldDef struct {
	get  func(e *Event) any
	set  func(t *target, to json.RawMessage) error
	time bool // raises SEQUENCE
}

var readOnly = map[string]bool{"uid": true, "allDay": true, "source": true, "sequence": true, "created": true, "lastModified": true}

// applyOrder puts the times first: DURATION is recomputed from them.
var applyOrder = []string{
	"start", "end", "rrule", "exdates", "rdates", "summary", "description", "location", "place", "for",
	"termOnly", "car", "travel", "reminders", "status", "transp", "class", "url", "conference", "attendees", "organizer",
}

var fields map[string]fieldDef

func init() {
	text := func(prop string, get func(e *Event) *string) fieldDef {
		return fieldDef{
			get: func(e *Event) any { return *get(e) },
			set: func(t *target, to json.RawMessage) error {
				var s string
				if err := decode(to, &s); err != nil {
					return err
				}
				setText(t.comp, prop, s)
				return nil
			},
		}
	}
	rawProp := func(prop string, get func(e *Event) *string) fieldDef {
		return fieldDef{
			get: func(e *Event) any { return *get(e) },
			set: func(t *target, to json.RawMessage) error {
				var s string
				if err := decode(to, &s); err != nil {
					return err
				}
				setRaw(t.comp, prop, strings.TrimSpace(s))
				return nil
			},
		}
	}
	enum := func(prop string, get func(e *Event) *string, allowed ...string) fieldDef {
		return fieldDef{
			get: func(e *Event) any { return *get(e) },
			set: func(t *target, to json.RawMessage) error {
				var s string
				if err := decode(to, &s); err != nil {
					return err
				}
				s = strings.ToLower(s)
				if s != "" {
					ok := false
					for _, a := range allowed {
						ok = ok || a == s
					}
					if !ok {
						return fmt.Errorf("%s must be one of %s", strings.ToLower(prop), strings.Join(allowed, ", "))
					}
				}
				setRaw(t.comp, prop, strings.ToUpper(s))
				return nil
			},
		}
	}
	fields = map[string]fieldDef{
		"summary":     text("SUMMARY", func(e *Event) *string { return &e.Summary }),
		"description": text("DESCRIPTION", func(e *Event) *string { return &e.Description }),
		"location":    text("LOCATION", func(e *Event) *string { return &e.Location }),
		"place":       rawProp(props.PropPlace, func(e *Event) *string { return &e.Place }),
		"url":         rawProp("URL", func(e *Event) *string { return &e.URL }),
		"status":      enum("STATUS", func(e *Event) *string { return &e.Status }, "confirmed", "tentative", "cancelled"),
		"transp":      enum("TRANSP", func(e *Event) *string { return &e.Transp }, "opaque", "transparent"),
		"conference": {
			get: func(e *Event) any { return e.Conference },
			set: func(t *target, to json.RawMessage) error {
				var s string
				if err := decode(to, &s); err != nil {
					return err
				}
				return setConference(t.comp, strings.TrimSpace(s))
			},
		},
		"class": enum("CLASS", func(e *Event) *string { return &e.Class }, "public", "private", "confidential"),
		"rrule": {
			time: true,
			get:  func(e *Event) any { return e.RRule },
			set: func(t *target, to json.RawMessage) error {
				var s string
				if err := decode(to, &s); err != nil {
					return err
				}
				if !t.master && s != "" {
					return fmt.Errorf("rrule cannot be set on one occurrence")
				}
				setRaw(t.comp, "RRULE", strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "RRULE:")))
				return nil
			},
		},
		"start": {time: true, get: func(e *Event) any { return e.Start }, set: setStart},
		"end":   {time: true, get: func(e *Event) any { return e.End }, set: setEnd},
		"exdates": {
			time: true,
			get:  func(e *Event) any { return e.ExDates },
			set:  func(t *target, to json.RawMessage) error { return setDateList(t, "EXDATE", to) },
		},
		"rdates": {
			time: true,
			get:  func(e *Event) any { return e.RDates },
			set:  func(t *target, to json.RawMessage) error { return setDateList(t, "RDATE", to) },
		},
		"for": {
			get: func(e *Event) any { return e.For },
			set: func(t *target, to json.RawMessage) error {
				var ids []string
				if err := decode(to, &ids); err != nil {
					return err
				}
				setRaw(t.comp, props.PropFor, strings.Join(ids, ","))
				return nil
			},
		},
		"termOnly": {
			get: func(e *Event) any { return e.TermOnly },
			set: func(t *target, to json.RawMessage) error {
				var b bool
				if err := decode(to, &b); err != nil {
					return err
				}
				if b {
					if t.comp.Get(props.PropTermOnly) == nil {
						t.comp.Add(contentline.NewLine(props.PropTermOnly, "TRUE"))
					} else {
						t.comp.Get(props.PropTermOnly).Value = "TRUE"
					}
				} else {
					setRaw(t.comp, props.PropTermOnly, "")
				}
				return nil
			},
		},
		"car": {
			get: func(e *Event) any { return e.Car },
			set: func(t *target, to json.RawMessage) error {
				var b bool
				if err := decode(to, &b); err != nil {
					return err
				}
				if b {
					setRaw(t.comp, props.PropCar, "TRUE")
				} else {
					setRaw(t.comp, props.PropCar, "")
				}
				return nil
			},
		},
		"travel": {
			get: func(e *Event) any { return e.Travel },
			set: func(t *target, to json.RawMessage) error {
				var n int
				if err := decode(to, &n); err != nil {
					return err
				}
				if n < 0 || n > maxTravel {
					return fmt.Errorf("travel must be 0 to %d minutes", maxTravel)
				}
				setTravel(t.comp, n)
				return nil
			},
		},
		"reminders": {get: func(e *Event) any { return e.Reminders }, set: setReminders},
		"attendees": {get: func(e *Event) any { return e.Attendees }, set: setAttendees},
		"organizer": {get: func(e *Event) any { return e.Organizer }, set: setOrganizer},
	}
}

func decode(raw json.RawMessage, v any) error { return patch.Decode(raw, v) }

// Apply writes the changes into root. scope is series (the master) or occurrence (the override for recurrenceId, made
// from the master when there is none). Each change names the value the writer started from; where the stored value
// differs the change is still written (last writer wins) and the field is returned in conflicts. Nothing is written
// when no change alters the text.
func Apply(root *contentline.Component, scope Scope, recurrenceID string, changes map[string]Change, display *time.Location) (conflicts []string, err error) {
	if display == nil {
		display = time.UTC
	}
	for name := range changes {
		if readOnly[name] {
			return nil, fmt.Errorf("%s cannot be changed", name)
		}
		if _, ok := fields[name]; !ok {
			return nil, fmt.Errorf("unknown field %q", name)
		}
	}
	if len(changes) == 0 {
		return nil, nil
	}
	master, _ := split(root)
	if master == nil {
		return nil, invalid("valid-calendar-data", "no VEVENT in the object")
	}
	t := &target{root: root, comp: master, display: display, master: true}
	switch scope {
	case ScopeSeries, "":
	case ScopeOccurrence:
		comp, err := occurrenceComponent(root, master, recurrenceID, display)
		if err != nil {
			return nil, err
		}
		t.comp, t.master = comp, comp == master
	default:
		return nil, fmt.Errorf("scope %q is not handled here", scope)
	}

	before := root.Bytes()
	cur := readComponent(root, t.comp, display)
	served := ForClient(cur, root, display) // the times as the app was handed them: the same values as the stored ones
	oldStart := cur.Start
	oldRids := overrideInstants(root, master, display)

	timeChanged := false
	for _, name := range applyOrder {
		ch, ok := changes[name]
		if !ok {
			continue
		}
		def := fields[name]
		if !t.master && (name == "exdates" || name == "rdates") {
			return nil, fmt.Errorf("%s cannot be set on one occurrence", name)
		}
		if len(ch.From) > 0 && !sameJSON(def.get(&cur), ch.From) && !sameJSON(def.get(&served), ch.From) {
			conflicts = append(conflicts, name)
		}
		if sameJSON(def.get(&cur), ch.To) || sameJSON(def.get(&served), ch.To) {
			continue
		}
		if err := def.set(t, ch.To); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		timeChanged = timeChanged || def.time
	}

	if err := finishDuration(t); err != nil {
		return nil, err
	}
	if t.master && scope != ScopeOccurrence {
		if _, ok := changes["start"]; ok && oldStart != nil {
			if ns := readComponent(root, t.comp, display).Start; ns != nil {
				retimeSeries(t, *oldStart, *ns, oldRids)
			}
		}
		// A new rule or start for all events: what no longer falls on it goes (an override, an exception).
		_, ruleChanged := changes["rrule"]
		_, startChanged := changes["start"]
		if (ruleChanged || startChanged) && string(root.Bytes()) != string(before) {
			dropOrphans(t)
		}
	}
	if string(root.Bytes()) == string(before) {
		return conflicts, nil
	}
	if err := root.Check(); err != nil {
		return nil, err
	}
	housekeeping(t.comp, timeChanged)
	sort.Strings(conflicts)
	return conflicts, nil
}

// housekeeping sets DTSTAMP and LAST-MODIFIED, and raises SEQUENCE when a time or the rule changed.
func housekeeping(c *contentline.Component, timeChanged bool) {
	stamp := Now().UTC().Format("20060102T150405Z")
	setRaw(c, "DTSTAMP", stamp)
	setRaw(c, "LAST-MODIFIED", stamp)
	if timeChanged {
		n := 0
		if l := c.Get("SEQUENCE"); l != nil {
			n, _ = strconv.Atoi(strings.TrimSpace(l.Value))
		}
		setRaw(c, "SEQUENCE", strconv.Itoa(n+1))
	}
}

func sameJSON(current any, raw json.RawMessage) bool { return patch.Same(current, raw) }

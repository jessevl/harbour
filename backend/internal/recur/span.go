// @file span.go
// @description The first start and last end over all instances of an object, for the calendar index (rangeStart, rangeEnd).
// Used by: internal/calstore/ical (ReadIndex).
package recur

import (
	"errors"
	"fmt"
	"time"

	"harbour/internal/contentline"
)

// Span gives the first start and the last end over all instances, for the index (rangeStart, rangeEnd).
// Endless rules end at Unbounded. Overrides moved outside the rule's span widen it.
// EXDATEs are not subtracted: the span is a superset, which is all a prefilter needs.
func Span(root *contentline.Component, display *time.Location) (start, end time.Time, recurs bool, err error) {
	if root == nil {
		return start, end, false, errors.New("recur: no calendar object")
	}
	if display == nil {
		display = time.UTC
	}
	groups := collect(root)
	if len(groups) == 0 {
		return start, end, false, errors.New("recur: no VEVENT in the object")
	}
	first := true
	widen := func(s, e time.Time) {
		if e.Before(s) {
			e = s
		}
		if first || s.Before(start) {
			start = s
		}
		if first || e.After(end) {
			end = e
		}
		first = false
	}
	for _, g := range groups {
		var m *event
		if g.master != nil {
			if m, err = parseMaster(root, g.master, display); err != nil {
				return time.Time{}, time.Time{}, false, fmt.Errorf("span: %w", err)
			}
			recurs = recurs || m.rule != nil || len(m.rdates) > 0
			switch {
			case m.rule == nil:
				widen(m.start, m.endOf(m.start))
			case m.rule.endless():
				widen(m.start, Unbounded)
			default:
				ended := m.each(time.Time{}, func(s time.Time) bool {
					widen(s, m.endOf(s))
					return true
				})
				if !ended {
					widen(m.start, Unbounded)
				}
			}
			for _, rd := range m.rdates {
				widen(rd.t, m.endOf(rd.t))
			}
		}
		for _, c := range g.overrides {
			recurs = true
			if o := parseOverride(root, c, m, display); o.ok {
				widen(o.start, o.end)
			}
		}
	}
	if first {
		return time.Time{}, time.Time{}, false, errors.New("recur: no readable VEVENT in the object")
	}
	return start, end, recurs, nil
}

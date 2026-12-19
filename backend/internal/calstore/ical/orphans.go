// @file orphans.go
// @description After a rule or start change for all events, drops the overrides and exceptions that no longer fall on the series.
// Used by: Apply (scope series), through internal/calendar's PATCH.
package ical

import (
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/recur"
)

// dropOrphans removes the overrides and the person's exceptions that are no longer an occurrence of the series (what
// Google and Apple do). Occurrences of the new rule and RDATEs stay, and so do their overrides; automatic (term time)
// exceptions are rebuilt elsewhere and never touched. A series whose rule cannot be read is left as it is.
func dropOrphans(t *target) {
	master := t.comp
	var ids []time.Time
	type item struct {
		comp *contentline.Component
		idx  int
	}
	var items []item
	for _, c := range eventComponents(t.root) {
		l := c.Get("RECURRENCE-ID")
		if c == master || l == nil {
			continue
		}
		ts, _, _, err := recur.DateTime(l, t.root, t.display)
		if err != nil || len(ts) == 0 {
			continue
		}
		items = append(items, item{comp: c, idx: len(ids)})
		ids = append(ids, ts[0])
	}
	type exv struct {
		line *contentline.Line
		vals []string
		idx  []int
	}
	var exs []exv
	for _, l := range master.All("EXDATE") {
		if hasAuto(l) {
			continue
		}
		ts, _, _, err := recur.DateTime(l, t.root, t.display)
		vals := dtValues(l)
		if err != nil || len(ts) != len(vals) {
			continue
		}
		e := exv{line: l, vals: vals}
		for _, x := range ts {
			e.idx = append(e.idx, len(ids))
			ids = append(ids, x)
		}
		exs = append(exs, e)
	}
	if len(ids) == 0 {
		return
	}
	on, err := recur.Occurs(t.root, master, t.display, ids)
	if err != nil {
		return
	}
	for _, it := range items {
		if !on[it.idx] {
			t.root.RemoveChild(it.comp)
		}
	}
	for _, e := range exs {
		var keep []string
		for i, v := range e.vals {
			if on[e.idx[i]] {
				keep = append(keep, v)
			}
		}
		switch {
		case len(keep) == len(e.vals):
		case len(keep) == 0:
			master.Remove(func(l *contentline.Line) bool { return l == e.line })
		default:
			e.line.Value = strings.Join(keep, ",")
		}
	}
}

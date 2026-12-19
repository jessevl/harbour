// @file carry.go
// @description The sticky X-HARBOUR-* rule: a DAV write that drops one of Harbour's properties gets it back from the previous version.
// Used by: internal/calstore (Put with Via "dav").
//
// No phone edits Harbour's properties, so a missing one means a client dropped what it did not know.
// The match is per component: the master, and each override by its RECURRENCE-ID instant. Lines are carried by name
// (all lines of a repeating property such as X-HARBOUR-GRAPH together), so a client that rewrites one X-HARBOUR-FOR keeps its own value, and a client that drops it gets the old one.
package ical

import (
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/recur"
)

// CarryOver copies every X-HARBOUR-* line of prev that next lacks into the matching component of next, with its raw
// bytes. It reports whether next changed.
func CarryOver(prev, next *contentline.Component) (changed bool) {
	nextByKey := map[string]*contentline.Component{}
	for _, c := range eventComponents(next) {
		nextByKey[ridKey(next, c)] = c
	}
	for _, pc := range eventComponents(prev) {
		nc := nextByKey[ridKey(prev, pc)]
		if nc == nil {
			continue
		}
		// The names the client sent, taken before anything is added, so every line of a repeating property comes back.
		sent := map[string]bool{}
		for _, l := range nc.Lines {
			sent[strings.ToUpper(l.Name)] = true
		}
		for _, l := range pc.Lines {
			if props.IsHarbour(l.Name) && !sent[strings.ToUpper(l.Name)] {
				nc.Add(l.Clone())
				changed = true
			}
		}
	}
	return changed
}

// ridKey identifies a component inside its object: "" for a master, the RECURRENCE-ID instant otherwise.
func ridKey(root, c *contentline.Component) string {
	l := c.Get("RECURRENCE-ID")
	if l == nil {
		return ""
	}
	if ts, _, _, err := recur.DateTime(l, root, time.UTC); err == nil && len(ts) > 0 {
		return ts[0].UTC().Format(time.RFC3339)
	}
	return "raw:" + l.Value
}

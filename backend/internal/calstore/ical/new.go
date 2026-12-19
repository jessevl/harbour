// @file new.go
// @description Builds a new VCALENDAR from a JSON event (a create from the API or the typed line).
// Used by: internal/calendar.
//
// The object is written through the same field setters as a change, so a create and a later edit agree on how every
// field maps to lines. There is no VTIMEZONE: TZID names an IANA zone, which every client Harbour supports resolves
// by name. (Writing one needs the zone's rules, which Go does not expose.)
package ical

import (
	"encoding/json"
	"fmt"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/props"
)

// New makes the VCALENDAR for an event. The UID is generated when the event has none. The start is required.
func New(ev Event, prodID string) (*contentline.Component, error) {
	if ev.Start == nil || ev.Start.IsZero() {
		return nil, fmt.Errorf("start: an event needs a start")
	}
	if ev.UID == "" {
		ev.UID = NewUUID()
	}
	root := contentline.NewComponent("VCALENDAR")
	root.Add(contentline.NewLine("VERSION", "2.0"))
	root.Add(contentline.NewLine("PRODID", prodID))
	root.Add(contentline.NewLine("CALSCALE", "GREGORIAN"))
	vev := contentline.NewComponent("VEVENT")
	root.AddChild(vev)
	stamp := Now().UTC().Format("20060102T150405Z")
	vev.Add(contentline.NewTextLine("UID", ev.UID))
	vev.Add(contentline.NewLine("DTSTAMP", stamp))
	vev.Add(contentline.NewLine("CREATED", stamp))
	vev.Add(contentline.NewLine("LAST-MODIFIED", stamp))
	vev.Add(contentline.NewLine("SEQUENCE", "0"))

	tg := &target{root: root, comp: vev, display: time.UTC, master: true}
	for _, name := range applyOrder {
		def := fields[name]
		v := def.get(&ev)
		if sameJSON(v, nil) {
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		if err := def.set(tg, raw); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := finishDuration(tg); err != nil {
		return nil, err
	}
	// The mail an event was made from can be set on a create (accepting a finding), never changed afterwards.
	if ev.Source != "" {
		setRaw(vev, props.PropSource, ev.Source)
	}
	if err := root.Check(); err != nil {
		return nil, err
	}
	return root, nil
}

// @file clientzone.go
// @description ForClient: an event's times in zones a client can read, for the JSON the app is handed.
// Used by: internal/calendar (objectJSON, deleted copies), apply.go (a change that sends a served time back).
//
// The stored text keeps its TZID (times keep their TZID); only what a client is given changes. Outlook writes
// its own zone names ("Customized Time Zone", Windows names) with a VTIMEZONE, which the grid resolves through
// recur.Zone but which Intl and dayjs cannot read.
package ical

import (
	"slices"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/recur"
)

// ForClient returns ev with every time in a zone a client can read. A TZID that is not an IANA name is named by the
// IANA zone it resolves to (the one the grid places it in) with the same wall clock; one no IANA zone stands for (a
// fixed offset) is given as UTC. A write that sends such a time back unchanged is no change (see Apply).
func ForClient(ev Event, root *contentline.Component, display *time.Location) Event {
	if display == nil {
		display = time.UTC
	}
	fix := func(dt DateTime) DateTime {
		if dt.TZID == "" || dt.Date != "" || strings.HasSuffix(dt.DateTime, "Z") {
			return dt
		}
		if name, ok := recur.IANAName(dt.TZID, root, display); ok {
			dt.TZID = name
			return dt
		}
		t, _, err := instant(dt, root, display)
		if err != nil {
			return DateTime{DateTime: dt.DateTime}
		}
		return DateTime{DateTime: t.UTC().Format("2006-01-02T15:04:05") + "Z"}
	}
	for _, p := range []**DateTime{&ev.Start, &ev.End} {
		if *p != nil {
			v := fix(**p)
			*p = &v
		}
	}
	ev.ExDates = slices.Clone(ev.ExDates)
	for i := range ev.ExDates {
		ev.ExDates[i] = fix(ev.ExDates[i])
	}
	ev.RDates = slices.Clone(ev.RDates)
	for i := range ev.RDates {
		ev.RDates[i] = fix(ev.RDates[i])
	}
	return ev
}

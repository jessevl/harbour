// @file details.go
// @description What an event says, as strings that can be compared: a mail that brings an event again is only "already in the calendar" when it says what the stored one does. Details is what an event says besides its times, Occurrence one changed occurrence of a series with its times, OccurrenceID the occurrence an object is about when it holds no series, OccurrenceAt an occurrence as it stands.
// Used by: internal/extract (stored.go), internal/mail (findings_ctx.go, imip_accept.go), internal/itip.
//
// Both sides are read with Read and ForClient, so the same event written by two programs gives the same strings. People,
// alarms and Harbour's own properties are left out: the household changes those itself.
package ical

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/recur"
)

// Details is what an event says besides its start and end: title, description, place, address, status, rule and
// exceptions. Runs of white space count as one space, and no status is a confirmed one.
func Details(ev Event) string {
	words := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	dates := func(ds []DateTime) []string {
		out := make([]string, 0, len(ds))
		for _, d := range ds {
			out = append(out, d.Date+d.DateTime+" "+d.TZID)
		}
		slices.Sort(out)
		return out
	}
	status := strings.ToLower(ev.Status)
	if status == "confirmed" {
		status = ""
	}
	b, _ := json.Marshal([]any{words(ev.Summary), words(ev.Description), words(ev.Location), ev.URL, status, strings.ToUpper(ev.RRule), dates(ev.ExDates), dates(ev.RDates)})
	return string(b)
}

// Occurrence is what a changed occurrence of a series says: the instant it replaces (RFC 3339), its times and its details.
func Occurrence(rid string, ev Event, display *time.Location) string {
	at := func(d *DateTime) string {
		if d == nil {
			return ""
		}
		if t, day, err := instant(*d, nil, display); err == nil && !day {
			return t.UTC().Format(time.RFC3339)
		}
		return d.Date + d.DateTime
	}
	return strings.Join([]string{rid, at(ev.Start), at(ev.End), Details(ev)}, "\n")
}

// OccurrenceID is the instant (RFC 3339 in display) of the occurrence that an object without a series is about: an
// invitation to, or a cancellation of, one occurrence. "" when the object holds the event itself.
func OccurrenceID(root *contentline.Component, display *time.Location) string {
	m, _ := split(root)
	if m == nil {
		return ""
	}
	l := m.Get("RECURRENCE-ID")
	if l == nil {
		return ""
	}
	ts, _, _, err := recur.DateTime(l, root, display)
	if err != nil || len(ts) == 0 {
		return ""
	}
	return ts[0].In(display).Format(time.RFC3339)
}

// OccurrenceAt is what the occurrence of a series at rid (RFC 3339) says now: its override, or the series at that time.
// It gives the values Apply compares a change of that occurrence with.
func OccurrenceAt(master Event, overrides []Override, rid string, display *time.Location) Event {
	want, err := time.Parse(time.RFC3339, rid)
	if err != nil || master.Start == nil {
		return master
	}
	for _, o := range overrides {
		if at, err := time.Parse(time.RFC3339, o.RecurrenceID); err == nil && at.Equal(want) {
			return o.Event
		}
	}
	ev := master
	ev.RRule, ev.RDates, ev.ExDates = "", nil, nil
	start := formatLike(want, *master.Start, nil, display)
	ev.Start = &start
	if master.End != nil {
		first, _, err1 := instant(*master.Start, nil, display)
		last, _, err2 := instant(*master.End, nil, display)
		if err1 == nil && err2 == nil {
			end := formatLike(want.Add(last.Sub(first)), *master.Start, nil, display)
			ev.End = &end
		}
	}
	return ev
}

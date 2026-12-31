// @file stored.go
// @description Whether a calendar part of a mail says anything the stored event does not: its times, and, where the reader can change the stored event, its details and its changed occurrences too. A part that says the same is known; one that differs is offered, so an update by mail reaches the calendar.
// Used by: imip.go, ics.go.
package extract

import (
	"slices"
	"strings"
	"time"

	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
)

// fileEvent is one event of a calendar part, read as the store reads it.
type fileEvent struct {
	details     string
	occurrences []string
	occurrence  string // what the part says when it is about one occurrence of a series only, else ""
}

// storedAs is the stored event with a UID, or nil: one the reader can change goes before a copy they only see, since
// accepting writes to that one.
func (a *analysis) storedAs(uid string) *ExistingEvent {
	var found *ExistingEvent
	for i := range a.cx.Events {
		e := &a.cx.Events[i]
		if e.UID == uid && (found == nil || (found.Details == nil && e.Details != nil)) {
			found = e
		}
	}
	return found
}

// readFileEvents reads the events of a calendar part by UID. A part that is no iCalendar gives none, and then only
// the times are compared.
func readFileEvents(text string, loc *time.Location) map[string]fileEvent {
	file, err := contentline.Parse([]byte(text))
	if err != nil {
		return nil
	}
	var zones []*contentline.Component
	byUID := map[string][]*contentline.Component{}
	for _, c := range file.Children {
		switch c.Name {
		case "VTIMEZONE":
			zones = append(zones, c)
		case "VEVENT":
			if l := c.Get("UID"); l != nil {
				uid := strings.TrimSpace(l.Value)
				byUID[uid] = append(byUID[uid], c)
			}
		}
	}
	out := make(map[string]fileEvent, len(byUID))
	for uid, events := range byUID {
		root := contentline.NewComponent("VCALENDAR")
		root.Children = slices.Concat(zones, events)
		master, overrides, err := ical.Read(root, loc)
		if err != nil {
			continue
		}
		master = ical.ForClient(master, root, loc)
		f := fileEvent{details: ical.Details(master)}
		if rid := ical.OccurrenceID(root, loc); rid != "" {
			f.occurrence = ical.Occurrence(rid, master, loc)
		}
		for _, o := range overrides {
			f.occurrences = append(f.occurrences, ical.Occurrence(o.RecurrenceID, ical.ForClient(o.Event, root, loc), loc))
		}
		slices.Sort(f.occurrences)
		out[uid] = f
	}
	return out
}

// sameTimes compares a stored event's start and end ("" for none) with a file's.
func (e *ExistingEvent) sameTimes(start string, end *string) bool {
	return e.Start == start && ptrEq(e.End, end)
}

// says reports whether the stored event already says what a part's event with these times does. all includes the changed
// occurrences the part carries next to the series; a part about one occurrence of a series is compared with that one.
func (e *ExistingEvent) says(start string, end *string, f fileEvent, read, all bool) bool {
	if e.Details == nil || !read {
		return e.sameTimes(start, end)
	}
	if f.occurrence != "" && e.RRule != nil {
		return slices.Contains(e.Occurrences, f.occurrence)
	}
	return e.sameTimes(start, end) && *e.Details == f.details && (!all || slices.Equal(e.Occurrences, f.occurrences))
}

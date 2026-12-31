// @file itip.go
// @description iTIP/iMIP objects (RFC 5546, RFC 6047) on contentline: Request, Cancel and Reply build the VCALENDAR that travels in a mail's text/calendar part from an event of the calendar model, and Read parses a received one into its method, the event and the people. Pure: no storage, no network.
// Used by: internal/mail (invitations out, replies and invitations in, the body answer's `calendar`).
//
// The object that travels is a copy with a METHOD and only what RFC 5546 requires for the method (one VEVENT; a REPLY
// carries only the replying ATTENDEE), built through ical.New so a create and an invitation write times the same way. The
// stored event keeps every unknown property untouched: nothing here writes back.
package itip

import (
	"fmt"
	"strings"
	"time"

	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
)

// Methods Harbour sends and reads.
const (
	MethodRequest = "REQUEST"
	MethodCancel  = "CANCEL"
	MethodReply   = "REPLY"
)

// Invitation is a parsed iTIP object.
type Invitation struct {
	Method    string
	UID       string
	Sequence  int
	Organizer ical.Person
	Attendees []ical.Person
	Event     ical.Event
	// RecurrenceID is the occurrence (RFC 3339 in the display zone) the object is about when it does not hold the series.
	RecurrenceID string
}

// ContentType is the MIME type of the part, with its method.
func ContentType(method string) string { return "text/calendar; method=" + method + "; charset=UTF-8" }

func build(method string, ev ical.Event, organizer ical.Person, attendees []ical.Person, status, prodID string) ([]byte, error) {
	if strings.TrimSpace(organizer.Email) == "" {
		return nil, fmt.Errorf("itip: an invitation needs an organizer")
	}
	ev.Organizer = &organizer
	ev.Attendees = attendees
	ev.Reminders = nil // an alarm is the organizer's own business
	ev.Source = ""
	root, err := ical.New(ev, prodID)
	if err != nil {
		return nil, fmt.Errorf("build %s: %w", method, err)
	}
	root.Set(contentline.NewLine("METHOD", method))
	vev := root.Find("VEVENT")[0]
	vev.Set(contentline.NewLine("SEQUENCE", fmt.Sprint(ev.Sequence)))
	if status != "" {
		vev.Set(contentline.NewLine("STATUS", status))
	}
	if method == MethodRequest {
		for _, l := range vev.All("ATTENDEE") {
			l.SetParam("RSVP", "TRUE")
		}
	}
	return root.Bytes(), nil
}

// Request builds METHOD:REQUEST for attendees (each needs-action unless the model says otherwise). ev.Sequence is the
// sequence sent; the caller raises it for a change.
func Request(ev ical.Event, organizer ical.Person, attendees []ical.Person, prodID string) ([]byte, error) {
	out := make([]ical.Person, 0, len(attendees))
	for _, a := range attendees {
		if a.Partstat == "" {
			a.Partstat = "needs-action"
		}
		if a.Role == "" {
			a.Role = "req-participant"
		}
		out = append(out, a)
	}
	// Guests whose app ignores CONFERENCE still find the call: the description carries the link too.
	if ev.Conference != "" && !strings.Contains(ev.Description, ev.Conference) {
		ev.Description = strings.TrimSpace(ev.Description + "\n\nJoin: " + ev.Conference)
	}
	return build(MethodRequest, ev, organizer, out, "", prodID)
}

// Cancel builds METHOD:CANCEL with STATUS:CANCELLED and a raised sequence.
func Cancel(ev ical.Event, organizer ical.Person, attendees []ical.Person, prodID string) ([]byte, error) {
	ev.Sequence++
	return build(MethodCancel, ev, organizer, attendees, "CANCELLED", prodID)
}

// Reply builds METHOD:REPLY from an attendee to the organizer, with the attendee's PARTSTAT (accepted, tentative or
// declined).
func Reply(ev ical.Event, organizer, attendee ical.Person, partstat, prodID string) ([]byte, error) {
	switch partstat = strings.ToLower(partstat); partstat {
	case "accepted", "tentative", "declined":
	default:
		return nil, fmt.Errorf("itip: %q is not an answer to an invitation", partstat)
	}
	attendee.Partstat = partstat
	attendee.Role = ""
	ev.Description, ev.Location, ev.Place, ev.For, ev.RRule = "", "", "", nil, ""
	return build(MethodReply, ev, organizer, []ical.Person{attendee}, "", prodID)
}

// Read parses the text of a text/calendar part. Only the first VEVENT is read; display is the zone times are shown in.
func Read(part []byte, display *time.Location) (*Invitation, error) {
	root, err := contentline.Parse(part)
	if err != nil {
		return nil, fmt.Errorf("read calendar part: %w", err)
	}
	if display == nil {
		display = time.UTC
	}
	m := root.Get("METHOD")
	if m == nil {
		return nil, fmt.Errorf("read calendar part: no METHOD")
	}
	master, _, err := ical.Read(root, display)
	if err != nil {
		return nil, fmt.Errorf("read calendar part: %w", err)
	}
	inv := &Invitation{Method: strings.ToUpper(strings.TrimSpace(m.Value)), UID: master.UID, Sequence: master.Sequence, Attendees: master.Attendees, Event: master, RecurrenceID: ical.OccurrenceID(root, display)}
	if master.Organizer != nil {
		inv.Organizer = *master.Organizer
	}
	if inv.UID == "" {
		return nil, fmt.Errorf("read calendar part: no UID")
	}
	return inv, nil
}

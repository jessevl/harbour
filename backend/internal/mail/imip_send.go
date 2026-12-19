// @file imip_send.go
// @description Invitations that go out (compose.md, "Invitations", "Out"): POST /api/calendar/events/{id}/invitations. The stored event first gets ORGANIZER (the sending account's address) and each attendee PARTSTAT=NEEDS-ACTION, written through the calendar; then METHOD:REQUEST (or CANCEL) goes to the attendees from the organizer's own account through the outbox, with Undo.
// Used by: internal/calendar (the Inviter interface, wired in internal/server).
package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calendar"
	"harbour/internal/calstore/ical"
	"harbour/internal/household"
	"harbour/internal/itip"
	"harbour/internal/visibility"
)

// InviteInput is the body of POST /api/calendar/events/{id}/invitations. Method is REQUEST (the default) or CANCEL,
// which the panel sends before it deletes an event with attendees.
type InviteInput struct {
	Account   string   `json:"account"`
	Attendees []string `json:"attendees"`
	Message   string   `json:"message"`
	Method    string   `json:"method"`
	Update    bool     `json:"update"` // a change to an event that was sent before: the guests get "Updated invitation" and a higher SEQUENCE
}

// Invite sends the invitation (or the cancellation) of an event. It answers the outbox row.
func (s *Service) Invite(ctx context.Context, p *household.Person, eventID string, in InviteInput) (OutboxView, error) {
	if s.cal == nil {
		return OutboxView{}, fmt.Errorf("the calendar is not available")
	}
	v := viewerOfPerson(p)
	obj, err := s.cal.Object(ctx, v, eventID)
	if err != nil {
		return OutboxView{}, calendar.APIError(err)
	}
	if obj.ReadOnly || obj.Level != "everything" {
		return OutboxView{}, router.NewForbiddenError("You may not change this event.", nil)
	}
	acc, err := s.inviteAccount(p, in.Account)
	if err != nil {
		return OutboxView{}, err
	}
	organizer := ical.Person{Email: acc.GetString("address"), Name: s.fromOf(acc).Name}
	master := obj.Master
	if master.Start == nil {
		return OutboxView{}, fieldErr("event", "This event has no start.")
	}
	method := strings.ToUpper(in.Method)
	if method == "" {
		method = itip.MethodRequest
	}
	if method != itip.MethodRequest && method != itip.MethodCancel {
		return OutboxView{}, fieldErr("method", "An invitation is a REQUEST or a CANCEL.")
	}

	// Who gets it: the listed addresses, else every attendee. Listed people who are not attendees yet become attendees.
	attendees := append([]ical.Person(nil), master.Attendees...)
	known := map[string]int{}
	for i, a := range attendees {
		known[strings.ToLower(a.Email)] = i
	}
	var to []ical.Person
	if len(in.Attendees) == 0 {
		to = attendees
	}
	for _, addr := range in.Attendees {
		a, err := mail.ParseAddress(strings.TrimSpace(addr))
		if err != nil {
			return OutboxView{}, fieldErr("attendees", fmt.Sprintf("%q is not an e-mail address.", addr))
		}
		if i, ok := known[strings.ToLower(a.Address)]; ok {
			to = append(to, attendees[i])
			continue
		}
		if method == itip.MethodCancel {
			continue
		}
		person := ical.Person{Email: a.Address, Name: a.Name, Partstat: "needs-action", Role: "req-participant"}
		known[strings.ToLower(a.Address)] = len(attendees)
		attendees = append(attendees, person)
		to = append(to, person)
	}
	if len(to) == 0 {
		return OutboxView{}, fieldErr("attendees", "Add someone to invite.")
	}
	resend := master.Organizer != nil && strings.EqualFold(master.Organizer.Email, organizer.Email)
	if in.Update && !resend {
		return OutboxView{}, fieldErr("update", "Only the organizer of an invitation already sent can send an update.")
	}
	if method == itip.MethodRequest {
		for i := range to { // everyone invited is waiting for an answer again
			to[i].Partstat = "needs-action"
			if j, ok := known[strings.ToLower(to[i].Email)]; ok {
				attendees[j].Partstat = "needs-action"
			}
		}
		if err := s.storeOrganizer(ctx, v, obj, organizer, attendees); err != nil {
			return OutboxView{}, err
		}
		if obj, err = s.cal.Object(ctx, v, eventID); err != nil {
			return OutboxView{}, calendar.APIError(err)
		}
		master = obj.Master
	}
	ev := master
	if resend {
		ev.Sequence++ // a change sent again is a newer version of the same invitation
		if method == itip.MethodRequest {
			// The stored text keeps the number the guests were told, so the next update goes out with a higher one.
			if err := s.cal.RaiseSequence(ctx, v, eventID, ev.Sequence); err != nil {
				return OutboxView{}, calendar.APIError(err)
			}
		}
	}
	return s.sendITIP(ctx, p, acc, itipMail{Event: ev, Organizer: organizer, To: to, Method: method, Message: in.Message, Update: in.Update && resend})
}

// itipMail is one iMIP mail to send: the event as it is sent (with the sequence to send), who it goes to and why.
type itipMail struct {
	Event     ical.Event
	Organizer ical.Person
	To        []ical.Person
	Method    string
	Message   string
	Update    bool // a REQUEST that changes an invitation already sent
}

// sendITIP builds the readable mail with its text/calendar part and puts it in the outbox of acc. Invitations go at
// once (an undo window of 10 s), as Invite always did.
func (s *Service) sendITIP(ctx context.Context, p *household.Person, acc *core.Record, m itipMail) (OutboxView, error) {
	var ics []byte
	var err error
	if m.Method == itip.MethodRequest {
		ics, err = itip.Request(m.Event, m.Organizer, m.To, calendar.ProdID)
	} else {
		ics, err = itip.Cancel(m.Event, m.Organizer, m.To, calendar.ProdID)
	}
	if err != nil {
		return OutboxView{}, fieldErr("event", err.Error())
	}
	when := whenText(m.Event, s.householdZone())
	who := firstNonEmpty(m.Organizer.Name, m.Organizer.Email)
	subject := "Invitation: " + m.Event.Summary + " (" + when + ")"
	text := firstNonEmpty(strings.TrimSpace(m.Message), fmt.Sprintf("%s invites you to %s, %s.", who, m.Event.Summary, when))
	switch {
	case m.Method == itip.MethodCancel:
		subject = "Cancelled: " + m.Event.Summary + " (" + when + ")"
		text = firstNonEmpty(strings.TrimSpace(m.Message), fmt.Sprintf("%s is cancelled: %s.", m.Event.Summary, when))
	case m.Update:
		subject = "Updated invitation: " + m.Event.Summary + " (" + when + ")"
		text = firstNonEmpty(strings.TrimSpace(m.Message), fmt.Sprintf("%s changed %s. It is now %s.", who, m.Event.Summary, when))
	}
	sp := composeSpec{From: []mail.Address{s.fromOf(acc)}, Subject: subject, Text: text, HTML: htmlFromText(text), Calendar: ics, Method: m.Method}
	for _, a := range m.To {
		sp.To = append(sp.To, mail.Address{Name: a.Name, Address: a.Email})
	}
	built, err := s.compose(sp)
	if err != nil {
		return OutboxView{}, err
	}
	res, err := s.enqueue(ctx, queueSpec{Account: acc, User: p.ID, Built: built, Subject: subject, Undo: undoWindow10})
	if err != nil {
		return OutboxView{}, err
	}
	row, err := s.app.FindRecordById("outbox", res.Outbox)
	if err != nil {
		return OutboxView{}, err
	}
	return s.viewOutbox(row), nil
}

// inviteAccount is the account an invitation goes from: the one asked for, else the caller's first own account.
func (s *Service) inviteAccount(p *household.Person, id string) (*core.Record, error) {
	if id != "" {
		acc, err := s.loadAccount(p, id)
		if err != nil {
			return nil, router.NewForbiddenError("You may not send from that account.", nil)
		}
		return acc, nil
	}
	accs, err := s.accountsOf(p)
	if err != nil || len(accs) == 0 {
		return nil, fieldErr("account", "Add a mail account to send invitations from.")
	}
	return accs[0], nil
}

// storeOrganizer writes ORGANIZER and the attendees' PARTSTAT into the stored event before the invitation leaves.
func (s *Service) storeOrganizer(ctx context.Context, v visibility.Viewer, obj *calendar.ObjectJSON, organizer ical.Person, attendees []ical.Person) error {
	m := obj.Master
	changes := map[string]ical.Change{"attendees": {From: jsonOf(m.Attendees), To: jsonOf(attendees)}}
	if m.Organizer == nil || !strings.EqualFold(m.Organizer.Email, organizer.Email) {
		changes["organizer"] = ical.Change{From: jsonOf(m.Organizer), To: jsonOf(organizer)}
	}
	if _, err := s.cal.Patch(ctx, v, obj.ID, calendar.PatchInput{Scope: "series", Changes: changes}, ""); err != nil {
		return calendar.APIError(err)
	}
	return nil
}

// whenText writes the start of an event for a subject line: "Sat 14 Nov 14:00".
func whenText(ev ical.Event, loc *time.Location) string {
	if ev.Start == nil {
		return ""
	}
	if ev.Start.Date != "" {
		if t, err := time.Parse("2006-01-02", ev.Start.Date); err == nil {
			return t.Format("Mon 2 Jan")
		}
		return ev.Start.Date
	}
	layout := "2006-01-02T15:04:05"
	val := strings.TrimSuffix(ev.Start.DateTime, "Z")
	l := loc
	if ev.Start.TZID != "" {
		if z, err := time.LoadLocation(ev.Start.TZID); err == nil {
			l = z
		}
	} else if strings.HasSuffix(ev.Start.DateTime, "Z") {
		l = time.UTC
	}
	if t, err := time.ParseInLocation(layout, val, l); err == nil {
		return t.In(loc).Format("Mon 2 Jan 15:04")
	}
	return ev.Start.DateTime
}

// InviteJSON implements calendar.Inviter: the body is InviteInput, the answer the outbox row, and a bad field is a 400
// the way the calendar answers one.
func (s *Service) InviteJSON(ctx context.Context, v visibility.Viewer, eventID string, body []byte) (any, error) {
	if v.Role != "adult" {
		return nil, router.NewForbiddenError("Only adults send invitations.", nil)
	}
	p, err := s.personOf(v.User)
	if err != nil {
		return nil, router.NewForbiddenError("Only adults send invitations.", nil)
	}
	var in InviteInput
	if len(body) > 0 {
		if err := json.Unmarshal(body, &in); err != nil {
			return nil, router.NewBadRequestError("The request body is not readable.", map[string]any{"fields": map[string]string{"body": "not JSON"}})
		}
	}
	row, err := s.Invite(ctx, p, eventID, in)
	var fe *FieldError
	if errors.As(err, &fe) {
		return nil, router.NewBadRequestError(fe.Message, map[string]any{"fields": map[string]string{fe.Field: fe.Message}})
	}
	if err != nil {
		return nil, err
	}
	return row, nil
}

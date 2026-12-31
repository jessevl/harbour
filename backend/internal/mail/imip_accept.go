// @file imip_accept.go
// @description Acting on an `invite` finding (compose.md, "Invitations", "In"): Accept, Maybe or Decline store the event in the reader's personal calendar with their PARTSTAT (Decline stores nothing) and send a REPLY from the account the invitation arrived in, through the outbox with Undo; a changed REQUEST for an event already stored patches it; a CANCEL removes the event from the calendar. Received invitations go to the personal calendar, not to Family.
// Used by: accept.go (AcceptFinding's invite case).
package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/calstore/ical"
	"harbour/internal/household"
	"harbour/internal/itip"
	"harbour/internal/visibility"
)

// answerWords maps the PARTSTAT of an answer to the subject word and the sentence of the reply.
var answerWords = map[string][2]string{
	"accepted":  {"Accepted", "has accepted"},
	"tentative": {"Maybe", "may come to"},
	"declined":  {"Declined", "has declined"},
}

// acceptInvite performs the finding's action for the person.
func (s *Service) acceptInvite(ctx context.Context, p *household.Person, rec *core.Record, in AcceptInput) (findingResult, error) {
	var pl struct {
		Invite *struct {
			Method string `json:"method"`
			UID    string `json:"uid"`
		} `json:"invite"`
	}
	_ = json.Unmarshal([]byte(rec.GetString("payload")), &pl)
	if pl.Invite == nil {
		return findingResult{}, conflict("This finding has no invitation.")
	}
	msg, err := s.app.FindRecordById("mail_messages", rec.GetString("message"))
	if err != nil {
		return findingResult{}, conflict("The message of this invitation is gone.")
	}
	acc, err := s.app.FindRecordById("mail_accounts", msg.GetString("account"))
	if err != nil {
		return findingResult{}, conflict("The account of this invitation is gone.")
	}
	raw, err := s.MessageRaw(ctx, msg)
	if err != nil {
		return findingResult{}, wrapProvider(err)
	}
	inv := s.readInvitation(raw)
	if inv == nil || inv.UID != pl.Invite.UID {
		return findingResult{}, conflict("The invitation is not in this message any more.")
	}
	v := viewerOfPerson(p)
	if inv.Method == itip.MethodCancel {
		return s.removeCancelled(ctx, v, inv)
	}
	partstat := strings.ToLower(in.Response)
	if partstat == "" {
		partstat = "accepted"
	}
	if _, ok := answerWords[partstat]; !ok {
		return findingResult{}, fieldErr("response", "Answer accepted, tentative or declined.")
	}
	me := s.invitedAs(p, acc, inv)
	res := findingResult{Kind: "invite", Objects: []resultObject{}, Answer: partstat}
	if partstat != "declined" {
		obj, err := s.storeInvitation(ctx, v, p, rec, msg, inv, me, partstat, in.Calendar)
		if err != nil {
			return res, err
		}
		res.Objects = append(res.Objects, obj)
	}
	out, err := s.sendReply(ctx, p, acc, inv, me, partstat)
	if err != nil {
		if len(res.Objects) > 0 && res.Objects[0].Created {
			_ = s.undoObjects(ctx, v, res.Objects)
		}
		return res, err
	}
	res.Outbox = out
	return res, nil
}

// invitedAs is the address the person was invited at: an attendee address that is theirs, else the account's own.
func (s *Service) invitedAs(p *household.Person, acc *core.Record, inv *itip.Invitation) ical.Person {
	mine := map[string]bool{strings.ToLower(acc.GetString("address")): true, strings.ToLower(p.Email): true}
	if accs, err := s.accountsOf(p); err == nil {
		for _, a := range accs {
			mine[strings.ToLower(a.GetString("address"))] = true
		}
	}
	for _, a := range inv.Attendees {
		if mine[strings.ToLower(a.Email)] {
			return ical.Person{Email: a.Email, Name: firstNonEmpty(a.Name, p.Name)}
		}
	}
	return ical.Person{Email: acc.GetString("address"), Name: firstNonEmpty(s.fromOf(acc).Name, p.Name)}
}

// personalCalendar is the calendar a received invitation is stored in.
func (s *Service) personalCalendar(ctx context.Context, v visibility.Viewer, want string) (string, error) {
	if want != "" {
		return want, nil
	}
	cols, err := s.cal.Collections(ctx, v)
	if err != nil {
		return "", calendar.APIError(err)
	}
	fallback := ""
	for _, c := range cols {
		if c.Kind != "calendar" || c.ReadOnly || c.Computed != "" || c.Owner != v.User || c.Family {
			continue
		}
		if c.Slug == "personal" {
			return c.ID, nil
		}
		if fallback == "" {
			fallback = c.ID
		}
	}
	if fallback == "" {
		return "", conflict("You have no calendar of your own to add this to.")
	}
	return fallback, nil
}

// storeInvitation creates the event with the organizer's UID, or patches the one stored under it.
func (s *Service) storeInvitation(ctx context.Context, v visibility.Viewer, p *household.Person, rec, msg *core.Record, inv *itip.Invitation, me ical.Person, partstat, collection string) (resultObject, error) {
	attendees := append([]ical.Person(nil), inv.Attendees...)
	found := false
	for i := range attendees {
		if strings.EqualFold(attendees[i].Email, me.Email) {
			attendees[i].Partstat, found = partstat, true
		}
	}
	if !found {
		attendees = append(attendees, ical.Person{Email: me.Email, Name: me.Name, Partstat: partstat, Role: "req-participant"})
	}
	if old := s.storedEvent(ctx, v, inv.UID, true); old != nil {
		m, scope, rid := old.Master, "series", ""
		if inv.RecurrenceID != "" && repeats(m) {
			m, scope, rid = ical.OccurrenceAt(m, old.Overrides, inv.RecurrenceID, s.householdZone()), "occurrence", inv.RecurrenceID
		}
		ev := inv.Event
		changes, revert := map[string]ical.Change{}, map[string]ical.Change{}
		diff := func(name string, from, to any) {
			if string(jsonOf(from)) != string(jsonOf(to)) {
				changes[name] = ical.Change{From: jsonOf(from), To: jsonOf(to)}
				revert[name] = ical.Change{From: jsonOf(to), To: jsonOf(from)}
			}
		}
		diff("summary", m.Summary, ev.Summary)
		diff("description", m.Description, ev.Description)
		diff("location", m.Location, ev.Location)
		diff("url", m.URL, ev.URL)
		diff("status", m.Status, ev.Status)
		diff("start", m.Start, ev.Start)
		diff("end", m.End, ev.End)
		if scope == "series" {
			diff("rrule", m.RRule, ev.RRule)
			diff("exdates", m.ExDates, ev.ExDates)
			diff("rdates", m.RDates, ev.RDates)
		}
		diff("attendees", m.Attendees, attendees)
		if len(changes) == 0 {
			return resultObject{}, conflict("This is already in your calendar.")
		}
		return s.patchObject(ctx, v, old.ID, scope, rid, changes, revert)
	}
	col, err := s.personalCalendar(ctx, v, collection)
	if err != nil {
		return resultObject{}, err
	}
	ev := inv.Event
	ev.Organizer, ev.Attendees = &ical.Person{Email: inv.Organizer.Email, Name: inv.Organizer.Name}, attendees
	ev.Reminders, ev.For, ev.Car, ev.Created, ev.LastModified, ev.Sequence = nil, nil, false, "", "", 0
	ev.Source = strings.Trim(msg.GetString("messageId"), "<>")
	out, err := s.cal.Create(ctx, v, calendar.CreateInput{Collection: col, Event: &ev, UID: inv.UID})
	if err != nil {
		return resultObject{}, calendar.APIError(err)
	}
	return resultObject{Collection: out.Object.Collection, ID: out.Object.ID, ETag: out.Object.ETag, Created: true}, nil
}

// repeats says an event is a series, so an update of one occurrence is not one of the whole event.
func repeats(ev ical.Event) bool { return ev.RRule != "" || len(ev.RDates) > 0 }

// removeCancelled takes a cancelled event, or the one occurrence of a series that was cancelled, out of the person's calendar.
func (s *Service) removeCancelled(ctx context.Context, v visibility.Viewer, inv *itip.Invitation) (findingResult, error) {
	obj := s.storedEvent(ctx, v, inv.UID, true)
	if obj == nil {
		return findingResult{}, conflict("That event is not in your calendars.")
	}
	scope, rid := "series", ""
	if inv.RecurrenceID != "" && repeats(obj.Master) {
		scope, rid = "occurrence", inv.RecurrenceID
	}
	if err := s.cal.Delete(ctx, v, obj.ID, scope, rid, obj.ETag); err != nil {
		return findingResult{}, calendar.APIError(err)
	}
	return findingResult{Kind: "invite", Objects: []resultObject{}}, nil
}

// sendReply queues the REPLY to the organizer from the account the invitation arrived in.
func (s *Service) sendReply(ctx context.Context, p *household.Person, acc *core.Record, inv *itip.Invitation, me ical.Person, partstat string) (string, error) {
	organizer := ical.Person{Email: inv.Organizer.Email, Name: inv.Organizer.Name}
	if organizer.Email == "" {
		return "", conflict("The invitation names no organizer to answer.")
	}
	ics, err := itip.Reply(inv.Event, organizer, me, partstat, calendar.ProdID)
	if err != nil {
		return "", fmt.Errorf("build the reply: %w", err)
	}
	w := answerWords[partstat]
	title := firstNonEmpty(inv.Event.Summary, "your invitation")
	text := fmt.Sprintf("%s %s %s.", firstNonEmpty(me.Name, me.Email), w[1], title)
	if partstat == "tentative" {
		text = fmt.Sprintf("%s may come to %s.", firstNonEmpty(me.Name, me.Email), title)
	}
	sp := composeSpec{
		From: []mail.Address{{Name: me.Name, Address: acc.GetString("address")}}, To: []mail.Address{{Name: organizer.Name, Address: organizer.Email}},
		Subject: w[0] + ": " + title, Text: text, HTML: htmlFromText(text), Calendar: ics, Method: itip.MethodReply,
	}
	built, err := s.compose(sp)
	if err != nil {
		return "", err
	}
	res, err := s.enqueue(ctx, queueSpec{Account: acc, User: p.ID, Built: built, Subject: sp.Subject, Undo: undoWindow10})
	if err != nil {
		return "", err
	}
	return res.Outbox, nil
}

// undoReply takes a queued reply back with its finding; a reply that has gone stays sent.
func (s *Service) undoReply(ctx context.Context, p *household.Person, outbox string) {
	if outbox == "" {
		return
	}
	_, _ = s.Undo(ctx, p, outbox) // a reply that has gone (409) stays sent
}

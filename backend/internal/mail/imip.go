// @file imip.go
// @description Invitations that arrive (compose.md, "Invitations", "In"): the text/calendar part of a message as the body answer's `calendar`, and the one automatic write of mail, an iMIP REPLY from an attendee to an event Harbour stores with the account's address as ORGANIZER, which sets that attendee's PARTSTAT through the calendar. A REPLY is only believed when its attendee is the sender, it names the same UID and its SEQUENCE is not older than the stored one.
// Used by: routes_read.go (BodyView.calendar), worker.go (the index hook), imip_accept.go.
package mail

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/calstore/ical"
	"harbour/internal/itip"
	"harbour/internal/mailsrc"
	"harbour/internal/visibility"
)

// CalendarView is the body answer's `calendar`: the method of a text/calendar part and its event.
type CalendarView struct {
	Method    string      `json:"method"`
	UID       string      `json:"uid"`
	Sequence  int         `json:"sequence"`
	Organizer PersonRef   `json:"organizer"`
	Event     ical.Event  `json:"event"`
	Attendees []PersonRef `json:"attendees"`
}

// calendarPart returns the text of the first calendar part of a message (text/calendar, or a generic part named *.ics), or nil.
func calendarPart(raw []byte) []byte {
	for _, a := range AttachmentList(raw) {
		if mailsrc.IsCalendarFile(a.Type, a.Name) {
			if p := PartOf(raw, a.Part); p != nil {
				return p.Data
			}
		}
	}
	return nil
}

// readInvitation parses the calendar part of a message; nil when it has none or cannot be read.
func (s *Service) readInvitation(raw []byte) *itip.Invitation {
	part := calendarPart(raw)
	if part == nil {
		return nil
	}
	inv, err := itip.Read(part, s.householdZone())
	if err != nil {
		return nil
	}
	return inv
}

// calendarView is the answer's `calendar` for a REQUEST, CANCEL or REPLY; the other methods stay ordinary mail.
func (s *Service) calendarView(raw []byte) *CalendarView {
	inv := s.readInvitation(raw)
	if inv == nil || (inv.Method != itip.MethodRequest && inv.Method != itip.MethodCancel && inv.Method != itip.MethodReply) {
		return nil
	}
	v := &CalendarView{Method: inv.Method, UID: inv.UID, Sequence: inv.Sequence, Organizer: PersonRef{Name: inv.Organizer.Name, Address: inv.Organizer.Email}, Event: inv.Event, Attendees: []PersonRef{}}
	v.Event.Attendees, v.Event.Organizer = nil, nil
	for _, a := range inv.Attendees {
		v.Attendees = append(v.Attendees, PersonRef{Name: a.Name, Address: a.Email})
	}
	return v
}

// eventsByUID lists the stored objects of an event UID the viewer sees: id and collection.
func (s *Service) eventsByUID(uid string) []string {
	var ids []string
	_ = s.app.DB().NewQuery("SELECT id FROM dav_objects WHERE uid = {:u} AND component = 'VEVENT' AND deletedAt = '' ORDER BY created").Bind(dbx.Params{"u": uid}).Column(&ids)
	return ids
}

// storedEvent finds the event with a UID that the viewer can read, and optionally write.
func (s *Service) storedEvent(ctx context.Context, v visibility.Viewer, uid string, needWrite bool) *calendar.ObjectJSON {
	if s.cal == nil {
		return nil
	}
	for _, id := range s.eventsByUID(uid) {
		o, err := s.cal.Object(ctx, v, id)
		if err != nil || o.Level != "everything" || (needWrite && o.ReadOnly) {
			continue
		}
		return o
	}
	return nil
}

// hooksIndexed runs after a batch of envelopes was stored: iMIP replies to the account's own invitations are applied.
func (s *Service) onIndexedIMIP(ctx context.Context, account *core.Record, ids []string) {
	for _, id := range ids {
		msg, err := s.app.FindRecordById("mail_messages", id)
		if err != nil || msg.GetString("imip") != itip.MethodReply || msg.GetBool("own") {
			continue
		}
		if err := s.applyReply(ctx, account, msg); err != nil {
			s.app.Logger().Warn("mail: could not apply an invitation reply", "message", id, "error", err)
		}
	}
}

// applyReply writes the attendee's answer into the organizer's event.
func (s *Service) applyReply(ctx context.Context, account, msg *core.Record) error {
	if s.cal == nil {
		return nil
	}
	raw, err := s.MessageRaw(ctx, msg)
	if err != nil {
		return err
	}
	inv := s.readInvitation(raw)
	if inv == nil || inv.Method != itip.MethodReply {
		return nil
	}
	v, ok := s.viewerOfAccount(account)
	if !ok {
		return nil
	}
	obj := s.storedEvent(ctx, v, inv.UID, true)
	if obj == nil {
		return nil
	}
	m := obj.Master
	if m.Organizer == nil || !strings.EqualFold(strings.TrimSpace(m.Organizer.Email), account.GetString("address")) || inv.Sequence < m.Sequence {
		return nil
	}
	sender := strings.ToLower(msg.GetString("fromAddr"))
	next := append([]ical.Person(nil), m.Attendees...)
	changed := false
	for _, ra := range inv.Attendees {
		if !strings.EqualFold(ra.Email, sender) { // an answer is only believed from the person it speaks for
			continue
		}
		for i := range next {
			if strings.EqualFold(next[i].Email, ra.Email) && next[i].Partstat != ra.Partstat && ra.Partstat != "" {
				next[i].Partstat = ra.Partstat
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	_, err = s.cal.Patch(ctx, v, obj.ID, calendar.PatchInput{Scope: "series", Changes: map[string]ical.Change{
		"attendees": {From: jsonOf(m.Attendees), To: jsonOf(next)},
	}}, "")
	if err != nil {
		return calendar.APIError(err)
	}
	return nil
}

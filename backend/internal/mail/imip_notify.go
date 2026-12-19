// @file imip_notify.go
// @description What guests are owed when an event is saved or deleted through the calendar API: a REQUEST to guests who were just added, an updated REQUEST (SEQUENCE raised) to every guest when the time, place or title changed and the client asked for it (an ordinary save never mails an update: the person is asked once, and the answer is POST invitations with update), a CANCEL to guests who were removed and to everyone when the event is deleted. Everything goes from the organizer's own mail account through the outbox. Nothing is sent for an event someone else organizes, or when the person has no mail account (the event is saved either way).
// Used by: internal/calendar (the Inviter interface, wired in internal/server).
package mail

import (
	"context"
	"sort"
	"strings"

	"harbour/internal/calendar"
	"harbour/internal/calstore/ical"
	"harbour/internal/itip"
	"harbour/internal/visibility"
)

// EventChanged implements calendar.Inviter: before is nil for a new event, after nil for a deleted one.
func (s *Service) EventChanged(ctx context.Context, v visibility.Viewer, before, after *calendar.ObjectJSON, update bool) {
	if err := s.tellGuests(ctx, v, before, after, update); err != nil {
		s.app.Logger().Warn("mail: could not tell the guests of an event", "error", err)
	}
}

func guestKey(a ical.Person) string { return strings.ToLower(strings.TrimSpace(a.Email)) }

// guestsExcept lists the guests of ev other than the organizer's own address.
func guestsExcept(ev ical.Event, own string) map[string]ical.Person {
	out := map[string]ical.Person{}
	for _, a := range ev.Attendees {
		if k := guestKey(a); k != "" && !strings.EqualFold(k, own) {
			out[k] = a
		}
	}
	return out
}

// materiallyChanged is whether a guest has to hear of the change: what they plan around.
func materiallyChanged(a, b ical.Event) bool {
	same := func(x, y *ical.DateTime) bool {
		if x == nil || y == nil {
			return x == y
		}
		return *x == *y
	}
	return a.Summary != b.Summary || a.Location != b.Location || a.RRule != b.RRule || a.AllDay != b.AllDay || !same(a.Start, b.Start) || !same(a.End, b.End)
}

func (s *Service) tellGuests(ctx context.Context, v visibility.Viewer, before, after *calendar.ObjectJSON, update bool) error {
	if v.Role != "adult" {
		return nil
	}
	cur := after
	if cur == nil {
		cur = before
	}
	p, err := s.personOf(v.User)
	if err != nil {
		return err
	}
	acc, err := s.inviteAccount(p, "")
	if err != nil {
		return err
	}
	// An event someone else organizes (an invitation the person accepted) is not theirs to send.
	for _, o := range []*calendar.ObjectJSON{before, after} {
		if o == nil || o.Master.Organizer == nil || strings.TrimSpace(o.Master.Organizer.Email) == "" {
			continue
		}
		mine := false
		if accs, err := s.accountsOf(p); err == nil {
			for _, a := range accs {
				if strings.EqualFold(a.GetString("address"), o.Master.Organizer.Email) {
					acc, mine = a, true
				}
			}
		}
		if !mine {
			return nil
		}
	}
	own := acc.GetString("address")
	organizer := ical.Person{Email: own, Name: s.fromOf(acc).Name}
	was, now := map[string]ical.Person{}, map[string]ical.Person{}
	if before != nil {
		was = guestsExcept(before.Master, own)
	}
	if after != nil {
		now = guestsExcept(after.Master, own)
	}

	// Guests who are gone (removed, or the whole event) get a CANCEL. They were only invited if an organizer was set.
	if before != nil && before.Master.Organizer != nil {
		var gone []ical.Person
		for k, a := range was {
			if _, stays := now[k]; !stays {
				gone = append(gone, a)
			}
		}
		if len(gone) > 0 {
			if _, err := s.sendITIP(ctx, p, acc, itipMail{Event: before.Master, Organizer: organizer, To: gone, Method: itip.MethodCancel}); err != nil {
				return err
			}
		}
	}
	if after == nil || len(now) == 0 {
		return nil
	}

	// New guests get the invitation; when something they plan around changed, everyone gets the update.
	changed := update && before != nil && before.Master.Organizer != nil && materiallyChanged(before.Master, after.Master)
	var to []string
	for k, a := range now {
		if _, known := was[k]; !known || changed {
			to = append(to, a.Email)
		}
	}
	if len(to) == 0 {
		return nil
	}
	sort.Strings(to)
	_, err = s.Invite(ctx, p, after.ID, InviteInput{Account: acc.Id, Attendees: to, Update: changed})
	return err
}

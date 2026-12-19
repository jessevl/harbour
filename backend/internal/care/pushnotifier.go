// @file pushnotifier.go
// @description PushNotifier: care's Notifier over push (web push to each subscription, else an e-mail notice), and Address, the address a person is mailed at: an adult's sign-in address, a contact's card address.
// Used by: internal/server (care.SetNotifier, push.Options.Address).
package care

import (
	"context"

	"harbour/internal/push"
)

// PushNotifier fills care's Notifier with push.
type PushNotifier struct{ P *push.Service }

// Notify implements Notifier. Asks are urgent.
func (n PushNotifier) Notify(ctx context.Context, userID string, c Notification) (string, error) {
	pn := push.Notification{Kind: c.Kind, Title: c.Title, Body: c.Body, URL: c.URL, Tag: c.Tag, From: c.From, Urgent: c.Kind == NoticeAsk}
	if c.Links != nil {
		pn.Links = &push.Links{Yes: c.Links.Yes, No: c.Links.No}
	}
	return n.P.Notify(ctx, userID, pn)
}

// Address is the e-mail address Harbour mails a person at: an adult's sign-in address, and for a contact of the Family
// book (who holds care and has no account) the card's preferred address, read from the card as it is now so a card
// edited or deleted since never leaves a stale address in use. A contact without an address is not mailed.
func (s *Service) Address(ctx context.Context, userID string) string {
	if rec, err := s.app.FindRecordById("users", userID); err == nil {
		return rec.Email()
	}
	if p, ok := s.contactPeople(ctx, []string{userID})[NormCardUID(userID)]; ok {
		return p.Email
	}
	return ""
}

// @file notice.go
// @description What other packages call to write mail: NewDraft prepares a mail a person reads before it goes (care's Pip-is-ill mail to a place), SendNow sends one through the outbox with no Undo window (notifications), and SendNotice is the e-mail fallback of web push: a short notice from the Home mailbox, else from the account of the person it speaks for. All go through the same sealed outbox and sender job as a person's own send.
// Used by: internal/server (the adapters for care.Drafts and push.Mailer).
package mail

import (
	"context"
	"errors"
	"fmt"
	"net/mail"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
)

// ErrNoAccount is returned when there is no mail account to write from.
var ErrNoAccount = errors.New("mail: no mail account to send from")

// DraftSpec is a prepared mail.
type DraftSpec struct {
	To      []string
	Subject string
	Body    string
}

// OutgoingSpec is a mail that goes at once.
type OutgoingSpec struct {
	To      []string
	Subject string
	Text    string
	// FromName is the display name; empty uses the account's.
	FromName string
}

func (s *Service) personOf(userID string) (*household.Person, error) {
	u, err := s.app.FindRecordById("users", userID)
	if err != nil {
		return nil, fmt.Errorf("find user %s: %w", userID, err)
	}
	return &household.Person{ID: u.Id, Name: u.GetString("name"), Role: household.Role(u.GetString("role")), Admin: u.GetBool("admin"), Email: u.GetString("email")}, nil
}

// accountFor picks the account a mail from a user is sent from: the one named (if the user may use it), else the
// user's first own account that is not in reconnect, else the Home mailbox.
func (s *Service) accountFor(userID, accountID string) (*core.Record, error) {
	if accountID != "" {
		a, err := s.app.FindRecordById("mail_accounts", accountID)
		if err != nil {
			return nil, ErrNoAccount
		}
		return a, nil
	}
	recs, err := s.app.FindRecordsByFilter("mail_accounts", "state != 'reconnect' && state != 'disconnected' && (owner = {:u} || owner = '')", "created", 0, 0, dbx.Params{"u": userID})
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	var home *core.Record
	for _, r := range recs {
		if r.GetString("owner") == userID && userID != "" {
			return r, nil
		}
		if r.GetString("owner") == "" && home == nil {
			home = r
		}
	}
	if home != nil {
		return home, nil
	}
	return nil, ErrNoAccount
}

// HasAccount says whether a user has an account to write from (their own or the Home mailbox).
func (s *Service) HasAccount(userID string) bool {
	_, err := s.accountFor(userID, "")
	return err == nil
}

// NewDraft makes a draft the person reads before it goes: in their account (the first, when accountID is empty), listed
// by GET /api/mail/drafts and appended to the provider's Drafts folder after the usual quiet time.
func (s *Service) NewDraft(ctx context.Context, userID, accountID string, d DraftSpec) (string, error) {
	p, err := s.personOf(userID)
	if err != nil {
		return "", err
	}
	if accountID == "" {
		acc, err := s.accountFor(userID, "")
		if err != nil {
			return "", err
		}
		accountID = acc.Id
	}
	draft, err := s.CreateDraft(ctx, p, NewDraftInput{Account: accountID, Kind: "new"})
	if err != nil {
		return "", err
	}
	in := DraftInput{Subject: d.Subject, Body: DraftBody{Text: d.Body + draft.Body.Text}, Version: draft.Version}
	for _, a := range d.To {
		in.To = append(in.To, Recipient{Address: a})
	}
	for _, a := range d.To { // an unreadable address is the preparer's mistake: tell it now
		if _, err := parseAddr("to", "", a); err != nil {
			_ = s.DeleteDraft(p, draft.ID)
			return "", err
		}
	}
	if _, err := s.SaveDraft(p, draft.ID, in); err != nil {
		return "", err
	}
	return draft.ID, nil
}

// SendNow sends a mail from an account through the outbox with no Undo window, and returns once it was handed to the
// provider. A failure that will be tried again is returned too, so a caller can tell the person it has not gone yet.
func (s *Service) SendNow(ctx context.Context, accountID string, m OutgoingSpec) error {
	acc, err := s.accountFor("", accountID)
	if err != nil {
		return err
	}
	return s.sendNow(ctx, acc, "", m)
}

func (s *Service) sendNow(ctx context.Context, acc *core.Record, userID string, m OutgoingSpec) error {
	if acc.GetString("state") == "reconnect" {
		return fmt.Errorf("%w: sign in to the account again", ErrNoAccount)
	}
	from := s.fromOf(acc)
	if m.FromName != "" {
		from.Name = m.FromName
	}
	sp := composeSpec{From: []mail.Address{from}, Subject: m.Subject, Text: m.Text, HTML: htmlFromText(m.Text), Extra: map[string]string{"Auto-Submitted": "auto-generated"}}
	for _, a := range m.To {
		addr, err := parseAddr("to", "", a)
		if err != nil {
			return err
		}
		sp.To = append(sp.To, addr)
	}
	if len(sp.To) == 0 {
		return fieldErr("to", "Add someone to send this to.")
	}
	built, err := s.compose(sp)
	if err != nil {
		return err
	}
	owner := userID
	if owner == "" {
		owner = acc.GetString("owner")
	}
	if owner == "" { // the Home mailbox's mail belongs to the first admin in the outbox
		admins, _ := s.app.FindRecordsByFilter("users", "admin = true", "created", 1, 0)
		if len(admins) > 0 {
			owner = admins[0].Id
		}
	}
	res, err := s.enqueue(ctx, queueSpec{Account: acc, User: owner, Built: built, Subject: m.Subject, Undo: 0, NoJob: true})
	if err != nil {
		return err
	}
	if err := s.sendOutbox(ctx, res.Outbox); err != nil {
		return err
	}
	if row, err := s.app.FindRecordById("outbox", res.Outbox); err == nil && row.GetString("state") != "waiting" {
		return fmt.Errorf("not sent yet: %s", row.GetString("error"))
	}
	return nil
}

// SendNotice is push's e-mail fallback: a short notice to an address, sent at once with no Undo. It always goes from the
// Home mailbox, so the household's notices come from one address; only a household with no usable Home mailbox falls back
// to the account of the person the notice speaks for. The outbox row belongs to that person.
func (s *Service) SendNotice(ctx context.Context, fromUser, to, subject, text string) error {
	acc, err := s.accountFor("", "")
	if err != nil {
		acc, err = s.accountFor(fromUser, "")
		if err != nil {
			return err
		}
	}
	return s.sendNow(ctx, acc, fromUser, OutgoingSpec{To: []string{to}, Subject: subject, Text: text})
}

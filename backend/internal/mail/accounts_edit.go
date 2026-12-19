// @file accounts_edit.go
// @description Listing, changing and deleting accounts: PATCH tests a new password or server before saving it, `lan` is the admin's switch, a refused account that is fixed goes back to syncing, and DELETE removes the index and cache entries but changes nothing at the provider.
// Used by: routes_accounts.go.
package mail

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/sanitize"
)

// AccountPatch is the body of PATCH /api/mail/accounts/{id}. A missing field is left alone.
type AccountPatch struct {
	Name      *string `json:"name"`
	Signature *string `json:"signature"`
	// SignatureHTML sets the rich signature; its plain text is kept in `signature` beside it.
	SignatureHTML *string `json:"signatureHtml"`
	// Aliases replaces the whole list of extra addresses.
	Aliases  *[]Alias  `json:"aliases"`
	Password *string   `json:"password"`
	IMAP     *Endpoint `json:"imap"`
	SMTP     *Endpoint `json:"smtp"`
	JMAP     *JMAP     `json:"jmap"`
	Username *string   `json:"username"`
	SentCopy *string   `json:"sentCopy"`
	LAN      *bool     `json:"lan"`
}

// Accounts lists the accounts p may use: their own, then the Home mailbox.
func (s *Service) Accounts(p *household.Person) ([]AccountView, error) {
	recs, err := s.accountsOf(p)
	if err != nil {
		return nil, err
	}
	out := make([]AccountView, 0, len(recs))
	for _, r := range recs {
		out = append(out, view(r))
	}
	return out, nil
}

// merge applies a partial endpoint over the stored one.
func merge(old *Endpoint, in *Endpoint) *Endpoint {
	if old == nil {
		return in
	}
	m := *old
	if in.Host != "" {
		m.Host = in.Host
	}
	if in.Port != 0 {
		m.Port = in.Port
	}
	if in.Security != "" {
		m.Security = in.Security
	}
	return &m
}

// PatchAccount changes an account. A new password, server, user name or JMAP address is tested first, as on create.
func (s *Service) PatchAccount(ctx context.Context, p *household.Person, id string, in AccountPatch) (AccountView, error) {
	rec, err := s.loadAccount(p, id)
	if err != nil {
		return AccountView{}, err
	}
	if in.LAN != nil {
		if err := requireAdmin(p, "allow a mail server on the local network"); err != nil {
			return AccountView{}, err
		}
	}
	if in.Name != nil && len([]rune(*in.Name)) > 100 {
		return AccountView{}, &FieldError{"name", "A name can have up to 100 letters."}
	}
	if in.Signature != nil && len([]rune(*in.Signature)) > 2000 {
		return AccountView{}, &FieldError{"signature", "A signature can have up to 2,000 letters."}
	}
	var richSig *sanitize.Rich
	if in.SignatureHTML != nil {
		rich, err := sanitize.ComposeSignature(*in.SignatureHTML)
		if err != nil {
			return AccountView{}, &FieldError{"signature", "The picture in the signature can be 200 KB, and must be a PNG, JPEG, GIF or WebP."}
		}
		if len([]rune(rich.Text)) > 2000 || len(rich.HTML) > signatureHTMLMax {
			return AccountView{}, &FieldError{"signature", "A signature can have up to 2,000 letters."}
		}
		richSig = &rich
	}
	var aliases *[]Alias
	if in.Aliases != nil {
		clean, err := cleanAliases(rec, *in.Aliases)
		if err != nil {
			return AccountView{}, err
		}
		aliases = &clean
	}
	if in.SentCopy != nil && *in.SentCopy != "append" && *in.SentCopy != "auto" {
		return AccountView{}, &FieldError{"sentCopy", "Use append or auto."}
	}
	if in.Password != nil && *in.Password == "" {
		return AccountView{}, &FieldError{"password", "Enter the account's password."}
	}

	cur := view(rec)
	next := AccountInput{Address: cur.Address, Protocol: cur.Protocol, Username: cur.Username, IMAP: cur.IMAP, SMTP: cur.SMTP, JMAP: cur.JMAP, LAN: cur.LAN}
	if in.LAN != nil {
		next.LAN = *in.LAN
	}
	connection := in.Password != nil || in.IMAP != nil || in.SMTP != nil || in.JMAP != nil || in.Username != nil
	if in.IMAP != nil {
		next.IMAP = merge(cur.IMAP, in.IMAP)
	}
	if in.SMTP != nil {
		next.SMTP = merge(cur.SMTP, in.SMTP)
	}
	if in.JMAP != nil {
		next.JMAP = in.JMAP
	}
	if in.Username != nil {
		next.Username = strings.TrimSpace(*in.Username)
		if next.Username == "" {
			next.Username = cur.Address
		}
	}
	for _, e := range []struct {
		field string
		ep    *Endpoint
		given bool
	}{{"imap", next.IMAP, in.IMAP != nil}, {"smtp", next.SMTP, in.SMTP != nil}} {
		if !e.given {
			continue
		}
		if err := normalize(e.field, e.ep); err != nil {
			return AccountView{}, err
		}
	}

	// A new host, port, security or JMAP address gets only a password typed with the request, never the stored one,
	// and a server change drops `lan` unless an admin sends it again.
	serverChanged := endpointChanged(cur.IMAP, next.IMAP, in.IMAP != nil) || endpointChanged(cur.SMTP, next.SMTP, in.SMTP != nil) ||
		(in.JMAP != nil && (cur.JMAP == nil || strings.TrimSpace(in.JMAP.URL) != cur.JMAP.URL))
	if serverChanged {
		if in.Password == nil {
			return AccountView{}, &FieldError{"password", "Enter the account's password again to change its server."}
		}
		if in.LAN == nil {
			next.LAN = false
		}
	}

	password := ""
	if in.Password != nil {
		password = *in.Password
	} else if connection {
		if password, err = s.openSecret(rec); err != nil {
			return AccountView{}, &FieldError{"password", "The stored password cannot be opened; enter it again."}
		}
	}
	if connection {
		next.Password = password
		ctx, cancel := context.WithTimeout(ctx, signInTimeout)
		defer cancel()
		if _, sErr := s.signIn(ctx, next.Protocol, toAccount(next)); sErr != nil {
			return AccountView{}, sErr
		}
	}

	if in.Name != nil {
		rec.Set("name", strings.TrimSpace(*in.Name))
	}
	if in.Signature != nil {
		rec.Set("signature", *in.Signature)
		rec.Set("signatureHtml", "") // a plain signature replaces a rich one
	}
	if richSig != nil {
		rec.Set("signature", richSig.Text)
		rec.Set("signatureHtml", richSig.HTML)
	}
	if aliases != nil {
		rec.Set("aliases", *aliases)
	}
	if in.SentCopy != nil {
		rec.Set("sentCopy", *in.SentCopy)
	}
	if in.LAN != nil || serverChanged {
		rec.Set("lan", next.LAN)
	}
	if in.Username != nil {
		rec.Set("username", next.Username)
	}
	if in.Password != nil {
		secret, err := s.seal(rec.Id, password)
		if err != nil {
			return AccountView{}, err
		}
		rec.Set("secret", secret)
	}
	if in.IMAP != nil {
		rec.Set("imapHost", next.IMAP.Host)
		rec.Set("imapPort", next.IMAP.Port)
		rec.Set("imapSecurity", next.IMAP.Security)
	}
	if in.SMTP != nil {
		rec.Set("smtpHost", next.SMTP.Host)
		rec.Set("smtpPort", next.SMTP.Port)
		rec.Set("smtpSecurity", next.SMTP.Security)
	}
	if in.JMAP != nil {
		rec.Set("jmapUrl", strings.TrimSpace(next.JMAP.URL))
	}
	// A fixed account starts again: the worker was waiting for a new password or server.
	if connection && (rec.GetString("state") == "reconnect" || rec.GetString("state") == "failing") {
		rec.Set("state", "syncing")
		rec.Set("error", "")
	}
	if err := s.app.Save(rec); err != nil {
		return AccountView{}, fmt.Errorf("save mail account: %w", err)
	}
	if s.observer != nil && (connection || in.LAN != nil || in.SentCopy != nil) {
		s.observer.AccountChanged(rec.Id)
	}
	return view(rec), nil
}

// DeleteAccount removes an account from Harbour: its index, folders, cache entries and drafts go; nothing changes at
// the provider. address must match, so a stray request cannot delete an account.
func (s *Service) DeleteAccount(p *household.Person, id, address string) error {
	rec, err := s.loadAccount(p, id)
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(address), rec.GetString("address")) {
		return &FieldError{"address", "Type the account's address to delete it."}
	}
	if s.sendingFrom(id) {
		return router.NewApiError(http.StatusConflict, "A message is being sent from this account. Try again in a moment.", nil)
	}
	if err := s.app.Delete(rec); err != nil {
		return fmt.Errorf("delete mail account %s: %w", id, err)
	}
	if s.observer != nil {
		s.observer.AccountDeleted(id)
	}
	return nil
}

// sendingFrom reports whether the outbox holds a message of the account that is being handed to the provider. The
// outbox is sealed and deleted once sent.
func (s *Service) sendingFrom(accountID string) bool {
	if _, err := s.app.FindCollectionByNameOrId("outbox"); err != nil {
		return false
	}
	var n int
	err := s.app.DB().NewQuery("SELECT COUNT(*) FROM outbox WHERE account = {:a} AND state = 'sending'").Bind(map[string]any{"a": accountID}).Row(&n)
	return err == nil && n > 0
}

// SyncAccount asks the account's worker to sync now.
func (s *Service) SyncAccount(p *household.Person, id string) error {
	rec, err := s.loadAccount(p, id)
	if err != nil {
		return err
	}
	if s.observer != nil {
		s.observer.SyncNow(rec.Id)
	}
	return nil
}

// endpointChanged says whether a server the request names differs from the stored one.
func endpointChanged(old, next *Endpoint, given bool) bool {
	if !given || next == nil {
		return false
	}
	return old == nil || !strings.EqualFold(old.Host, next.Host) || old.Port != next.Port || old.Security != next.Security
}

// DeleteAccountsOf removes every account a person owns, as DeleteAccount does, when the person leaves the household.
// It checks them all first: while a message is being sent from one, nothing is removed and the answer is 409.
func (s *Service) DeleteAccountsOf(person string) error {
	var recs []*core.Record
	if err := s.app.RecordQuery("mail_accounts").AndWhere(dbx.HashExp{"owner": person}).All(&recs); err != nil {
		return fmt.Errorf("find mail accounts of %s: %w", person, err)
	}
	for _, rec := range recs {
		if s.sendingFrom(rec.Id) {
			return router.NewApiError(http.StatusConflict, "A message is being sent from "+rec.GetString("address")+". Try again in a moment.", nil)
		}
	}
	for _, rec := range recs {
		if err := s.app.Delete(rec); err != nil {
			return fmt.Errorf("delete mail account %s: %w", rec.Id, err)
		}
		if s.observer != nil {
			s.observer.AccountDeleted(rec.Id)
		}
	}
	return nil
}

// signatureHTMLMax is the size of the `signatureHtml` field (migration 045).
const signatureHTMLMax = 400000

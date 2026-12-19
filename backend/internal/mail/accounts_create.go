// @file accounts_create.go
// @description Creating an account: filling what the request left out from discovery, validating, the sign-in test (IMAP, SMTP or JMAP), the duplicate check and the transaction that saves the account, its sealed password and its folders.
// Used by: routes_accounts.go, internal/seed.
package mail

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	netmail "net/mail"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/discover"
	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

// fill takes what the request left out from discovery.
func (s *Service) fill(ctx context.Context, in *AccountInput) (sentCopy string, err error) {
	haveIMAP := in.IMAP != nil && in.IMAP.Host != "" && in.SMTP != nil && in.SMTP.Host != ""
	haveJMAP := in.JMAP != nil && in.JMAP.URL != ""
	// Server details typed in by hand (the add form's manual step) come without a protocol: they are IMAP.
	if in.Protocol == "" && haveIMAP && !haveJMAP {
		in.Protocol = "imap"
	}
	if (in.Protocol == "imap" && haveIMAP) || (in.Protocol == "jmap" && haveJMAP) {
		return "", nil
	}
	found, err := s.deps.Discover.Discover(ctx, in.Address)
	if err != nil {
		return "", err
	}
	if in.Protocol == "" {
		in.Protocol = found.Protocol
		// Until Harbour speaks JMAP, an address that offers both is read over IMAP.
		if in.Protocol == "jmap" && s.deps.Dial.JMAP == nil && found.IMAP.Host != "" {
			in.Protocol = "imap"
		}
	}
	if in.IMAP == nil || in.IMAP.Host == "" {
		in.IMAP = fromSettings(found.IMAP)
	}
	if in.SMTP == nil || in.SMTP.Host == "" {
		in.SMTP = fromSettings(found.SMTP)
	}
	if !haveJMAP && found.JMAPURL != "" {
		in.JMAP = &JMAP{URL: found.JMAPURL}
	}
	if in.Username == "" {
		in.Username = found.Username
	}
	return found.SentCopy, nil
}

// CreateAccount adds an account for p (or the Home mailbox for an admin) after a successful sign-in test.
func (s *Service) CreateAccount(ctx context.Context, p *household.Person, in AccountInput) (AccountView, error) {
	in.Address = strings.ToLower(strings.TrimSpace(in.Address))
	if a, err := netmail.ParseAddress(in.Address); err != nil || a.Address != in.Address {
		return AccountView{}, &FieldError{"address", "Enter an e-mail address."}
	}
	if in.Password == "" {
		return AccountView{}, &FieldError{"password", "Enter the account's password."}
	}
	if in.Protocol != "" && in.Protocol != "imap" && in.Protocol != "jmap" {
		return AccountView{}, &FieldError{"protocol", "Use imap or jmap."}
	}
	if len([]rune(in.Name)) > 100 {
		return AccountView{}, &FieldError{"name", "A name can have up to 100 letters."}
	}
	if in.Home {
		if err := requireAdmin(p, "add the Home mailbox"); err != nil {
			return AccountView{}, err
		}
	}
	if in.LAN {
		if err := requireAdmin(p, "allow a mail server on the local network"); err != nil {
			return AccountView{}, err
		}
	}
	owner := p.ID
	if in.Home {
		owner = ""
	}
	if exists, err := s.addressTaken(owner, in.Address, ""); err != nil {
		return AccountView{}, err
	} else if exists {
		return AccountView{}, router.NewApiError(http.StatusConflict, "That address is already added.", nil)
	}

	ctx, cancel := context.WithTimeout(ctx, signInTimeout)
	defer cancel()
	sentCopy, err := s.fill(ctx, &in)
	if err != nil {
		return AccountView{}, discoveryError(err)
	}
	if in.Protocol == "" {
		in.Protocol = "imap"
	}
	if in.Protocol == "imap" {
		if in.IMAP == nil || in.SMTP == nil {
			return AccountView{}, &FieldError{"imap", "Enter the incoming and outgoing server."}
		}
		if err := normalize("imap", in.IMAP); err != nil {
			return AccountView{}, err
		}
		if err := normalize("smtp", in.SMTP); err != nil {
			return AccountView{}, err
		}
	} else if in.JMAP == nil || strings.TrimSpace(in.JMAP.URL) == "" {
		return AccountView{}, &FieldError{"jmap.url", "Enter the JMAP session address."}
	}
	if in.Username == "" {
		in.Username = in.Address
	}

	acc := toAccount(in)
	folders, sErr := s.signIn(ctx, in.Protocol, acc)
	if sErr != nil {
		return AccountView{}, sErr
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = p.Name
		if in.Home {
			name = "Home"
		}
	}
	rec, err := s.insert(owner, in, name, sentCopy, folders)
	if err != nil {
		return AccountView{}, err
	}
	if s.observer != nil {
		s.observer.AccountChanged(rec.Id)
	}
	return view(rec), nil
}

func toAccount(in AccountInput) mailsrc.Account {
	a := mailsrc.Account{Address: in.Address, Username: in.Username, Password: in.Password, LAN: in.LAN}
	if in.IMAP != nil {
		a.IMAP = mailsrc.Endpoint{Host: in.IMAP.Host, Port: in.IMAP.Port, Security: in.IMAP.Security}
	}
	if in.SMTP != nil {
		a.SMTP = mailsrc.Endpoint{Host: in.SMTP.Host, Port: in.SMTP.Port, Security: in.SMTP.Security}
	}
	if in.JMAP != nil {
		a.JMAPURL = strings.TrimSpace(in.JMAP.URL)
	}
	return a
}

// discoveryError maps what discovery returns to the API's errors.
func discoveryError(err error) error {
	var refused *discover.RefusedError
	switch {
	case errors.As(err, &refused):
		return router.NewApiError(http.StatusUnprocessableEntity, refused.Reason, nil)
	case errors.Is(err, discover.ErrNotFound):
		return router.NewNotFoundError("Harbour could not find this address's settings. Enter the server details.", nil)
	}
	return err
}

// signIn tests the sign-in the way the contract says and returns the folders it saw. The password is removed from
// any detail before it is returned.
func (s *Service) signIn(ctx context.Context, protocol string, acc mailsrc.Account) ([]mailsrc.Folder, *SignInError) {
	fail := func(step string, err error) *SignInError {
		detail := err.Error()
		if acc.Password != "" {
			detail = strings.ReplaceAll(detail, acc.Password, "***")
		}
		return &SignInError{Step: step, Reason: mailsrc.Reason(err), Detail: detail}
	}
	if protocol == "jmap" {
		if s.deps.Dial.JMAP == nil {
			return nil, &SignInError{Step: "jmap", Reason: "protocol", Detail: "JMAP accounts are not available in this version of Harbour."}
		}
		src, snd, err := s.deps.Dial.JMAP(ctx, acc)
		if err != nil {
			return nil, fail("jmap", err)
		}
		defer src.Close()
		defer snd.Close()
		folders, err := src.Folders(ctx)
		if err != nil {
			return nil, fail("jmap", err)
		}
		return folders, nil
	}
	if s.deps.Dial.IMAP == nil || s.deps.Dial.SMTP == nil {
		return nil, &SignInError{Step: "imap", Reason: "protocol", Detail: "Mail is not available on this server."}
	}
	src, err := s.deps.Dial.IMAP(ctx, acc)
	if err != nil {
		return nil, fail("imap", err)
	}
	defer src.Close()
	folders, err := src.Folders(ctx)
	if err != nil {
		return nil, fail("imap", err)
	}
	snd, err := s.deps.Dial.SMTP(ctx, acc)
	if err != nil {
		return nil, fail("smtp", err)
	}
	_ = snd.Close()
	return folders, nil
}

// addressTaken reports whether owner already has an account for address (other than except).
func (s *Service) addressTaken(owner, address, except string) (bool, error) {
	var n int
	err := s.app.DB().NewQuery("SELECT COUNT(*) FROM mail_accounts WHERE owner = {:o} AND address = {:a} AND id != {:x}").
		Bind(map[string]any{"o": owner, "a": address, "x": except}).Row(&n)
	if err != nil {
		return false, fmt.Errorf("check for a duplicate account: %w", err)
	}
	return n > 0, nil
}

// insert saves the account with its sealed password and folders in one transaction.
func (s *Service) insert(owner string, in AccountInput, name, sentCopy string, folders []mailsrc.Folder) (*core.Record, error) {
	col, err := s.app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		return nil, fmt.Errorf("find mail_accounts: %w", err)
	}
	rec := core.NewRecord(col)
	rec.Id = core.GenerateDefaultRandomId()
	secret, err := s.seal(rec.Id, in.Password)
	if err != nil {
		return nil, err
	}
	if sentCopy == "" {
		sentCopy = "append"
		if in.Protocol == "jmap" {
			sentCopy = "auto"
		}
	}
	rec.Set("owner", owner)
	rec.Set("address", in.Address)
	rec.Set("name", name)
	rec.Set("protocol", in.Protocol)
	rec.Set("auth", "password")
	rec.Set("username", in.Username)
	rec.Set("secret", secret)
	rec.Set("sentCopy", sentCopy)
	rec.Set("lan", in.LAN)
	rec.Set("state", "indexing")
	if in.Connector != "" {
		rec.Set("connector", in.Connector)
	}
	if in.IMAP != nil {
		rec.Set("imapHost", in.IMAP.Host)
		rec.Set("imapPort", in.IMAP.Port)
		rec.Set("imapSecurity", in.IMAP.Security)
	}
	if in.SMTP != nil {
		rec.Set("smtpHost", in.SMTP.Host)
		rec.Set("smtpPort", in.SMTP.Port)
		rec.Set("smtpSecurity", in.SMTP.Security)
	}
	if in.JMAP != nil {
		rec.Set("jmapUrl", strings.TrimSpace(in.JMAP.URL))
	}
	err = s.app.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(rec); err != nil {
			return fmt.Errorf("save mail account: %w", err)
		}
		return upsertFolders(tx, rec.Id, folders)
	})
	if err != nil {
		if ok, _ := s.addressTaken(owner, in.Address, rec.Id); ok {
			return nil, router.NewApiError(http.StatusConflict, "That address is already added.", nil)
		}
		return nil, err
	}
	return rec, nil
}

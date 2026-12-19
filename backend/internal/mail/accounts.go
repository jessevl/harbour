// @file accounts.go
// @description Accounts: the JSON shapes of docs/api/mail.md, the view of a stored account, endpoint validation, and sealing and opening the password.
// Used by: accounts_create.go, accounts_edit.go, routes_accounts.go.
//
// The sign-in test dials the real protocols through Deps.Dial: IMAP LOGIN and LIST, SMTP EHLO and AUTH without
// sending, or the JMAP session. A failure is a *SignInError (422 with step, reason and detail) and the password is
// not kept. The password is sealed with context `mail-account:<id>` and opened only to sign in.
package mail

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// Endpoint is a server in an account.
type Endpoint struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"`
}

// JMAP is the session address of a JMAP account.
type JMAP struct {
	URL string `json:"url"`
}

// Progress is how far the first index has come.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// AccountView is an account as the API shows it. The password is never part of it.
type AccountView struct {
	ID        string    `json:"id"`
	Address   string    `json:"address"`
	Name      string    `json:"name"`
	Owner     string    `json:"owner"`
	Home      bool      `json:"home"`
	Protocol  string    `json:"protocol"`
	Auth      string    `json:"auth"`
	IMAP      *Endpoint `json:"imap"`
	SMTP      *Endpoint `json:"smtp"`
	JMAP      *JMAP     `json:"jmap"`
	Username  string    `json:"username"`
	SentCopy  string    `json:"sentCopy"`
	Signature string    `json:"signature"`
	// SignatureHTML is the rich signature (the compose set's HTML, its picture a data URI); a plain one reads as paragraphs.
	SignatureHTML string `json:"signatureHtml"`
	// Aliases are the extra addresses the person added to send from (the provider's own Identities are not here: GET /api/mail/accounts/{id}/identities).
	Aliases    []Alias   `json:"aliases"`
	State      string    `json:"state"`
	Error      string    `json:"error"`
	LastSyncAt string    `json:"lastSyncAt"`
	Progress   *Progress `json:"progress"`
	LAN        bool      `json:"lan"`
}

// AccountInput is the body of POST /api/mail/accounts.
type AccountInput struct {
	Address  string    `json:"address"`
	Name     string    `json:"name"`
	Password string    `json:"password"`
	Home     bool      `json:"home"`
	Protocol string    `json:"protocol"`
	IMAP     *Endpoint `json:"imap"`
	SMTP     *Endpoint `json:"smtp"`
	JMAP     *JMAP     `json:"jmap"`
	Username string    `json:"username"`
	// LAN allows the account's hosts on the local network; admins only. A mail server at home cannot be signed in to
	// for the test without it, so it is part of the request that creates the account.
	LAN bool `json:"lan"`
	// Connector links the account to the connector that set it up (an iCloud or CalDAV sign-in with mail): it is never read from a request.
	Connector string `json:"-"`
}

// FieldError is a refusal of one field (400).
type FieldError struct{ Field, Message string }

func (f *FieldError) Error() string { return f.Field + ": " + f.Message }

// SignInError is a failed sign-in test (422).
type SignInError struct{ Step, Reason, Detail string }

func (e *SignInError) Error() string {
	return fmt.Sprintf("sign-in to %s failed (%s): %s", e.Step, e.Reason, e.Detail)
}

// signInTimeout bounds the whole sign-in test.
const signInTimeout = 25 * time.Second

func view(rec *core.Record) AccountView {
	v := AccountView{
		ID: rec.Id, Address: rec.GetString("address"), Name: rec.GetString("name"), Owner: rec.GetString("owner"), Home: isHome(rec),
		Protocol: rec.GetString("protocol"), Auth: rec.GetString("auth"), Username: rec.GetString("username"),
		SentCopy: rec.GetString("sentCopy"), Signature: rec.GetString("signature"), SignatureHTML: signatureHTML(rec), State: rec.GetString("state"),
		Error: rec.GetString("error"), LAN: rec.GetBool("lan"),
	}
	v.Aliases = aliasesOf(rec)
	if v.Aliases == nil {
		v.Aliases = []Alias{}
	}
	if t := rec.GetDateTime("lastSyncAt"); !t.IsZero() {
		v.LastSyncAt = t.Time().UTC().Format(time.RFC3339)
	}
	if h := rec.GetString("imapHost"); h != "" {
		v.IMAP = &Endpoint{Host: h, Port: rec.GetInt("imapPort"), Security: rec.GetString("imapSecurity")}
	}
	if h := rec.GetString("smtpHost"); h != "" {
		v.SMTP = &Endpoint{Host: h, Port: rec.GetInt("smtpPort"), Security: rec.GetString("smtpSecurity")}
	}
	if u := rec.GetString("jmapUrl"); u != "" {
		v.JMAP = &JMAP{URL: u}
	}
	return v
}

// Account opens an account row for a connection: the sealed password is opened here and nowhere else.
func (s *Service) Account(rec *core.Record) (mailsrc.Account, error) {
	a := mailsrc.Account{
		Address: rec.GetString("address"), Username: rec.GetString("username"), LAN: rec.GetBool("lan"),
		IMAP:    mailsrc.Endpoint{Host: rec.GetString("imapHost"), Port: rec.GetInt("imapPort"), Security: rec.GetString("imapSecurity")},
		SMTP:    mailsrc.Endpoint{Host: rec.GetString("smtpHost"), Port: rec.GetInt("smtpPort"), Security: rec.GetString("smtpSecurity")},
		JMAPURL: rec.GetString("jmapUrl"),
	}
	if a.Username == "" {
		a.Username = a.Address
	}
	if rec.GetString("auth") != "password" {
		a.Token = s.xoauth2Token(rec) // XOAUTH2 accounts get their token from the connector (xoauth2.go)
		return a, nil
	}
	pw, err := s.openSecret(rec)
	if err != nil {
		return a, err
	}
	a.Password = pw
	return a, nil
}

func sealContext(id string) string { return "mail-account:" + id }

func (s *Service) openSecret(rec *core.Record) (string, error) {
	box, err := s.box()
	if err != nil {
		return "", err
	}
	sealed, err := base64.StdEncoding.DecodeString(rec.GetString("secret"))
	if err != nil {
		return "", fmt.Errorf("mail account %s: stored secret is not readable: %w", rec.Id, err)
	}
	plain, err := box.Open(sealed, sealContext(rec.Id))
	if err != nil {
		return "", fmt.Errorf("mail account %s: open sealed password: %w", rec.Id, err)
	}
	return string(plain), nil
}

func (s *Service) seal(id, password string) (string, error) {
	box, err := s.box()
	if err != nil {
		return "", err
	}
	sealed, err := box.Seal([]byte(password), sealContext(id))
	if err != nil {
		return "", fmt.Errorf("seal password: %w", err)
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// normalize checks an endpoint and fills the port and security that follow from the other.
func normalize(field string, e *Endpoint) error {
	e.Host = strings.TrimSpace(e.Host)
	if e.Host == "" || len(e.Host) > 255 || strings.ContainsAny(e.Host, " /\\@") {
		return &FieldError{field + ".host", "Enter the server's host name."}
	}
	if e.Port < 0 || e.Port > 65535 {
		return &FieldError{field + ".port", "A port is a number from 1 to 65535."}
	}
	switch e.Security {
	case "":
		if e.Port == 993 || e.Port == 465 {
			e.Security = mailsrc.SecurityTLS
		} else {
			e.Security = mailsrc.SecuritySTARTTLS
		}
	case mailsrc.SecurityTLS, mailsrc.SecuritySTARTTLS, mailsrc.SecurityNone:
	default:
		return &FieldError{field + ".security", "Use tls, starttls or none."}
	}
	if e.Port == 0 {
		switch {
		case field == "imap" && e.Security == mailsrc.SecurityTLS:
			e.Port = 993
		case field == "imap":
			e.Port = 143
		case e.Security == mailsrc.SecurityTLS:
			e.Port = 465
		default:
			e.Port = 587
		}
	}
	return nil
}

func fromSettings(e mailsrc.Endpoint) *Endpoint {
	if e.Host == "" {
		return nil
	}
	return &Endpoint{Host: e.Host, Port: e.Port, Security: e.Security}
}

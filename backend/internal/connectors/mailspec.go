// @file mailspec.go
// @description What a finished sign-in asks of mail: the spec of the account a Microsoft connector sets up (XOAUTH2, no password), the optional interface mail's side implements, and the shared HTTP client providers use outside a connection (a sign-in flow has no connector yet).
// Used by: connectors/msgraph (the sign-in flow), internal/server (the adapter over mail.Service).
//
// connectors never imports mail and mail never imports connectors: the server wires an adapter that implements MailAccounts
// (Disconnect, in connectors.go) and MailCreator (here) over mail.Service.
package connectors

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/household"
)

// MailEndpoint is a mail server.
type MailEndpoint struct {
	Host     string
	Port     int
	Security string // tls, starttls or none
}

// MailAccountSpec describes the mail account a sign-in sets up. The account signs in with XOAUTH2 through the connector.
type MailAccountSpec struct {
	Owner, Address, Name, Connector string
	IMAP, SMTP                      MailEndpoint
	// LAN allows the hosts on the local network; only tests use it, to reach the mail fakes on loopback.
	LAN bool
	// Password is the app password of a password account (iCloud, a CalDAV server found by discover); empty for XOAUTH2.
	Password string
}

// MailCreator is the part of mail that creates the account of a connector: it signs in once with a token to prove it works
// and returns the new account's id.
type MailCreator interface {
	Create(ctx context.Context, spec MailAccountSpec) (string, error)
}

// ErrNoMail: mail is not plugged in, so a connector cannot set up its account.
var ErrNoMail = errors.New("connectors: mail is not available")

// CreateMailAccount asks mail for the account of a connector (a Microsoft sign-in with mail).
func (r *Registry) CreateMailAccount(ctx context.Context, spec MailAccountSpec) (string, error) {
	r.mu.Lock()
	m := r.mail
	r.mu.Unlock()
	c, ok := m.(MailCreator)
	if !ok {
		return "", ErrNoMail
	}
	return c.Create(ctx, spec)
}

// HTTPClient is the client a provider uses outside a connection, such as the sign-in flow before the connector exists:
// netguard's, or in fake mode the fakes' transport.
func (r *Registry) HTTPClient() *http.Client { return r.httpClient() }

// HTTPClientFor is HTTPClient for a sign-in whose tokens carry an admin's `lan` allowance (LANHosts).
func (r *Registry) HTTPClientFor(t *Tokens) *http.Client { return r.httpClientAllowing(LANHosts(t)) }

// MailRestarter is the part of mail that restarts an account's session; the adapter that implements MailCreator also
// implements it. Registry calls it when a connector's token is replaced (Reconnect) or refused (revoked), so the account's
// state follows at once instead of at its next natural sign-in.
type MailRestarter interface {
	Restart(accountID string)
}

// restartMail restarts the sessions of the mail accounts that sign in through a connector.
func (r *Registry) restartMail(connectorID string) {
	r.mu.Lock()
	m := r.mail
	r.mu.Unlock()
	mr, ok := m.(MailRestarter)
	if !ok {
		return
	}
	var ids []string
	if err := r.app.DB().NewQuery("SELECT id FROM mail_accounts WHERE connector = {:c}").Bind(dbx.Params{"c": connectorID}).Column(&ids); err != nil {
		return
	}
	for _, id := range ids {
		mr.Restart(id)
	}
}

// MailPasswordCreator is the part of mail that creates a password account for a person (iCloud's app password): the same
// sign-in test as any account. The adapter implements it beside MailCreator.
type MailPasswordCreator interface {
	CreateWithPassword(ctx context.Context, owner *household.Person, spec MailAccountSpec) (string, error)
}

// CreateMailAccountWithPassword asks mail for an account that signs in with the connector's app password, and links it to
// the connector (the adapter does it in the account's first save; the update here only covers an adapter that did not) so Disconnect ends it and the buoy follows it.
func (r *Registry) CreateMailAccountWithPassword(ctx context.Context, owner *household.Person, spec MailAccountSpec) (string, error) {
	r.mu.Lock()
	m := r.mail
	r.mu.Unlock()
	c, ok := m.(MailPasswordCreator)
	if !ok {
		return "", ErrNoMail
	}
	id, err := c.CreateWithPassword(ctx, owner, spec)
	if err != nil {
		return "", err
	}
	if _, err := r.app.DB().NewQuery("UPDATE mail_accounts SET connector = {:c} WHERE id = {:i} AND connector = ''").Bind(dbx.Params{"c": spec.Connector, "i": id}).Execute(); err != nil {
		return id, fmt.Errorf("link mail account to its connector: %w", err)
	}
	return id, nil
}

// MailPasswordSetter is the part of mail that changes the password of a password account (after it signs in with the
// new one); the adapter implements it beside MailPasswordCreator.
type MailPasswordSetter interface {
	SetPassword(ctx context.Context, owner *household.Person, accountID, password string) error
}

// SetMailPassword gives the mail account that follows a connector the connector's new password (a reconnect).
func (r *Registry) SetMailPassword(ctx context.Context, owner *household.Person, connectorID, password string) error {
	r.mu.Lock()
	m := r.mail
	r.mu.Unlock()
	s, ok := m.(MailPasswordSetter)
	if !ok {
		return ErrNoMail
	}
	id := r.mailAccountOf(connectorID)
	if id == "" {
		return nil
	}
	return s.SetPassword(ctx, owner, id, password)
}

// HasMail reports whether a mail account already follows the connector.
func (r *Registry) HasMail(connector string) bool { return r.mailAccountOf(connector) != "" }

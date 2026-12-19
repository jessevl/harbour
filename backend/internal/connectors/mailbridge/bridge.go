// @file bridge.go
// @description The bridge between connectors and mail: implements connectors.MailAccounts (Disconnect), connectors.MailCreator (the XOAUTH2 account of a Microsoft sign-in) and connectors.MailRestarter over mail.Service, so neither package imports the other.
// Used by: internal/server (wireConnectors), the Microsoft tests.
package mailbridge

import (
	"context"

	"harbour/internal/connectors"
	"harbour/internal/household"
	"harbour/internal/mail"
)

// Bridge adapts a mail.Service.
type Bridge struct{ svc *mail.Service }

// New returns the bridge for a mail service.
func New(svc *mail.Service) *Bridge { return &Bridge{svc: svc} }

var (
	_ connectors.MailAccounts  = (*Bridge)(nil)
	_ connectors.MailCreator   = (*Bridge)(nil)
	_ connectors.MailRestarter = (*Bridge)(nil)
)

// Disconnect ends the mail account of a disconnected connector.
func (b *Bridge) Disconnect(_ context.Context, accountID string) error {
	return b.svc.DisconnectAccount(accountID)
}

// Create makes the XOAUTH2 account of a connector after one sign-in test with its token.
func (b *Bridge) Create(ctx context.Context, spec connectors.MailAccountSpec) (string, error) {
	return b.svc.CreateConnectorAccount(ctx, mail.ConnectorAccount{
		Owner: spec.Owner, Address: spec.Address, Name: spec.Name, Connector: spec.Connector, LAN: spec.LAN,
		IMAP: mail.Endpoint{Host: spec.IMAP.Host, Port: spec.IMAP.Port, Security: spec.IMAP.Security},
		SMTP: mail.Endpoint{Host: spec.SMTP.Host, Port: spec.SMTP.Port, Security: spec.SMTP.Security},
	})
}

// Restart restarts an account's session after its connector's token changed or was refused.
func (b *Bridge) Restart(accountID string) { b.svc.RestartAccount(accountID) }

var _ connectors.MailPasswordSetter = (*Bridge)(nil)

// SetPassword changes the password of an account; mail signs in with it before it keeps it.
func (b *Bridge) SetPassword(ctx context.Context, owner *household.Person, accountID, password string) error {
	_, err := b.svc.PatchAccount(ctx, owner, accountID, mail.AccountPatch{Password: &password})
	return err
}

var _ connectors.MailPasswordCreator = (*Bridge)(nil)

// CreateWithPassword makes a password account (iCloud's app password) for a person; mail signs in once to prove it works.
func (b *Bridge) CreateWithPassword(ctx context.Context, owner *household.Person, spec connectors.MailAccountSpec) (string, error) {
	view, err := b.svc.CreateAccount(ctx, owner, mail.AccountInput{
		Address: spec.Address, Name: spec.Name, Password: spec.Password, Protocol: "imap", LAN: spec.LAN && owner.Admin, Connector: spec.Connector,
		IMAP: &mail.Endpoint{Host: spec.IMAP.Host, Port: spec.IMAP.Port, Security: spec.IMAP.Security},
		SMTP: &mail.Endpoint{Host: spec.SMTP.Host, Port: spec.SMTP.Port, Security: spec.SMTP.Security},
	})
	if err != nil {
		return "", err
	}
	return view.ID, nil
}

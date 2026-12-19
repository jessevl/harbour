// @file accounts_connector.go
// @description The mail account of a connector (XOAUTH2, no password): creating it after a Microsoft sign-in, with the same sign-in test as any account but with the connector's token, restarting its session when the token works again or is refused, and ending it when the connector is disconnected.
// Used by: internal/server (the adapter that implements connectors.MailAccounts and connectors.MailCreator over Service).
//
// mail never imports connectors: the account only carries the connector's id, and Account() gives it a token function that
// asks the TokenSource (xoauth2.go) before every IMAP and SMTP sign-in. Nothing secret is stored here.
package mail

import (
	"context"
	"fmt"
	"net/http"
	netmail "net/mail"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// ConnectorAccount describes the account a connector sets up.
type ConnectorAccount struct {
	Owner, Address, Name, Connector string
	IMAP, SMTP                      Endpoint
	LAN                             bool
}

// CreateConnectorAccount signs in once with the connector's token and, when that works, stores the account. It returns the
// account's id. A refused sign-in is a *SignInError, as for any account.
func (s *Service) CreateConnectorAccount(ctx context.Context, in ConnectorAccount) (string, error) {
	in.Address = strings.ToLower(strings.TrimSpace(in.Address))
	if a, err := netmail.ParseAddress(in.Address); err != nil || a.Address != in.Address {
		return "", &FieldError{"address", "Enter an e-mail address."}
	}
	if in.Connector == "" {
		return "", &FieldError{"connector", "An account that signs in with a token needs its connector."}
	}
	if exists, err := s.addressTaken(in.Owner, in.Address, ""); err != nil {
		return "", err
	} else if exists {
		return "", router.NewApiError(http.StatusConflict, "That address is already added.", nil)
	}
	if err := normalize("imap", &in.IMAP); err != nil {
		return "", err
	}
	if err := normalize("smtp", &in.SMTP); err != nil {
		return "", err
	}
	col, err := s.app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		return "", fmt.Errorf("find mail_accounts: %w", err)
	}
	rec := core.NewRecord(col)
	rec.Id = core.GenerateDefaultRandomId()
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = in.Address
	}
	for k, v := range map[string]any{
		"owner": in.Owner, "address": in.Address, "name": name, "protocol": "imap", "auth": "xoauth2", "username": in.Address, "connector": in.Connector,
		"sentCopy": "auto", "lan": in.LAN, "state": "indexing",
		"imapHost": in.IMAP.Host, "imapPort": in.IMAP.Port, "imapSecurity": in.IMAP.Security,
		"smtpHost": in.SMTP.Host, "smtpPort": in.SMTP.Port, "smtpSecurity": in.SMTP.Security,
	} {
		rec.Set(k, v)
	}
	acc, err := s.Account(rec)
	if err != nil {
		return "", err
	}
	tctx, cancel := context.WithTimeout(ctx, signInTimeout)
	defer cancel()
	folders, sErr := s.signIn(tctx, "imap", acc)
	if sErr != nil {
		return "", sErr
	}
	err = s.app.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(rec); err != nil {
			return fmt.Errorf("save mail account: %w", err)
		}
		return upsertFolders(tx, rec.Id, folders)
	})
	if err != nil {
		return "", err
	}
	if s.observer != nil {
		s.observer.AccountChanged(rec.Id)
	}
	return rec.Id, nil
}

// RestartAccount restarts an account's session: its connector's token changed (a new sign-in) or was refused.
func (s *Service) RestartAccount(id string) {
	if s.observer != nil {
		s.observer.AccountChanged(id)
	}
}

// DisconnectAccount marks an account `disconnected`: its connector is gone, the worker stops and the index stays until the
// account is deleted. Nothing changes at the provider.
func (s *Service) DisconnectAccount(id string) error {
	rec, err := s.app.FindRecordById("mail_accounts", id)
	if err != nil {
		return nil // already gone
	}
	rec.Set("state", "disconnected")
	rec.Set("error", "")
	if err := s.app.Save(rec); err != nil {
		return fmt.Errorf("disconnect mail account %s: %w", id, err)
	}
	if s.observer != nil {
		s.observer.AccountChanged(id)
	}
	return nil
}

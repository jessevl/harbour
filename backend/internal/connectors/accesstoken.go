// @file accesstoken.go
// @description Registry.AccessToken: the mail.TokenSource a Microsoft connector gives IMAP and SMTP (XOAUTH2). A provider that signs in with OAuth implements TokenProvider; the framework opens the sealed tokens, stores a refreshed set back and turns a refused refresh into the connector's `revoked` state.
// Used by: internal/mail (through mail.TokenSource, wired in internal/server).
//
// mail never imports connectors. A refused sign-in is returned as an error that wraps both ErrRevoked and
// mailsrc.ErrAuth, which is what the mail worker maps to its `reconnect` state.
package connectors

import (
	"context"
	"errors"
	"fmt"

	"harbour/internal/mailsrc"
)

// TokenProvider is implemented by providers that sign in with OAuth: it returns a valid access token for a resource
// ("graph", "outlook"), refreshing it when it expires within 2 minutes. It changes c.Tokens and calls MarkDirty when it did.
type TokenProvider interface {
	AccessToken(ctx context.Context, c *Conn, resource string) (string, error)
}

// AccessToken implements mail.TokenSource.
func (r *Registry) AccessToken(ctx context.Context, connectorID, resource string) (string, error) {
	rec, err := r.load(connectorID)
	if err != nil {
		return "", fmt.Errorf("%w: no such connector", mailsrc.ErrAuth)
	}
	if rec.GetString("state") == "revoked" {
		return "", fmt.Errorf("%w: %w", ErrRevoked, mailsrc.ErrAuth)
	}
	conn, p, err := r.openConn(rec)
	if err != nil {
		return "", err
	}
	tp, ok := p.(TokenProvider)
	if !ok {
		return "", fmt.Errorf("provider %s has no access tokens", rec.GetString("provider"))
	}
	tok, err := tp.AccessToken(ctx, conn, resource)
	r.keepTokens(rec, conn)
	if errors.Is(err, ErrRevoked) {
		r.fail(rec, err)
		return "", fmt.Errorf("%w: %w", ErrRevoked, mailsrc.ErrAuth)
	}
	if err != nil {
		return "", err
	}
	return tok, nil
}

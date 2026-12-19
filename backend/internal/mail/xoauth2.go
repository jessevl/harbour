// @file xoauth2.go
// @description The XOAUTH2 side of an account: the token function a mailsrc.Account carries for accounts with auth "xoauth2". The mechanism itself (user=<addr>^Aauth=Bearer <token>^A^A) is mailsrc/saslx.XOAuth2, used by the IMAP and SMTP adapters when Account.Token is set.
// Used by: accounts.go (Service.Account).
package mail

import (
	"context"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// OutlookResource is the resource a Microsoft connector redeems its refresh token for when mail signs in.
const OutlookResource = "outlook"

// xoauth2Token returns the account's token function. The token is asked for before each IMAP AUTHENTICATE and SMTP AUTH
// and never kept here. With no connector or no token source the sign-in is refused, which the worker shows as `reconnect`.
func (s *Service) xoauth2Token(rec *core.Record) func(ctx context.Context) (string, error) {
	connector := rec.GetString("connector")
	return func(ctx context.Context) (string, error) {
		ts := s.tokenSource()
		if connector == "" || ts == nil {
			return "", fmt.Errorf("%w: the account has no connector to sign in with", mailsrc.ErrAuth)
		}
		return ts.AccessToken(ctx, connector, OutlookResource)
	}
}

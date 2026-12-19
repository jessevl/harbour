// @file fakemail.go
// @description Mail in fake mode for accounts that sign in with a token: the in-memory dialers accept an XOAUTH2 account when its connector hands out a token (so a revoked connector refuses mail the way Microsoft would), and Mila's Outlook.com mailbox exists for it.
// Used by: mailwire.go (newMailService with HARBOUR_FAKE=1).
package server

import (
	"context"
	"fmt"
	"strings"

	"harbour/internal/connectors/fakes"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
)

// outlookBox is Mila's mailbox at the fake Outlook.com, empty.
func outlookBox(password string) *memsrc.Box { return memsrc.New(fakes.MSAddress, password) }

// tokenDialers wraps the in-memory dialers: an account with a token function signs in when the function gives a token.
func tokenDialers(boxes []*memsrc.Box) mailsrc.Dialers {
	base := memsrc.Dialers(boxes...)
	passwords := map[string]string{}
	for _, b := range boxes {
		passwords[strings.ToLower(b.Address)] = b.Password
	}
	open := func(ctx context.Context, a mailsrc.Account) (mailsrc.Account, error) {
		if a.Token == nil {
			return a, nil
		}
		if _, err := a.Token(ctx); err != nil {
			return a, fmt.Errorf("%w: %v", mailsrc.ErrAuth, err)
		}
		a.Token, a.Password = nil, passwords[strings.ToLower(a.Address)]
		return a, nil
	}
	return mailsrc.Dialers{
		IMAP: func(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
			a, err := open(ctx, a)
			if err != nil {
				return nil, err
			}
			return base.IMAP(ctx, a)
		},
		SMTP: func(ctx context.Context, a mailsrc.Account) (mailsrc.Sender, error) {
			a, err := open(ctx, a)
			if err != nil {
				return nil, err
			}
			return base.SMTP(ctx, a)
		},
	}
}

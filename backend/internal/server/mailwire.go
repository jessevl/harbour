// @file mailwire.go
// @description Wires mail into the seams other packages defined: care's prepared mails become real drafts through mail (care.Drafts), push's e-mail fallback is mail's sender (push.Mailer, from the account of the person the notice speaks for, else the Home mailbox), and the calendar's invitations route calls mail (calendar.Inviter).
// Used by: server.go (newMailService), routes.go (registerRoutes), carewire.go (the push mailer).
package server

import (
	"context"
	"errors"
	"os"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care"
	"harbour/internal/config"
	"harbour/internal/discover"
	"harbour/internal/logos"
	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/imap"
	"harbour/internal/mailsrc/jmap"
	"harbour/internal/mailsrc/smtp"
	"harbour/internal/netguard"
	"harbour/internal/push"
	"harbour/internal/seed"
)

// noticeMailer is push.Mailer over mail's SendNotice.
type noticeMailer struct{ m *mail.Service }

func (n noticeMailer) SendNotice(ctx context.Context, fromUser, to, subject, text string) error {
	err := n.m.SendNotice(ctx, fromUser, to, subject, text)
	if errors.Is(err, mail.ErrNoAccount) {
		return push.ErrNoSender
	}
	return err
}

// careDrafts is care.Drafts over mail's NewDraft: a prepared mail is a draft the person reads before it goes.
type careDrafts struct{ m *mail.Service }

func (c careDrafts) CreateDraft(ctx context.Context, owner string, d care.DraftSpec) (string, error) {
	return c.m.NewDraft(ctx, owner, "", mail.DraftSpec{To: d.To, Subject: d.Subject, Body: d.Body})
}

func (c careDrafts) HasAccount(_ context.Context, owner string) bool { return c.m.HasAccount(owner) }

// newMailService makes the mail service: with HARBOUR_FAKE=1 over the seed's in-memory mailboxes (and Mila's empty
// Outlook.com one, for the Microsoft connector) with address discovery from a table, bundled sender logos and no network; otherwise over
// the real IMAP, SMTP and JMAP adapters, which dial through netguard, with discovery over DNS and HTTP.
func newMailService(app core.App, cfg config.Config) *mail.Service {
	deps := mail.Deps{Config: mail.ConfigFromEnv(os.Getenv)}
	logoOpts := logos.Options{DataDir: app.DataDir()}
	if cfg.Fake {
		logoOpts.Lookup = logos.FakeLookup()
		password := cfg.FakePassword
		if password == "" {
			password = config.DefaultFakePassword
		}
		boxes := append(seed.MailBoxes(password), outlookBox(password))
		keepFakeBoxes(app, boxes)
		deps.Dial = tokenDialers(boxes)
		deps.Discover = seed.MailDiscover()
	} else {
		deps.Dial = mailsrc.Dialers{IMAP: imap.Dial, SMTP: smtp.Dial, JMAP: jmap.Dial}
		deps.Discover = discover.New(netguard.NewClient(netguard.Options{Timeout: 5 * time.Second}), discover.Options{})
	}
	deps.Logos = logos.New(logoOpts)
	return mail.New(app, deps)
}

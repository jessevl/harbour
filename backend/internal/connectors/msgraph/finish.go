// @file finish.go
// @description What an approved sign-in sets up: the account read from Graph's /me, the connector with its sealed tokens (or the existing one, reconnected), its mail account for XOAUTH2, the first sync, and with "Move them into Harbour" the move job.
// Used by: flow.go (runPoll).
//
// Order matters for the person watching: the connector exists before the move starts and the flow ends `done` after the
// move was queued, so the app finds `moving` on the connector the moment it sees the flow finished.
package msgraph

import (
	"context"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/connectors"
)

// outlook servers (connectors.md, mail through XOAUTH2): personal accounts send through smtp-mail, work accounts through office365.
var (
	imapHost         = connectors.MailEndpoint{Host: "outlook.office365.com", Port: 993, Security: "tls"}
	smtpPersonalHost = connectors.MailEndpoint{Host: "smtp-mail.outlook.com", Port: 587, Security: "starttls"}
	smtpWorkHost     = connectors.MailEndpoint{Host: "smtp.office365.com", Port: 587, Security: "starttls"}
)

// isPersonal tells a personal Microsoft account from a work or school one: a personal account's Graph id is 16 hex characters.
func isPersonal(id string) bool {
	if len(id) != 16 {
		return false
	}
	for _, c := range strings.ToLower(id) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (p *Provider) finish(ctx context.Context, rec *core.Record, ans oauthAnswer) error {
	pu := purposeOf(rec)
	user := rec.GetString("user")
	tokens := connectors.Tokens{Refresh: ans.RefreshToken, Extra: map[string]string{}}
	now := p.reg.Now()
	tokens.Access = map[string]connectors.Access{resGraph: {Token: ans.AccessToken, Expires: now.Add(time.Duration(ans.ExpiresIn) * time.Second)}}
	conn := &connectors.Conn{User: user, Provider: "microsoft", Tokens: &tokens, HTTP: p.reg.HTTPClient(), Now: p.reg.Now}
	var me obj
	if err := p.getJSON(ctx, conn, "/me", nil, &me); err != nil {
		p.end(rec, "failed", "profile")
		return nil
	}
	address := strings.ToLower(strings.TrimSpace(str(me["mail"])))
	if address == "" {
		address = strings.ToLower(strings.TrimSpace(str(me["userPrincipalName"])))
	}
	if address == "" {
		p.end(rec, "failed", "profile")
		return nil
	}
	personal := isPersonal(str(me["id"]))
	var parts []string
	perms := connectors.Permissions{Calendar: "none", Contacts: "none", Mail: pu.Mail}
	if pu.Calendar {
		perms.Calendar = "write"
		parts = append(parts, "calendar")
	}
	switch pu.Contacts {
	case "keep":
		perms.Contacts = "write"
	case "move":
		perms.Contacts = "read" // the move copies them once; Outlook's copy is never written to
	}
	if perms.Contacts != "none" {
		parts = append(parts, "contacts")
	}
	if pu.Mail {
		parts = append(parts, "mail")
	}
	tokens.Extra["parts"] = strings.Join(parts, ",")
	label := "Outlook.com"
	if !personal {
		label = "Microsoft 365"
	}
	c, _, err := p.reg.Create(ctx, connectors.CreateSpec{User: user, Provider: "microsoft", Account: address, Label: label, Tokens: tokens, Permissions: perms})
	if err != nil {
		p.end(rec, "failed", "error")
		return nil
	}
	flowError := ""
	if pu.Mail {
		if err := p.mailAccount(ctx, c, user, address, personal); err != nil {
			flowError = "mail"
		}
	}
	if pu.Calendar || perms.Contacts != "none" {
		_, _ = p.reg.Sync(ctx, c.Id) // the first check now, so a move has something to copy; failures are the connector's state
	}
	if pu.Contacts == "move" {
		if _, err := p.reg.StartMove(ctx, c, false, true); err != nil && !errors.Is(err, connectors.ErrMoveRunning) {
			flowError = "move"
		}
	}
	rec.Set("connector", c.Id)
	p.end(rec, "done", flowError)
	return nil
}

// mailAccount creates the XOAUTH2 mail account of a new connector. A reconnected connector keeps its account; the framework
// restarts its session.
func (p *Provider) mailAccount(ctx context.Context, c *core.Record, user, address string, personal bool) error {
	if p.hasMail(c.Id) {
		return nil
	}
	imap, smtp := imapHost, smtpWorkHost
	if personal {
		smtp = smtpPersonalHost
	}
	if p.opts.IMAP != nil {
		imap = *p.opts.IMAP
	}
	if p.opts.SMTP != nil {
		smtp = *p.opts.SMTP
	}
	_, err := p.reg.CreateMailAccount(ctx, connectors.MailAccountSpec{Owner: user, Address: address, Name: c.GetString("label"), Connector: c.Id, IMAP: imap, SMTP: smtp, LAN: p.opts.LAN})
	return err
}

func (p *Provider) hasMail(connector string) bool {
	var n int
	_ = p.app.DB().NewQuery("SELECT COUNT(*) FROM mail_accounts WHERE connector = {:c}").Bind(map[string]any{"c": connector}).Row(&n)
	return n > 0
}

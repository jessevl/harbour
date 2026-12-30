// @file mail.go
// @description The fake household's mail: in-memory mailboxes (memsrc) for Jelle, Mila and the Home mailbox, a table that discovers harbour.test addresses without the network, and the account rows of Jelle and the Home mailbox, made through the same sign-in test as a person's account.
// Used by: internal/server (Setup, with HARBOUR_FAKE=1), the findings tests (MailMessages).
//
// Mila has a mailbox but no account row, so the app can add it by hand and show the found settings and the sign-in
// result. The password of every fake mailbox is the fake household's password.
//
// The mailboxes come filled, from testdata/mail/<box>/<folder>/*.eml and a table of automated mail:
// Jelle's inbox holds the school's sports-day letter (an event, a note on what to bring and a sign-up), Mila's
// dentist mail, Wil's play date with Jelle's reply and the draft of the next one, the car pool thread of
// four messages, the study-day closure and a birthday invitation, the energy statement, two newsletters (the Rozenhoek one is HTML with three remote pictures and a tracking pixel) and eight
// more automated messages; the built-in rule puts all of these under Updates but the invoice, the library's due date and the changed password; the Home mailbox holds two threads of its own.
// All of it is invented; the sports day is in the seeded calendar already and says which letter it came from.
package seed

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/config"
	"harbour/internal/discover"
	"harbour/internal/household"
	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
)

// Mail addresses of the fake household.
const (
	JelleMail = "jelle@" + Domain
	MilaMail  = "mila@" + Domain
	HomeMail  = "home@" + Domain
)

//go:embed testdata/mail
var mailFS embed.FS

// MailFile is one seeded message and where it is delivered.
type MailFile struct {
	Box    string // the mailbox's address
	Folder string // INBOX, Sent or Drafts
	Name   string // the file's name without .eml, or the generated update's
	Raw    []byte
	Flags  mailsrc.Flags
}

// MailMessages lists the seeded messages in delivery order: by mailbox and folder, then name.
func MailMessages() []MailFile {
	boxes := map[string]string{"jelle": JelleMail, "home": HomeMail}
	folders := map[string]string{"inbox": "INBOX", "sent": "Sent", "drafts": "Drafts"}
	var out []MailFile
	_ = fs.WalkDir(mailFS, "testdata/mail", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".eml") {
			return err
		}
		parts := strings.Split(strings.TrimPrefix(p, "testdata/mail/"), "/")
		raw, rerr := mailFS.ReadFile(p)
		if rerr != nil || len(parts) != 3 {
			return rerr
		}
		fl := mailsrc.Flags{}
		switch parts[1] {
		case "sent":
			fl.Seen = true
		case "drafts":
			fl.Seen, fl.Draft = true, true
		}
		out = append(out, MailFile{Box: boxes[parts[0]], Folder: folders[parts[1]], Name: strings.TrimSuffix(path.Base(p), ".eml"), Raw: crlf(raw), Flags: fl})
		return nil
	})
	out = append(out, updates()...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Box != out[j].Box {
			return out[i].Box < out[j].Box
		}
		if out[i].Folder != out[j].Folder {
			return out[i].Folder < out[j].Folder
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func crlf(b []byte) []byte {
	b = bytes.ReplaceAll(b, []byte{13, 10}, []byte{10})
	return bytes.ReplaceAll(b, []byte{10}, []byte{13, 10})
}

// updates are eight automated messages: three of them ask something of the reader (the invoice, the due books, the changed password) and
// stay in the Inbox; the other five are the 8 of Updates with the energy statement and the two newsletters.
func updates() []MailFile {
	list := []struct{ from, name, subject, body, date string }{
		{"noreply@parcels.example", "Parcel service", "Your parcel has shipped", "Your parcel is on its way and arrives tomorrow.", "Mon, 02 Nov 2026 09:00:00 +0100"},
		{"noreply@loodgieter.example", "Mill Lane Plumbing", "Invoice 2026-1043", "Your invoice of 84,50 euro is attached to your account.", "Mon, 02 Nov 2026 11:30:00 +0100"},
		{"noreply@bibliotheek.example", "Library", "Two books are due next week", "Two of your books are due next week. Renew them online.", "Tue, 03 Nov 2026 07:10:00 +0100"},
		{"noreply@bank.example", "Bank", "Your statement for October", "Your statement for October is ready in your online bank.", "Tue, 03 Nov 2026 08:00:00 +0100"},
		{"noreply@fotograaf.example", "Photographer", "Your photo order is confirmed", "Thank you for your order. We print it this week.", "Wed, 04 Nov 2026 14:20:00 +0100"},
		{"noreply@zwembad.example", "Swimming pool", "New opening hours from December", "From December the pool opens at 07:00 on weekdays.", "Wed, 04 Nov 2026 16:45:00 +0100"},
		{"noreply@trein.example", "Rail", "Your ticket for Saturday", "Your ticket is in the app. Have a good trip.", "Thu, 05 Nov 2026 12:05:00 +0100"},
		{"noreply@account.example", "Account", "Your password was changed", "The password of your account was changed. If this was you, there is nothing to do.", "Thu, 05 Nov 2026 20:15:00 +0100"},
	}
	var out []MailFile
	for i, u := range list {
		id := fmt.Sprintf("update-%02d@seed.harbour.test", i+1)
		raw := fmt.Sprintf("From: %s <%s>\nTo: Jelle <%s>\nSubject: %s\nMessage-ID: <%s>\nDate: %s\nAuto-Submitted: auto-generated\nContent-Type: text/plain; charset=utf-8\n\n%s\n",
			u.name, u.from, JelleMail, u.subject, id, u.date, u.body)
		out = append(out, MailFile{Box: JelleMail, Folder: "INBOX", Name: fmt.Sprintf("update-%02d", i+1), Raw: crlf([]byte(raw)), Flags: mailsrc.Flags{Seen: true}})
	}
	return out
}

// MailBoxes makes the fake household's in-memory mailboxes and delivers the seeded messages.
func MailBoxes(password string) []*memsrc.Box {
	if password == "" {
		password = config.DefaultFakePassword
	}
	boxes := []*memsrc.Box{memsrc.New(JelleMail, password), memsrc.New(MilaMail, password), memsrc.New(HomeMail, password)}
	DeliverMail(boxes, MailMessages())
	return boxes
}

// DeliverMail puts messages into the boxes they are for.
func DeliverMail(boxes []*memsrc.Box, files []MailFile) {
	for _, f := range files {
		for _, b := range boxes {
			if b.Address == f.Box {
				b.Deliver(f.Folder, f.Raw, f.Flags)
			}
		}
	}
}

// FastmailDomain is the fake provider onboarding's "Something else" finds: a mail host with a CalDAV and CardDAV server
// (the in-process fake at dav.fake.harbour.test), as Fastmail has.
const FastmailDomain = "fastmail.fake." + Domain

// FakeDAVURL is where the fake provider's CalDAV and CardDAV server is.
const FakeDAVURL = "https://dav.fake.harbour.test/"

// MailDiscover knows the fake domain: its settings are plain placeholders, since nothing connects to them. The fake
// provider FastmailDomain also has a calendar and contacts server, so "Something else" can offer them.
func MailDiscover() discover.Fixed {
	return discover.Fixed{
		Domain: {
			Protocol: "imap", Source: "provider",
			IMAP: mailsrc.Endpoint{Host: "imap." + Domain, Port: 993, Security: mailsrc.SecurityTLS},
			SMTP: mailsrc.Endpoint{Host: "smtp." + Domain, Port: 465, Security: mailsrc.SecurityTLS},
		},
		FastmailDomain: {
			Protocol: "imap", Source: "provider", Provider: "fastmail",
			IMAP: mailsrc.Endpoint{Host: "imap." + FastmailDomain, Port: 993, Security: mailsrc.SecurityTLS},
			SMTP: mailsrc.Endpoint{Host: "smtp." + FastmailDomain, Port: 465, Security: mailsrc.SecurityTLS},
			DAV:  discover.DAV{CalDAV: FakeDAVURL, CardDAV: FakeDAVURL, Source: "provider"},
		},
	}
}

// RegisterMail adds the fake accounts after the household is seeded. It must be bound after RegisterHooks, so the
// household exists; it does nothing without HARBOUR_FAKE=1 and nothing for an account that already exists.
func RegisterMail(app core.App, cfg config.Config, svc *mail.Service) {
	if !cfg.Fake {
		return
	}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if err := ensureMailAccounts(se.App, cfg, svc); err != nil {
			return fmt.Errorf("seed fake mail accounts: %w", err)
		}
		return se.Next()
	})
}

func ensureMailAccounts(app core.App, cfg config.Config, svc *mail.Service) error {
	password := cfg.FakePassword
	if password == "" {
		password = config.DefaultFakePassword
	}
	jelle, err := app.FindAuthRecordByEmail("users", JelleMail)
	if err != nil {
		return nil // the household was set up by hand: no fake people, no fake accounts
	}
	p := &household.Person{ID: jelle.Id, Name: jelle.GetString("name"), Role: household.RoleAdult, Admin: jelle.GetBool("admin")}
	for _, in := range []struct {
		owner string
		in    mail.AccountInput
	}{
		{jelle.Id, mail.AccountInput{Address: JelleMail, Name: "Jelle", Password: password}},
		{"", mail.AccountInput{Address: HomeMail, Name: "Home", Password: password, Home: true}},
	} {
		if _, err := app.FindFirstRecordByFilter("mail_accounts", "owner = {:o} && address = {:a}", map[string]any{"o": in.owner, "a": in.in.Address}); err == nil {
			continue
		}
		if _, err := svc.CreateAccount(context.Background(), p, in.in); err != nil {
			return fmt.Errorf("%s: %w", in.in.Address, err)
		}
	}
	return nil
}

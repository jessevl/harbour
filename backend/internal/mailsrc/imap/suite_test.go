// @file suite_test.go
// @description Runs the shared Source suite (mailsrc/sourcetest) against the IMAP adapter over imapfake, with the SMTP adapter over smtpfake as the Sender.
package imap

import (
	"context"
	"strings"
	"testing"

	goimap "github.com/emersion/go-imap/v2"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/imap/imapfake"
	"harbour/internal/mailsrc/smtp"
	"harbour/internal/mailsrc/smtp/smtpfake"
	"harbour/internal/mailsrc/sourcetest"
)

var paths = map[string]string{"inbox": "INBOX", "sent": "Sent", "drafts": "Drafts", "archive": "Archive", "trash": "Trash", "junk": "Junk"}

type suiteBackend struct {
	t    *testing.T
	imap *imapfake.Fake
	smtp *smtpfake.Fake
}

func newSuiteBackend(t *testing.T) sourcetest.Backend {
	return &suiteBackend{t: t, imap: imapfake.New(t, "jelle", "pw"), smtp: smtpfake.New(t, "jelle", "pw")}
}

func (b *suiteBackend) Source(ctx context.Context) mailsrc.Source {
	src, err := Open(ctx, account(b.imap, mailsrc.SecurityNone), Options{TLSConfig: b.imap.TLSConfig})
	if err != nil {
		b.t.Fatal(err)
	}
	return src
}

func (b *suiteBackend) Sender(ctx context.Context) mailsrc.Sender {
	ep := mailsrc.Endpoint{Host: b.smtp.Host, Port: b.smtp.Port, Security: mailsrc.SecurityNone}
	snd, err := smtp.Open(ctx, mailsrc.Account{Address: "jelle@harbour.test", Username: "jelle", Password: "pw", SMTP: ep, LAN: true}, smtp.Options{})
	if err != nil {
		b.t.Fatal(err)
	}
	return snd
}

func toIMAP(fl mailsrc.Flags) []goimap.Flag {
	var out []goimap.Flag
	for f, on := range map[goimap.Flag]bool{goimap.FlagSeen: fl.Seen, goimap.FlagFlagged: fl.Flagged, goimap.FlagAnswered: fl.Answered, goimap.FlagDraft: fl.Draft} {
		if on {
			out = append(out, f)
		}
	}
	return out
}

func (b *suiteBackend) Deliver(role string, raw []byte, fl mailsrc.Flags) string {
	path := paths[role]
	uid := b.imap.Append(path, raw, toIMAP(fl)...)
	return ID(b.imap.UIDValidity(path), uid)
}

func (b *suiteBackend) uid(role, id string) (goimap.UID, bool) {
	uv, uid, err := ParseID(id)
	return uid, err == nil && uv == b.imap.UIDValidity(paths[role])
}

func (b *suiteBackend) Expunge(role, id string) {
	if uid, ok := b.uid(role, id); ok {
		b.imap.Expunge(paths[role], uid)
	}
}

func (b *suiteBackend) SetFlags(role, id string, fl mailsrc.Flags) {
	uid, ok := b.uid(role, id)
	if !ok {
		return
	}
	all := []goimap.Flag{goimap.FlagSeen, goimap.FlagFlagged, goimap.FlagAnswered, goimap.FlagDraft}
	want := toIMAP(fl)
	var del []goimap.Flag
	for _, f := range all {
		if !hasFlag(want, f) {
			del = append(del, f)
		}
	}
	b.imap.SetFlags(paths[role], uid, want, del)
}

func (b *suiteBackend) Flags(role, id string) (mailsrc.Flags, bool) {
	uid, ok := b.uid(role, id)
	if !ok {
		return mailsrc.Flags{}, false
	}
	got := b.imap.Flags(paths[role], uid)
	return mailsrc.Flags{Seen: hasFlag(got, goimap.FlagSeen), Flagged: hasFlag(got, goimap.FlagFlagged),
		Answered: hasFlag(got, goimap.FlagAnswered), Draft: hasFlag(got, goimap.FlagDraft)}, true
}

func (b *suiteBackend) Count(role string) int       { return b.imap.Count(paths[role]) }
func (b *suiteBackend) Invalidate(role string)      { b.imap.Recreate(paths[role]) }
func (b *suiteBackend) RefuseRecipient(addr string) { b.smtp.RefuseRcpt[strings.ToLower(addr)] = true }

func (b *suiteBackend) Sent() []sourcetest.Sent {
	var out []sourcetest.Sent
	for _, m := range b.smtp.Messages() {
		out = append(out, sourcetest.Sent{From: m.From, Rcpt: m.Rcpt, Raw: m.Data})
	}
	return out
}

func TestSourceSuite(t *testing.T) { sourcetest.Run(t, newSuiteBackend) }

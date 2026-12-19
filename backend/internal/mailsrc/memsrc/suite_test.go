// @file suite_test.go
// @description Runs the shared Source suite (mailsrc/sourcetest) against the in-memory provider.
package memsrc

import (
	"context"
	"testing"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/sourcetest"
)

var paths = map[string]string{"inbox": "INBOX", "sent": "Sent", "drafts": "Drafts", "archive": "Archive", "trash": "Trash", "junk": "Junk"}

type backend struct {
	t *testing.T
	b *Box
}

var acct = mailsrc.Account{Address: "jelle@harbour.test", Password: "pw"}

func (k *backend) Source(ctx context.Context) mailsrc.Source {
	src, err := Dialers(k.b).IMAP(ctx, acct)
	if err != nil {
		k.t.Fatal(err)
	}
	return src
}

func (k *backend) Sender(ctx context.Context) mailsrc.Sender {
	snd, err := Dialers(k.b).SMTP(ctx, acct)
	if err != nil {
		k.t.Fatal(err)
	}
	return snd
}

func (k *backend) Deliver(role string, raw []byte, fl mailsrc.Flags) string {
	return k.b.Deliver(paths[role], raw, fl)
}
func (k *backend) Expunge(role, id string)                     { k.b.Expunge(paths[role], id) }
func (k *backend) SetFlags(role, id string, fl mailsrc.Flags)  { k.b.SetFlags(paths[role], id, fl) }
func (k *backend) Flags(role, id string) (mailsrc.Flags, bool) { return k.b.Flags(paths[role], id) }
func (k *backend) Count(role string) int                       { return k.b.Count(paths[role]) }
func (k *backend) Invalidate(role string)                      { k.b.Recreate(paths[role]) }
func (k *backend) RefuseRecipient(addr string)                 { k.b.RefuseRecipient(addr) }

func (k *backend) Sent() []sourcetest.Sent {
	var out []sourcetest.Sent
	for _, o := range k.b.Outgoing() {
		out = append(out, sourcetest.Sent{From: o.From, Rcpt: o.Rcpt, Raw: o.Raw})
	}
	return out
}

func TestSourceSuite(t *testing.T) {
	sourcetest.Run(t, func(t *testing.T) sourcetest.Backend { return &backend{t: t, b: New("jelle@harbour.test", "pw")} })
}

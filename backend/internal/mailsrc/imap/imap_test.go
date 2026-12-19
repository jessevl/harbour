// @file imap_test.go
// @description Tests the IMAP adapter over the wire against imapfake: connecting (plain, STARTTLS, TLS, refusals), folders and roles, Sync from zero and incrementally, flags, expunge, a changed UIDVALIDITY, Move, Append, Delete, Search and Watch (and a watch whose connection drops ending with ErrConnect).
package imap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/imap/imapfake"
	"harbour/internal/mailsrc/saslx"
)

func rawMail(id, from, subject, body string, extra ...string) []byte {
	h := []string{
		"From: " + from, "To: jelle@harbour.test", "Subject: " + subject,
		"Message-ID: <" + id + "@example.org>", "Date: Mon, 02 Nov 2026 09:00:00 +0100",
		"MIME-Version: 1.0", "Content-Type: text/plain; charset=utf-8",
	}
	h = append(h, extra...)
	return []byte(strings.Join(h, "\r\n") + "\r\n\r\n" + body + "\r\n")
}

func account(f *imapfake.Fake, security string) mailsrc.Account {
	ep := mailsrc.Endpoint{Host: f.Host, Port: f.Port, Security: security}
	if security == mailsrc.SecurityTLS {
		ep.Port = f.TLSPort
	}
	return mailsrc.Account{Address: f.Username, Username: f.Username, Password: f.Password, IMAP: ep, LAN: true}
}

func open(t *testing.T, f *imapfake.Fake) (*Source, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	src, err := Open(ctx, account(f, mailsrc.SecurityNone), Options{TLSConfig: f.TLSConfig})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src.(*Source), ctx
}

func folder(t *testing.T, ctx context.Context, s *Source, path string) mailsrc.Folder {
	t.Helper()
	fs, err := s.Folders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("folder %s not listed in %+v", path, fs)
	return mailsrc.Folder{}
}

func TestConnectionModes(t *testing.T) {
	f := imapfake.New(t, "jelle", "pw")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, sec := range []string{mailsrc.SecurityNone, mailsrc.SecuritySTARTTLS, mailsrc.SecurityTLS} {
		src, err := Open(ctx, account(f, sec), Options{TLSConfig: f.TLSConfig})
		if err != nil {
			t.Errorf("%s: %v", sec, err)
			continue
		}
		if _, err := src.Folders(ctx); err != nil {
			t.Errorf("%s: folders: %v", sec, err)
		}
		_ = src.Close()
	}
}

func TestConnectionRefusals(t *testing.T) {
	f := imapfake.New(t, "jelle", "pw")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	bad := account(f, mailsrc.SecurityNone)
	bad.Password = "wrong"
	if _, err := Open(ctx, bad, Options{}); !errors.Is(err, mailsrc.ErrAuth) {
		t.Errorf("wrong password: %v, want ErrAuth", err)
	}
	if got := mailsrc.Reason(fmt.Errorf("x: %w", mailsrc.ErrAuth)); got != "auth" {
		t.Errorf("reason = %s", got)
	}

	// netguard: a loopback server needs the lan allowance.
	noLAN := account(f, mailsrc.SecuritySTARTTLS)
	noLAN.LAN = false
	_, err := Open(ctx, noLAN, Options{TLSConfig: f.TLSConfig})
	if !errors.Is(err, mailsrc.ErrConnect) || !strings.Contains(err.Error(), "local network") {
		t.Errorf("loopback without lan: %v, want ErrConnect naming the local network", err)
	}
	// Plain connections are for LAN servers only.
	plainPublic := account(f, mailsrc.SecurityNone)
	plainPublic.LAN = false
	if _, err := Open(ctx, plainPublic, Options{}); !errors.Is(err, mailsrc.ErrTLS) {
		t.Errorf("plain without lan: %v, want ErrTLS", err)
	}
	// An untrusted certificate is a TLS error.
	if _, err := Open(ctx, account(f, mailsrc.SecurityTLS), Options{}); !errors.Is(err, mailsrc.ErrTLS) {
		t.Errorf("untrusted certificate: %v, want ErrTLS", err)
	}
	// Nothing listens.
	dead := account(f, mailsrc.SecurityNone)
	dead.IMAP.Port = 1
	if _, err := Open(ctx, dead, Options{}); !errors.Is(err, mailsrc.ErrConnect) {
		t.Errorf("closed port: %v, want ErrConnect", err)
	}
}

func TestFoldersAndRoles(t *testing.T) {
	f := imapfake.New(t, "jelle", "pw")
	s, ctx := open(t, f)
	want := map[string]string{"INBOX": "inbox", "Sent": "sent", "Drafts": "drafts", "Archive": "archive", "Trash": "trash", "Junk": "junk"}
	got := map[string]string{}
	fs, err := s.Folders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, fo := range fs {
		got[fo.Path] = fo.Role
		if fo.UIDValidity == 0 || fo.UIDNext == 0 {
			t.Errorf("%s: no UIDVALIDITY or UIDNEXT: %+v", fo.Path, fo)
		}
	}
	for p, r := range want {
		if got[p] != r {
			t.Errorf("role of %s = %q, want %q", p, got[p], r)
		}
	}
	created, err := s.CreateFolder(ctx, "Verzonden", "")
	if err != nil || created.Role != "sent" {
		t.Errorf("create Verzonden = %+v, %v", created, err)
	}
	sub, err := s.CreateFolder(ctx, "School", "INBOX")
	if err != nil || sub.Path != "INBOX/School" || sub.Name != "School" || sub.Role != "" {
		t.Errorf("create INBOX/School = %+v, %v", sub, err)
	}
}

func TestRoleOfNamesInBothLanguages(t *testing.T) {
	cases := map[string]string{
		"INBOX": "inbox", "inbox": "inbox", "Archive": "archive", "Archief": "archive", "Sent": "sent", "Sent Items": "sent",
		"Verzonden": "sent", "Verzonden items": "sent", "Drafts": "drafts", "Concepten": "drafts", "Trash": "trash",
		"Prullenbak": "trash", "Deleted Items": "trash", "Junk": "junk", "Spam": "junk", "Ongewenst": "junk",
		"INBOX.Sent": "sent", "INBOX/Archief": "archive", "School": "", "Sent Items 2019": "",
	}
	for name, want := range cases {
		if got := RoleOf(name, nil); got != want {
			t.Errorf("RoleOf(%q) = %q, want %q", name, got, want)
		}
	}
	if got := RoleOf("Weird", []goimap.MailboxAttr{goimap.MailboxAttrTrash}); got != "trash" {
		t.Errorf("the SPECIAL-USE attribute must win: %q", got)
	}
	if got := RoleOf("Sent", []goimap.MailboxAttr{goimap.MailboxAttrArchive}); got != "archive" {
		t.Errorf("attribute over name: %q", got)
	}
}

func TestSyncFromZeroAndIncremental(t *testing.T) {
	f := imapfake.New(t, "jelle", "pw")
	s, ctx := open(t, f)
	f.Append("INBOX", rawMail("a1", "Wil <wil@example.org>", "Play date", "Saturday?"), goimap.FlagSeen)
	f.Append("INBOX", rawMail("a2", "School <info@school.example>", "Sports day", "Bring lunch",
		"References: <a1@example.org> <a0@example.org>", "In-Reply-To: <a1@example.org>", "List-Id: <news.school.example>", "Precedence: bulk"))
	f.Append("INBOX", []byte("From: x@example.org\r\nSubject: Invite\r\nMessage-ID: <a3@example.org>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\nContent-Type: text/plain\r\n\r\nhi\r\n--B\r\nContent-Type: text/calendar; method=REQUEST\r\n\r\nBEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n--B\r\nContent-Type: application/pdf; name=\"a.pdf\"\r\nContent-Disposition: attachment; filename=\"a.pdf\"\r\n\r\nxx\r\n--B--\r\n"))
	inbox := folder(t, ctx, s, "INBOX")

	ch, err := s.Sync(ctx, inbox, mailsrc.SyncState{}, time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Reset || len(ch.New) != 3 || ch.State.LastUID != 3 || ch.State.UIDValidity != inbox.UIDValidity {
		t.Fatalf("first sync = %+v", ch)
	}
	a1, a2, a3 := ch.New[0], ch.New[1], ch.New[2]
	if a1.Subject != "Play date" || a1.From.Email != "wil@example.org" || a1.From.Name != "Wil" || !a1.Flags.Seen || a1.MessageID != "<a1@example.org>" {
		t.Errorf("a1 = %+v", a1)
	}
	if a1.ID != fmt.Sprintf("%d:1", inbox.UIDValidity) || a1.Date.IsZero() || a1.Size == 0 {
		t.Errorf("a1 id/date/size = %q %v %d", a1.ID, a1.Date, a1.Size)
	}
	if a2.Flags.Seen || a2.InReplyTo != "<a1@example.org>" || len(a2.References) != 2 || a2.Headers["List-Id"] == "" || a2.Headers["Precedence"] != "bulk" {
		t.Errorf("a2 = %+v", a2)
	}
	if a3.Calendar != "REQUEST" || !a3.HasAttachments {
		t.Errorf("a3 calendar/attachments = %q %v", a3.Calendar, a3.HasAttachments)
	}

	// Nothing changed: no new and no removed messages (without CONDSTORE the current flags of recent messages come back; the caller applies them if they differ).
	state := ch.State
	state.Known = ids(ch.New)
	ch2, err := s.Sync(ctx, inbox, state, time.Time{}, 0)
	if err != nil || len(ch2.New)+len(ch2.Gone) != 0 || ch2.State.LastUID != 3 {
		t.Fatalf("idle sync = %+v, %v", ch2, err)
	}

	// A new message, a flag change and an expunge.
	f.Append("INBOX", rawMail("a4", "Koos <koos@example.org>", "Car pool", "I can drive"))
	f.SetFlags("INBOX", 2, []goimap.Flag{goimap.FlagSeen, goimap.FlagFlagged}, nil)
	f.Expunge("INBOX", 1)
	ch3, err := s.Sync(ctx, inbox, state, time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ch3.New) != 1 || ch3.New[0].Subject != "Car pool" || ch3.State.LastUID != 4 {
		t.Errorf("new = %+v (last %d)", ch3.New, ch3.State.LastUID)
	}
	if len(ch3.Gone) != 1 || ch3.Gone[0] != a1.ID {
		t.Errorf("gone = %v, want %s", ch3.Gone, a1.ID)
	}
	var seen2 *mailsrc.FlagChange
	for i := range ch3.Flags {
		if ch3.Flags[i].ID == a2.ID {
			seen2 = &ch3.Flags[i]
		}
	}
	if seen2 == nil || !seen2.Flags.Seen || !seen2.Flags.Flagged {
		t.Errorf("flag changes = %+v", ch3.Flags)
	}
}

func ids(es []mailsrc.Envelope) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.ID
	}
	return out
}

func TestUIDValidityChangeResets(t *testing.T) {
	f := imapfake.New(t, "jelle", "pw")
	s, ctx := open(t, f)
	f.Append("INBOX", rawMail("a1", "Wil <wil@example.org>", "One", "x"))
	inbox := folder(t, ctx, s, "INBOX")
	ch, err := s.Sync(ctx, inbox, mailsrc.SyncState{}, time.Time{}, 0)
	if err != nil || len(ch.New) != 1 {
		t.Fatalf("sync: %+v %v", ch, err)
	}
	f.Recreate("INBOX")
	f.Append("INBOX", rawMail("b1", "Wil <wil@example.org>", "Fresh", "x"))
	ch2, err := s.Sync(ctx, inbox, ch.State, time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !ch2.Reset || len(ch2.New) != 1 || ch2.New[0].Subject != "Fresh" || ch2.State.UIDValidity == ch.State.UIDValidity {
		t.Errorf("after UIDVALIDITY change = %+v", ch2)
	}
	// An id of the old version is refused, not applied to the new messages.
	if _, err := s.Fetch(ctx, inbox, ch.New[0].ID); err == nil {
		t.Error("a stale id was accepted")
	}
}

func hasFlag(fl []goimap.Flag, want goimap.Flag) bool {
	for _, f := range fl {
		if f == want {
			return true
		}
	}
	return false
}

func TestXOAuth2InitialResponse(t *testing.T) {
	mech, ir, err := saslx.XOAuth2("jelle@example.org", "tok").Start()
	if err != nil || mech != "XOAUTH2" || string(ir) != "user=jelle@example.org\x01auth=Bearer tok\x01\x01" {
		t.Errorf("xoauth2 = %q %q %v", mech, ir, err)
	}
}

func TestMoveMapsToTheNewUID(t *testing.T) {
	f := imapfake.New(t, "jelle", "pw")
	s, ctx := open(t, f)
	uid := f.Append("INBOX", rawMail("a1", "Wil <wil@example.org>", "Hello", "x"))
	inbox, archive := folder(t, ctx, s, "INBOX"), folder(t, ctx, s, "Archive")
	id := ID(inbox.UIDValidity, uid)
	moved, err := s.Move(ctx, inbox, []string{id}, archive)
	if err != nil || moved[id] != ID(archive.UIDValidity, 1) {
		t.Errorf("move mapped %q to %q, %v", id, moved[id], err)
	}
	appended, err := s.Append(ctx, inbox, rawMail("d1", "Jelle <jelle@harbour.test>", "Draft", "x"), mailsrc.Flags{Draft: true})
	if _, auid, perr := ParseID(appended); err != nil || perr != nil || auid == 0 {
		t.Errorf("append gave %q, %v %v", appended, err, perr)
	}
}

func TestWatchEndsWithErrConnectWhenTheConnectionDrops(t *testing.T) {
	f := imapfake.New(t, "jelle@harbour.test", "pw")
	src, ctx := open(t, f)
	before := f.Logins()
	done := make(chan error, 1)
	go func() { done <- src.Watch(ctx, mailsrc.Folder{Path: "INBOX"}, func() {}) }()
	for f.Logins() == before {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond) // let it reach IDLE
	f.DropConnections()
	select {
	case err := <-done:
		if !errors.Is(err, mailsrc.ErrConnect) {
			t.Errorf("Watch ended with %v, want ErrConnect (the worker opens it again quietly)", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Watch did not end when its connection dropped")
	}
}

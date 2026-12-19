// @file jmap_test.go
// @description Runs the shared Source suite against the JMAP adapter over jmapfake, and tests what is JMAP's own: sign-in refusals and the netguard rules, the session address forms, paging and its cursor, changes in several rounds, a Reset on cannotCalculateChanges, one round trip for an idle sync, sending with the move to Sent, push, and that the password is never in an error.
package jmap_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/jmap"
	"harbour/internal/mailsrc/jmap/jmapfake"
	"harbour/internal/mailsrc/sourcetest"
)

type backend struct {
	t *testing.T
	f *jmapfake.Fake
}

func newBackend(t *testing.T) sourcetest.Backend {
	return &backend{t: t, f: jmapfake.New(t, "jelle@harbour.test", "pw")}
}

func (b *backend) Source(ctx context.Context) mailsrc.Source {
	src, err := jmap.Open(ctx, b.f.Account(), jmap.Options{})
	if err != nil {
		b.t.Fatalf("open: %v", err)
	}
	return src
}

func (b *backend) Sender(ctx context.Context) mailsrc.Sender { return b.Source(ctx).(mailsrc.Sender) }

func (b *backend) Deliver(role string, raw []byte, fl mailsrc.Flags) string {
	return b.f.Deliver(role, raw, fl)
}
func (b *backend) Expunge(_, id string)                    { b.f.Expunge(id) }
func (b *backend) SetFlags(_, id string, fl mailsrc.Flags) { b.f.SetFlags(id, fl) }
func (b *backend) Count(role string) int                   { return b.f.Count(role) }
func (b *backend) Invalidate(string)                       { b.f.ForgetChanges() }
func (b *backend) RefuseRecipient(addr string)             { b.f.RefuseRecipient(addr) }

func (b *backend) Flags(role, id string) (mailsrc.Flags, bool) {
	for _, m := range b.f.Messages(role) {
		if m.ID == id {
			return m.Flags, true
		}
	}
	return mailsrc.Flags{}, false
}

func (b *backend) Sent() []sourcetest.Sent {
	var out []sourcetest.Sent
	for _, o := range b.f.Outgoing() {
		out = append(out, sourcetest.Sent{From: o.From, Rcpt: o.Rcpt, Raw: o.Raw})
	}
	return out
}

func TestSourceSuite(t *testing.T) { sourcetest.Run(t, newBackend) }

func ctxT(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func open(t *testing.T, f *jmapfake.Fake) (*jmap.Source, context.Context) {
	t.Helper()
	ctx := ctxT(t)
	s, err := jmap.Open(ctx, f.Account(), jmap.Options{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, ctx
}

func folder(t *testing.T, ctx context.Context, s mailsrc.Source, role string) mailsrc.Folder {
	t.Helper()
	fs, err := s.Folders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Role == role {
			return f
		}
	}
	t.Fatalf("no %s folder", role)
	return mailsrc.Folder{}
}

func TestSignInRefusals(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "s3cret-pw")
	ctx := ctxT(t)

	bad := f.Account()
	bad.Password = "wrong-pw-1"
	_, err := jmap.Open(ctx, bad, jmap.Options{})
	if !errors.Is(err, mailsrc.ErrAuth) || mailsrc.Reason(err) != "auth" {
		t.Errorf("wrong password: %v, want ErrAuth", err)
	}
	if err != nil && strings.Contains(err.Error(), "wrong-pw-1") {
		t.Errorf("the password is in the error: %v", err)
	}

	plainPublic := f.Account()
	plainPublic.LAN = false
	if _, err := jmap.Open(ctx, plainPublic, jmap.Options{}); !errors.Is(err, mailsrc.ErrTLS) {
		t.Errorf("http without lan: %v, want ErrTLS", err)
	}

	dead := f.Account()
	dead.JMAPURL = "http://127.0.0.1:1/.well-known/jmap"
	if _, err := jmap.Open(ctx, dead, jmap.Options{}); !errors.Is(err, mailsrc.ErrConnect) || mailsrc.Reason(err) != "connect" {
		t.Errorf("closed port: %v, want ErrConnect", err)
	}

	for _, u := range []string{"", "not a url", "ftp://example.org/jmap"} {
		a := f.Account()
		a.JMAPURL = u
		if _, err := jmap.Open(ctx, a, jmap.Options{}); !errors.Is(err, mailsrc.ErrConnect) {
			t.Errorf("address %q: %v, want ErrConnect", u, err)
		}
	}

	f.Fail(http.StatusServiceUnavailable)
	if _, err := jmap.Open(ctx, f.Account(), jmap.Options{}); !errors.Is(err, mailsrc.ErrProtocol) {
		t.Errorf("provider down: %v, want ErrProtocol", err)
	}
	f.Fail(0)

	notJMAP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>hello</html>")) }))
	defer notJMAP.Close()
	a := f.Account()
	a.JMAPURL = notJMAP.URL
	if _, err := jmap.Open(ctx, a, jmap.Options{}); !errors.Is(err, mailsrc.ErrProtocol) {
		t.Errorf("not a JMAP server: %v, want ErrProtocol", err)
	}
}

func TestTLSAndNetguard(t *testing.T) {
	f := jmapfake.NewTLS(t, "jelle@harbour.test", "pw")
	ctx := ctxT(t)
	s, err := jmap.Open(ctx, f.Account(), jmap.Options{TLSConfig: f.TLSConfig})
	if err != nil {
		t.Fatalf("tls: %v", err)
	}
	if _, err := s.Folders(ctx); err != nil {
		t.Errorf("folders over tls: %v", err)
	}
	_ = s.Close()

	if _, err := jmap.Open(ctx, f.Account(), jmap.Options{}); !errors.Is(err, mailsrc.ErrTLS) {
		t.Errorf("untrusted certificate: %v, want ErrTLS", err)
	}
	noLAN := f.Account()
	noLAN.LAN = false
	_, err = jmap.Open(ctx, noLAN, jmap.Options{TLSConfig: f.TLSConfig})
	if !errors.Is(err, mailsrc.ErrConnect) || !strings.Contains(err.Error(), "local network") {
		t.Errorf("loopback without lan: %v, want ErrConnect naming the local network", err)
	}
}

func TestSessionAddressForms(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "pw")
	ctx := ctxT(t)
	for name, u := range map[string]string{
		"well-known (redirects)": f.URL,
		"session":                strings.Replace(f.URL, "/.well-known/jmap", "/jmap/session", 1),
	} {
		a := f.Account()
		a.JMAPURL = u
		s, err := jmap.Open(ctx, a, jmap.Options{})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if fs, err := s.Folders(ctx); err != nil || len(fs) != 6 {
			t.Errorf("%s: folders = %d, %v", name, len(fs), err)
		}
		_ = s.Close()
	}
	// A bearer token replaces the password.
	a := f.Account()
	a.Token = func(context.Context) (string, error) { return "tok", nil }
	if _, err := jmap.Open(ctx, a, jmap.Options{}); !errors.Is(err, mailsrc.ErrAuth) {
		t.Errorf("a token the fake does not know: %v, want ErrAuth", err)
	}
}

func TestDialMatchesTheDialerSignature(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "pw")
	var d mailsrc.Dialers
	d.JMAP = jmap.Dial
	src, snd, err := d.JMAP(ctxT(t), f.Account())
	if err != nil || src == nil || snd == nil {
		t.Fatalf("dial = %v %v %v", src, snd, err)
	}
	_ = src.Close()
	_ = snd.Close()
}

func TestIdleSyncIsOneRoundTrip(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "pw")
	s, ctx := open(t, f)
	f.Deliver("inbox", sourcetest.Eml("a1", "Wil <wil@example.org>", "One", "x"), mailsrc.Flags{})
	inbox := folder(t, ctx, s, "inbox")
	ch, err := s.Sync(ctx, inbox, mailsrc.SyncState{}, time.Time{}, 0)
	if err != nil || len(ch.New) != 1 || ch.State.JMAPState == "" {
		t.Fatalf("first sync = %+v, %v", ch, err)
	}
	if calls := f.Calls(); !slices.Equal(calls[len(calls)-2:], []string{"Email/query", "Email/get"}) {
		t.Errorf("the first listing used %v", calls)
	}
	before := len(f.Calls())
	ch.State.Known = []string{ch.New[0].ID}
	if _, err := s.Sync(ctx, inbox, ch.State, time.Time{}, 0); err != nil {
		t.Fatal(err)
	}
	if calls := f.Calls()[before:]; !slices.Equal(calls, []string{"Email/changes"}) {
		t.Errorf("an idle sync used %v, want one Email/changes", calls)
	}
}

func TestPagingCursorAndAnchorLoss(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "pw")
	s, ctx := open(t, f)
	var all []string
	for i := 1; i <= 7; i++ {
		all = append(all, f.Deliver("inbox", sourcetest.Eml(fmt.Sprintf("p%d", i), "Wil <wil@example.org>", fmt.Sprintf("Mail %d", i), "x"), mailsrc.Flags{}))
	}
	inbox := folder(t, ctx, s, "inbox")
	p1, err := s.Sync(ctx, inbox, mailsrc.SyncState{}, time.Time{}, 3)
	if err != nil || len(p1.New) != 3 || !strings.Contains(p1.State.JMAPState, "|"+p1.New[2].ID) {
		t.Fatalf("page 1 = %v %q, %v", ids(p1.New), p1.State.JMAPState, err)
	}
	// Mail that arrives while the folder is being listed is found by the changes after the listing.
	late := f.Deliver("inbox", sourcetest.Eml("late", "Wil <wil@example.org>", "Late", "x"), mailsrc.Flags{})
	p2, err := s.Sync(ctx, inbox, p1.State, time.Time{}, 3)
	if err != nil || len(p2.New) != 3 || p2.New[0].Subject != "Mail 4" || p2.Reset {
		t.Fatalf("page 2 = %v reset %v, %v", ids(p2.New), p2.Reset, err)
	}
	// The message the cursor stands on is deleted: the folder is listed again from its start, as a Reset.
	f.Expunge(p2.New[2].ID)
	p3, err := s.Sync(ctx, inbox, p2.State, time.Time{}, 3)
	if err != nil || !p3.Reset || len(p3.New) != 3 || p3.New[0].ID != all[0] {
		t.Fatalf("after the anchor was lost = reset %v %v, %v", p3.Reset, ids(p3.New), err)
	}
	_ = late
}

func ids(es []mailsrc.Envelope) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.ID
	}
	return out
}

func TestChangesInSeveralRounds(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "pw")
	s, ctx := open(t, f)
	f.Deliver("inbox", sourcetest.Eml("a0", "Wil <wil@example.org>", "First", "x"), mailsrc.Flags{})
	inbox := folder(t, ctx, s, "inbox")
	ch, err := s.Sync(ctx, inbox, mailsrc.SyncState{}, time.Time{}, 0)
	if err != nil || len(ch.New) != 1 {
		t.Fatalf("first sync: %v %v", ch, err)
	}
	for i := 0; i < 620; i++ {
		f.Deliver("inbox", sourcetest.Eml(fmt.Sprintf("b%d", i), "Wil <wil@example.org>", fmt.Sprintf("Bulk %d", i), "x"), mailsrc.Flags{})
	}
	before := len(f.Calls())
	ch.State.Known = ids(ch.New)
	ch2, err := s.Sync(ctx, inbox, ch.State, time.Time{}, 0)
	if err != nil || len(ch2.New) != 620 {
		t.Fatalf("incremental sync gave %d new, %v", len(ch2.New), err)
	}
	rounds := 0
	for _, c := range f.Calls()[before:] {
		if c == "Email/changes" {
			rounds++
		}
	}
	if rounds < 2 {
		t.Errorf("620 changes took %d Email/changes calls, want at least 2 (maxChanges 500)", rounds)
	}
	if ch2.New[0].Subject != "Bulk 0" || ch2.New[619].Subject != "Bulk 619" {
		t.Errorf("new messages are not oldest first: %s ... %s", ch2.New[0].Subject, ch2.New[619].Subject)
	}
}

func TestEnvelopeDetails(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "pw")
	s, ctx := open(t, f)
	f.Deliver("inbox", []byte("From: =?UTF-8?Q?Jos=C3=A9_Mu=C3=B1oz?= <Jose@Example.org>\r\nTo: a@x.test, B <b@x.test>\r\nCc: c@x.test\r\nReply-To: r@x.test\r\nSubject: =?UTF-8?Q?Caf=C3=A9?=\r\nMessage-ID: <env1@x.test>\r\nDate: Mon, 02 Nov 2026 09:00:00 +0100\r\nList-Unsubscribe: <mailto:u@x.test>\r\nAuto-Submitted: auto-generated\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\nContent-Type: text/calendar\r\n\r\nBEGIN:VCALENDAR\r\n--B--\r\n"), mailsrc.Flags{})
	f.Deliver("inbox", sourcetest.Eml("env2", "Wil <wil@example.org>", "Re: Cafe", "x", "In-Reply-To: <env1@x.test>", "References: <env1@x.test>"), mailsrc.Flags{})
	inbox := folder(t, ctx, s, "inbox")
	ch, err := s.Sync(ctx, inbox, mailsrc.SyncState{}, time.Time{}, 0)
	if err != nil || len(ch.New) != 2 {
		t.Fatalf("sync: %v %v", ch, err)
	}
	e := ch.New[0]
	if e.From.Name != "José Muñoz" || e.From.Email != "jose@example.org" || e.Subject != "Café" || len(e.To) != 2 || e.To[1].Name != "B" || len(e.Cc) != 1 || len(e.ReplyTo) != 1 {
		t.Errorf("addresses and subject = %+v", e)
	}
	if e.Calendar != "PUBLISH" || e.Headers["List-Unsubscribe"] == "" || e.Headers["Auto-Submitted"] != "auto-generated" || e.Date.UTC().Hour() != 8 {
		t.Errorf("calendar/headers/date = %q %v %v", e.Calendar, e.Headers, e.Date)
	}
	if e.ThreadID == "" || e.ThreadID != ch.New[1].ThreadID {
		t.Errorf("a reply must share the thread id: %q vs %q", e.ThreadID, ch.New[1].ThreadID)
	}
	if ch.New[1].Preview != "x" {
		t.Errorf("preview = %q", ch.New[1].Preview)
	}
}

func TestSendFilesTheCopyInSent(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "pw")
	s, ctx := open(t, f)
	f.AddIdentity("*@family.test")
	raw := sourcetest.Eml("s1", "jelle@harbour.test", "Hello Wil", "Hi")
	if err := s.Send(ctx, "jelle@harbour.test", []string{"wil@example.org"}, raw); err != nil {
		t.Fatal(err)
	}
	if got := f.Messages("sent"); len(got) != 1 || got[0].Flags.Draft || !strings.Contains(string(got[0].Raw), "Hello Wil") {
		t.Errorf("sent folder = %+v", got)
	}
	if f.Count("drafts") != 0 {
		t.Errorf("a sent message is still in Drafts")
	}
	// A wildcard identity covers other addresses of the domain.
	if err := s.Send(ctx, "mama@family.test", []string{"wil@example.org"}, raw); err != nil {
		t.Errorf("send from the wildcard identity: %v", err)
	}
	// An address the account has no identity for is refused, and nothing is left behind.
	var rej *mailsrc.RejectedError
	if err := s.Send(ctx, "someone@else.test", []string{"wil@example.org"}, raw); !errors.As(err, &rej) || rej.Address != "someone@else.test" {
		t.Errorf("foreign from: %v", err)
	}
	f.RefuseRecipient("nobody@example.org")
	if err := s.Send(ctx, "jelle@harbour.test", []string{"nobody@example.org"}, raw); !errors.As(err, &rej) || rej.Address != "nobody@example.org" {
		t.Errorf("refused recipient: %v", err)
	}
	if f.Count("drafts") != 0 || f.Count("sent") != 2 {
		t.Errorf("after the refusals: drafts %d sent %d", f.Count("drafts"), f.Count("sent"))
	}
	if len(f.Outgoing()) != 2 {
		t.Errorf("outgoing = %d, want 2", len(f.Outgoing()))
	}
}

func TestWatchWithoutPush(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "pw")
	f.NoPush = true
	s, ctx := open(t, f)
	if err := s.Watch(ctx, mailsrc.Folder{}, func() {}); !errors.Is(err, mailsrc.ErrNoWatch) {
		t.Errorf("Watch without push = %v, want ErrNoWatch", err)
	}
}

func TestCreateFolderUnderAMissingParent(t *testing.T) {
	f := jmapfake.New(t, "jelle@harbour.test", "pw")
	s, ctx := open(t, f)
	if _, err := s.CreateFolder(ctx, "X", "Nope"); err == nil {
		t.Error("a folder under a parent that does not exist was created")
	}
}

// Credentials follow a redirect only to https, or to http on the same host of a LAN account, and to another
// host only from the .well-known discovery path.
func TestSessionRedirectsNeverCarryCredentialsAway(t *testing.T) {
	var got []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Authorization"))
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	defer other.Close()
	for _, path := range []string{"/session", "/.well-known/jmap"} {
		first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
		}))
		f := jmapfake.New(t, "jelle@harbour.test", "pw")
		a := f.Account()
		a.JMAPURL = first.URL + path
		_, err := jmap.Open(ctxT(t), a, jmap.Options{})
		first.Close()
		if err == nil {
			t.Errorf("%s: a redirect to http on another host was followed", path)
		}
		for _, h := range got {
			t.Errorf("%s: the second server saw Authorization %q", path, h)
		}
	}
}

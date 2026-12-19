// @file sourcetest.go
// @description The behaviour suite every mailsrc.Source (and Sender) must pass, run as subtests against a Backend: the IMAP adapter over imapfake, the JMAP adapter over jmapfake and the in-memory source. Folders (made, renamed, deleted), sync, changes, Reset, flags, move, append, delete, search, Watch, cancel and sending.
// Used by: internal/mailsrc/imap, internal/mailsrc/jmap and internal/mailsrc/memsrc tests (tests only).
//
// A Backend is one fresh, empty account at a provider plus the ways to change it behind the Source's back, so the
// suite never knows how a provider stores things. Folders are named by role; a provider's own path names stay in
// its own tests.
package sourcetest

import (
	"context"
	"strings"
	"testing"
	"time"

	"harbour/internal/mailsrc"
)

// Sent is a message the provider received for delivery.
type Sent struct {
	From string
	Rcpt []string
	Raw  []byte
}

// Backend is a fresh account at a provider: the usual folders (inbox, sent, drafts, archive, trash, junk) and no mail.
type Backend interface {
	// Source opens a Source signed in to the account. The Backend closes it when the test ends.
	Source(ctx context.Context) mailsrc.Source
	// Sender opens a Sender, or returns nil when the provider has no sending to test.
	Sender(ctx context.Context) mailsrc.Sender
	// Deliver adds a message to the folder with that role, as mail arriving, and returns its id as the Source reports it.
	Deliver(role string, raw []byte, flags mailsrc.Flags) string
	// Expunge removes a message from the provider.
	Expunge(role, id string)
	// SetFlags replaces a message's flags at the provider.
	SetFlags(role, id string, flags mailsrc.Flags)
	// Flags reads a message's flags at the provider (ok false when it is not in the folder).
	Flags(role, id string) (flags mailsrc.Flags, ok bool)
	// Count is the number of messages in the folder.
	Count(role string) int
	// Invalidate makes the provider forget what a client's sync state refers to (a new UIDVALIDITY, a pruned change
	// history). The folder's content afterwards is whatever the provider holds.
	Invalidate(role string)
	// Sent returns what was submitted through the Sender, and RefuseRecipient makes a recipient fail.
	Sent() []Sent
	RefuseRecipient(addr string)
}

// Run runs the suite; newBackend makes a fresh Backend for each subtest.
func Run(t *testing.T, newBackend func(t *testing.T) Backend) {
	cases := []struct {
		name string
		fn   func(*testing.T, *env)
	}{
		{"Folders", folders},
		{"RenameAndDeleteFolder", renameAndDeleteFolder},
		{"SyncFromZeroAndIncremental", syncFromZeroAndIncremental},
		{"SyncLimitAndWindow", syncLimitAndWindow},
		{"ResetWhenTheProviderForgets", resetWhenForgotten},
		{"FetchDoesNotSetSeen", fetchDoesNotSetSeen},
		{"FlagsAndMove", flagsAndMove},
		{"AppendAndDelete", appendAndDelete},
		{"MarkAllSeenAndEmpty", markAllSeenAndEmpty},
		{"Search", search},
		{"WatchWakesWithinASecond", watchWakes},
		{"ContextCancelStopsACall", contextCancel},
		{"Send", send},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			t.Cleanup(cancel)
			b := newBackend(t)
			src := b.Source(ctx)
			t.Cleanup(func() { _ = src.Close() })
			c.fn(t, &env{t: t, ctx: ctx, b: b, src: src})
		})
	}
}

type env struct {
	t   *testing.T
	ctx context.Context
	b   Backend
	src mailsrc.Source
}

// folder finds the folder with a role.
func (e *env) folder(role string) mailsrc.Folder {
	e.t.Helper()
	fs, err := e.src.Folders(e.ctx)
	if err != nil {
		e.t.Fatalf("folders: %v", err)
	}
	for _, f := range fs {
		if f.Role == role {
			return f
		}
	}
	e.t.Fatalf("no folder with role %s in %+v", role, fs)
	return mailsrc.Folder{}
}

// sync runs Sync with the caller's known ids, as the worker does.
func (e *env) sync(f mailsrc.Folder, state mailsrc.SyncState, known []string, window time.Time, limit int) mailsrc.Changes {
	e.t.Helper()
	if known != nil {
		state.Known = known
	}
	ch, err := e.src.Sync(e.ctx, f, state, window, limit)
	if err != nil {
		e.t.Fatalf("sync %s: %v", f.Path, err)
	}
	return ch
}

func ids(es []mailsrc.Envelope) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.ID
	}
	return out
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// Eml builds a plain message for the suite and for provider-specific tests.
func Eml(id, from, subject, body string, extra ...string) []byte {
	h := []string{
		"From: " + from, "To: jelle@harbour.test", "Subject: " + subject,
		"Message-ID: <" + id + "@example.org>", "Date: Mon, 02 Nov 2026 09:00:00 +0100",
		"MIME-Version: 1.0", "Content-Type: text/plain; charset=utf-8",
	}
	h = append(h, extra...)
	return []byte(strings.Join(h, "\r\n") + "\r\n\r\n" + body + "\r\n")
}

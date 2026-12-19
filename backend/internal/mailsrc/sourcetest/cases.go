// @file cases.go
// @description The cases of the Source suite, one function per behaviour: folders, sync and changes, paging and the window, Reset, fetch, flags and move, append and delete, search, Watch, cancel and send.
// Used by: sourcetest.go (Run).
package sourcetest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"harbour/internal/mailsrc"
)

func folders(t *testing.T, e *env) {
	fs, err := e.src.Folders(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]bool{}
	for _, f := range fs {
		roles[f.Role] = true
		if f.Path == "" || f.Name == "" {
			t.Errorf("folder without a path or name: %+v", f)
		}
	}
	for _, r := range []string{"inbox", "sent", "drafts", "archive", "trash", "junk"} {
		if !roles[r] {
			t.Errorf("no folder with role %s in %+v", r, fs)
		}
	}
	e.b.Deliver("inbox", Eml("f1", "Wil <wil@example.org>", "Count me", "x"), mailsrc.Flags{})
	if got := e.folder("inbox"); got.Total != 1 {
		t.Errorf("inbox total = %d, want 1", got.Total)
	}
	inbox := e.folder("inbox")
	top, err := e.src.CreateFolder(e.ctx, "Clubs", "")
	if err != nil || top.Path != "Clubs" || top.Name != "Clubs" || top.Role != "" {
		t.Errorf("create Clubs = %+v, %v", top, err)
	}
	sub, err := e.src.CreateFolder(e.ctx, "School", inbox.Path)
	if err != nil || sub.Name != "School" || sub.Role != "" || !strings.HasSuffix(sub.Path, "/School") || !strings.HasPrefix(sub.Path, inbox.Path) {
		t.Errorf("create %s/School = %+v, %v", inbox.Path, sub, err)
	}
	if _, err := e.src.CreateFolder(e.ctx, "Clubs", ""); err == nil {
		t.Error("creating a folder that exists was accepted")
	}
	var found bool
	fs, _ = e.src.Folders(e.ctx)
	for _, f := range fs {
		found = found || f.Path == sub.Path
	}
	if !found {
		t.Errorf("the created folder %s is not listed", sub.Path)
	}
}

func syncFromZeroAndIncremental(t *testing.T, e *env) {
	e.b.Deliver("inbox", Eml("a1", "Wil <wil@example.org>", "Play date", "Saturday?"), mailsrc.Flags{Seen: true})
	e.b.Deliver("inbox", Eml("a2", "School <info@school.example>", "Sports day", "Bring lunch",
		"References: <a1@example.org> <a0@example.org>", "In-Reply-To: <a1@example.org>", "List-Id: <news.school.example>", "Precedence: bulk"), mailsrc.Flags{})
	e.b.Deliver("inbox", []byte("From: x@example.org\r\nSubject: Invite\r\nMessage-ID: <a3@example.org>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\nContent-Type: text/plain\r\n\r\nhi\r\n--B\r\nContent-Type: text/calendar; method=REQUEST\r\n\r\nBEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n--B\r\nContent-Type: application/pdf; name=\"a.pdf\"\r\nContent-Disposition: attachment; filename=\"a.pdf\"\r\n\r\nxx\r\n--B--\r\n"), mailsrc.Flags{})
	inbox := e.folder("inbox")

	ch := e.sync(inbox, mailsrc.SyncState{}, nil, time.Time{}, 0)
	if ch.Reset || len(ch.New) != 3 {
		t.Fatalf("first sync = %+v", ch)
	}
	a1, a2, a3 := ch.New[0], ch.New[1], ch.New[2]
	if a1.Subject != "Play date" || a1.From.Email != "wil@example.org" || a1.From.Name != "Wil" || !a1.Flags.Seen || a1.MessageID != "<a1@example.org>" {
		t.Errorf("a1 = %+v", a1)
	}
	if a1.ID == "" || a1.Date.IsZero() || a1.Size == 0 {
		t.Errorf("a1 id/date/size = %q %v %d", a1.ID, a1.Date, a1.Size)
	}
	if a2.Flags.Seen || a2.InReplyTo != "<a1@example.org>" || len(a2.References) != 2 || a2.References[0] != "<a1@example.org>" || a2.Headers["List-Id"] == "" || a2.Headers["Precedence"] != "bulk" {
		t.Errorf("a2 = %+v", a2)
	}
	if a3.Calendar != "REQUEST" || !a3.HasAttachments {
		t.Errorf("a3 calendar/attachments = %q %v", a3.Calendar, a3.HasAttachments)
	}
	if len(a1.To) != 1 || a1.To[0].Email != "jelle@harbour.test" {
		t.Errorf("a1 to = %+v", a1.To)
	}

	// Nothing changed: nothing new and nothing gone.
	known := ids(ch.New)
	ch2 := e.sync(inbox, ch.State, known, time.Time{}, 0)
	if len(ch2.New)+len(ch2.Gone) != 0 || ch2.Reset {
		t.Fatalf("idle sync = %+v", ch2)
	}

	// A new message, a flag change and an expunge.
	e.b.Deliver("inbox", Eml("a4", "Koos <koos@example.org>", "Car pool", "I can drive"), mailsrc.Flags{})
	e.b.SetFlags("inbox", a2.ID, mailsrc.Flags{Seen: true, Flagged: true})
	e.b.Expunge("inbox", a1.ID)
	ch3 := e.sync(inbox, ch2.State, known, time.Time{}, 0)
	if len(ch3.New) != 1 || ch3.New[0].Subject != "Car pool" {
		t.Errorf("new = %+v", ids(ch3.New))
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
	// The state that came back is a place to go on from.
	known = append(known[1:], ch3.New[0].ID)
	if ch4 := e.sync(inbox, ch3.State, known, time.Time{}, 0); len(ch4.New)+len(ch4.Gone) != 0 {
		t.Errorf("sync after the changes = new %v gone %v", ids(ch4.New), ch4.Gone)
	}
}

func syncLimitAndWindow(t *testing.T, e *env) {
	for i := 1; i <= 7; i++ {
		e.b.Deliver("inbox", Eml(fmt.Sprintf("m%d", i), "Wil <wil@example.org>", fmt.Sprintf("Mail %d", i), "x"), mailsrc.Flags{})
	}
	inbox := e.folder("inbox")
	var all []string
	state := mailsrc.SyncState{}
	for round := 0; round < 10; round++ {
		ch := e.sync(inbox, state, all, time.Time{}, 3)
		if len(ch.New) > 3 {
			t.Fatalf("a page of %d with limit 3", len(ch.New))
		}
		all = append(all, ids(ch.New)...)
		state = ch.State
		if len(ch.New) == 0 {
			break
		}
	}
	seen := map[string]bool{}
	for _, id := range all {
		seen[id] = true
	}
	if len(all) != 7 || len(seen) != 7 {
		t.Fatalf("paged sync gave %d ids (%d distinct), want 7", len(all), len(seen))
	}
	// After paging, the state is a place to go on from: new mail arrives, only it is new.
	e.b.Deliver("inbox", Eml("m8", "Wil <wil@example.org>", "Mail 8", "x"), mailsrc.Flags{})
	if ch := e.sync(inbox, state, all, time.Time{}, 3); len(ch.New) != 1 || ch.New[0].Subject != "Mail 8" {
		t.Errorf("after paging: new = %v", ids(ch.New))
	}
	// A window in the future finds nothing on the first index.
	if ch := e.sync(inbox, mailsrc.SyncState{}, nil, time.Now().Add(48*time.Hour), 0); len(ch.New) != 0 {
		t.Errorf("window sync = %v", ids(ch.New))
	}
}

func resetWhenForgotten(t *testing.T, e *env) {
	e.b.Deliver("inbox", Eml("r1", "Wil <wil@example.org>", "One", "x"), mailsrc.Flags{})
	inbox := e.folder("inbox")
	ch := e.sync(inbox, mailsrc.SyncState{}, nil, time.Time{}, 0)
	if len(ch.New) != 1 {
		t.Fatalf("first sync = %+v", ch)
	}
	e.b.Invalidate("inbox")
	e.b.Deliver("inbox", Eml("r2", "Wil <wil@example.org>", "Fresh", "x"), mailsrc.Flags{})
	ch2 := e.sync(inbox, ch.State, ids(ch.New), time.Time{}, 0)
	var subjects []string
	for _, n := range ch2.New {
		subjects = append(subjects, n.Subject)
	}
	if !ch2.Reset || !has(subjects, "Fresh") {
		t.Errorf("after the provider forgot: reset %v new %v", ch2.Reset, subjects)
	}
	// The new state works.
	if ch3 := e.sync(inbox, ch2.State, ids(ch2.New), time.Time{}, 0); ch3.Reset || len(ch3.New) != 0 {
		t.Errorf("sync after the reset = %+v", ch3)
	}
}

func fetchDoesNotSetSeen(t *testing.T, e *env) {
	id := e.b.Deliver("inbox", Eml("a1", "Wil <wil@example.org>", "Hello", "Body text"), mailsrc.Flags{})
	inbox := e.folder("inbox")
	raw, err := e.src.Fetch(e.ctx, inbox, id)
	if err != nil || !strings.Contains(string(raw), "Body text") || !strings.Contains(string(raw), "Subject: Hello") {
		t.Fatalf("fetch = %q, %v", raw, err)
	}
	if fl, ok := e.b.Flags("inbox", id); !ok || fl.Seen {
		t.Errorf("Fetch changed the flags: %+v (ok %v)", fl, ok)
	}
	if _, err := e.src.Fetch(e.ctx, inbox, "999999:999"); err == nil {
		t.Error("fetching a message that is not there succeeded")
	}
}

func flagsAndMove(t *testing.T, e *env) {
	id := e.b.Deliver("inbox", Eml("a1", "Wil <wil@example.org>", "Hello", "x"), mailsrc.Flags{})
	inbox, archive := e.folder("inbox"), e.folder("archive")
	first := e.sync(inbox, mailsrc.SyncState{}, nil, time.Time{}, 0)

	if err := e.src.SetFlags(e.ctx, inbox, []string{id}, mailsrc.Flags{Seen: true, Flagged: true}, mailsrc.Flags{}); err != nil {
		t.Fatal(err)
	}
	if fl, _ := e.b.Flags("inbox", id); !fl.Seen || !fl.Flagged || fl.Draft || fl.Answered {
		t.Errorf("flags after set = %+v", fl)
	}
	if err := e.src.SetFlags(e.ctx, inbox, []string{id}, mailsrc.Flags{Answered: true}, mailsrc.Flags{Flagged: true}); err != nil {
		t.Fatal(err)
	}
	if fl, _ := e.b.Flags("inbox", id); fl.Flagged || !fl.Seen || !fl.Answered {
		t.Errorf("flags after clear = %+v", fl)
	}
	ch := e.sync(inbox, first.State, ids(first.New), time.Time{}, 0)
	var reported bool
	for _, fc := range ch.Flags {
		reported = reported || (fc.ID == id && fc.Flags.Answered && fc.Flags.Seen && !fc.Flags.Flagged)
	}
	if !reported {
		t.Errorf("the sync did not report the flags: %+v", ch.Flags)
	}

	moved, err := e.src.Move(e.ctx, inbox, []string{id}, archive)
	if err != nil {
		t.Fatal(err)
	}
	if e.b.Count("inbox") != 0 || e.b.Count("archive") != 1 {
		t.Errorf("after move: inbox %d archive %d", e.b.Count("inbox"), e.b.Count("archive"))
	}
	newID := moved[id]
	if newID == "" {
		t.Fatalf("move gave no new id: %v", moved)
	}
	if fl, ok := e.b.Flags("archive", newID); !ok || !fl.Seen || !fl.Answered {
		t.Errorf("the moved message lost its flags: %+v (ok %v)", fl, ok)
	}
	gone := e.sync(inbox, ch.State, ids(first.New), time.Time{}, 0)
	if !has(gone.Gone, id) {
		t.Errorf("the inbox did not report the moved message gone: %+v", gone)
	}
	arch := e.sync(archive, mailsrc.SyncState{}, nil, time.Time{}, 0)
	if len(arch.New) != 1 || arch.New[0].ID != newID || arch.New[0].Subject != "Hello" {
		t.Errorf("the archive lists %+v, want the moved message %s", arch.New, newID)
	}
}

func appendAndDelete(t *testing.T, e *env) {
	inbox := e.folder("inbox")
	id, err := e.src.Append(e.ctx, inbox, Eml("d1", "Jelle <jelle@harbour.test>", "Draft", "x"), mailsrc.Flags{Draft: true, Seen: true})
	if err != nil || id == "" {
		t.Fatalf("append = %q, %v", id, err)
	}
	if fl, ok := e.b.Flags("inbox", id); !ok || !fl.Draft || !fl.Seen || fl.Flagged {
		t.Errorf("appended flags = %+v (ok %v)", fl, ok)
	}
	if e.b.Count("inbox") != 1 {
		t.Errorf("inbox count = %d", e.b.Count("inbox"))
	}
	raw, err := e.src.Fetch(e.ctx, inbox, id)
	if err != nil || !strings.Contains(string(raw), "Subject: Draft") {
		t.Errorf("fetch of the appended message = %q, %v", raw, err)
	}
	if err := e.src.Delete(e.ctx, inbox, []string{id}); err != nil {
		t.Fatal(err)
	}
	if e.b.Count("inbox") != 0 {
		t.Errorf("inbox after delete = %d", e.b.Count("inbox"))
	}
	if err := e.src.Delete(e.ctx, inbox, []string{id}); err != nil {
		t.Logf("deleting twice: %v (allowed)", err)
	}
}

func search(t *testing.T, e *env) {
	e.b.Deliver("inbox", Eml("a1", "Wil <wil@example.org>", "Play date", "Saturday at the zoo"), mailsrc.Flags{})
	e.b.Deliver("inbox", Eml("a2", "School <info@school.example>", "Sports day", "Bring lunch"), mailsrc.Flags{})
	e.b.Deliver("archive", Eml("a3", "Koos <koos@example.org>", "Zoo trip", "Tickets"), mailsrc.Flags{})
	fs := []mailsrc.Folder{e.folder("inbox"), e.folder("archive")}
	hits, err := e.src.Search(e.ctx, fs, mailsrc.Query{Text: "ZOO"})
	if err != nil {
		t.Fatal(err)
	}
	var subjects []string
	for _, h := range hits {
		subjects = append(subjects, h.Subject)
	}
	if len(subjects) != 2 || !has(subjects, "Play date") || !has(subjects, "Zoo trip") {
		t.Errorf("search zoo = %v", subjects)
	}
	if hits, err := e.src.Search(e.ctx, fs[:1], mailsrc.Query{Text: "zoo tickets"}); err != nil || len(hits) != 0 {
		t.Errorf("search in the inbox for words that are in the archive = %d hits, %v", len(hits), err)
	}
	if hits, _ := e.src.Search(e.ctx, fs, mailsrc.Query{Text: "nothing-like-this"}); len(hits) != 0 {
		t.Errorf("search nothing = %d hits", len(hits))
	}

	// Filters: by sender alone, by attachment alone, and together with words.
	pdf := "From: Koos <koos@example.org>\r\nSubject: Zoo form\r\nMessage-ID: <a4@example.org>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\nContent-Type: text/plain\r\n\r\nsign it\r\n--B\r\nContent-Type: application/pdf; name=\"a.pdf\"\r\nContent-Disposition: attachment; filename=\"a.pdf\"\r\n\r\nxx\r\n--B--\r\n"
	e.b.Deliver("archive", []byte(pdf), mailsrc.Flags{})
	// To, Cc, the star and read state; the days are a whole day away, as IMAP compares days only.
	note := "From: Wil <wil@example.org>\r\nTo: Mila <mila@example.org>\r\nCc: Nina <nina@example.org>\r\nSubject: Zoo note\r\nMessage-ID: <a5@example.org>\r\nDate: Mon, 02 Nov 2026 09:00:00 +0100\r\n\r\nSee you\r\n"
	e.b.Deliver("inbox", []byte(note), mailsrc.Flags{Flagged: true})
	e.b.Deliver("inbox", Eml("a6", "Wil <wil@example.org>", "Read note", "Read already"), mailsrc.Flags{Seen: true})
	dayAgo, dayAhead := time.Now().Add(-36*time.Hour), time.Now().Add(36*time.Hour)
	for name, c := range map[string]struct {
		q    mailsrc.Query
		want []string
	}{
		"from":               {mailsrc.Query{From: "koos@example.org"}, []string{"Zoo form", "Zoo trip"}},
		"from and words":     {mailsrc.Query{From: "koos@example.org", Text: "tickets"}, []string{"Zoo trip"}},
		"from, no mail":      {mailsrc.Query{From: "nobody@example.org"}, nil},
		"attachment":         {mailsrc.Query{HasAttachment: true}, []string{"Zoo form"}},
		"attachment, words":  {mailsrc.Query{HasAttachment: true, Text: "zoo"}, []string{"Zoo form"}},
		"all three":          {mailsrc.Query{HasAttachment: true, Text: "zoo", From: "wil@example.org"}, nil},
		"to":                 {mailsrc.Query{To: "mila@example.org"}, []string{"Zoo note"}},
		"to, in cc":          {mailsrc.Query{To: "nina@example.org"}, []string{"Zoo note"}},
		"to and words":       {mailsrc.Query{To: "mila@example.org", Text: "lunch"}, nil},
		"unread":             {mailsrc.Query{Unread: true, Text: "zoo"}, []string{"Play date", "Zoo form", "Zoo note", "Zoo trip"}},
		"unread, a read one": {mailsrc.Query{Unread: true, Text: "already"}, nil},
		"starred":            {mailsrc.Query{Flagged: true}, []string{"Zoo note"}},
		"after yesterday":    {mailsrc.Query{After: dayAgo, Text: "zoo"}, []string{"Play date", "Zoo form", "Zoo note", "Zoo trip"}},
		"before yesterday":   {mailsrc.Query{Before: dayAgo, Text: "zoo"}, nil},
		"before tomorrow":    {mailsrc.Query{Before: dayAhead, Flagged: true}, []string{"Zoo note"}},
		"after tomorrow":     {mailsrc.Query{After: dayAhead}, nil},
	} {
		hits, err := e.src.Search(e.ctx, fs, c.q)
		if err != nil {
			t.Fatalf("search %s: %v", name, err)
		}
		var got []string
		for _, h := range hits {
			got = append(got, h.Subject)
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("search %s = %v, want %v", name, got, c.want)
		}
	}
}

func watchWakes(t *testing.T, e *env) {
	inbox := e.folder("inbox")
	wctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	var woke atomic.Int32
	done := make(chan error, 1)
	go func() { done <- e.src.Watch(wctx, inbox, func() { woke.Add(1) }) }()
	// Give the watch a moment to start, then change the mailbox: the callback must fire within a second.
	time.Sleep(400 * time.Millisecond)
	if woke.Load() > 0 {
		woke.Store(0) // a watch may call back once when it connects
	}
	start := time.Now()
	e.b.Deliver("inbox", Eml("w1", "Wil <wil@example.org>", "Wake up", "x"), mailsrc.Flags{})
	for woke.Load() == 0 && time.Since(start) < 2*time.Second {
		time.Sleep(10 * time.Millisecond)
	}
	if woke.Load() == 0 || time.Since(start) > time.Second {
		t.Fatalf("Watch did not fire within 1 s (fired %d, after %v)", woke.Load(), time.Since(start))
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Watch ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Watch did not stop with its context")
	}
}

func contextCancel(t *testing.T, e *env) {
	inbox := e.folder("inbox")
	cctx, cancel := context.WithCancel(e.ctx)
	cancel()
	if _, err := e.src.Sync(cctx, inbox, mailsrc.SyncState{}, time.Time{}, 0); err == nil {
		t.Error("a cancelled context did not stop Sync")
	}
}

func send(t *testing.T, e *env) {
	snd := e.b.Sender(e.ctx)
	if snd == nil {
		t.Skip("no sender for this provider")
	}
	defer snd.Close()
	e.b.RefuseRecipient("nobody@example.org")
	var rej *mailsrc.RejectedError
	err := snd.Send(e.ctx, "jelle@harbour.test", []string{"wil@example.org", "nobody@example.org"}, Eml("s0", "jelle@harbour.test", "Refused", "x"))
	if !errors.As(err, &rej) || !strings.EqualFold(rej.Address, "nobody@example.org") || !errors.Is(err, mailsrc.ErrRejected) {
		t.Errorf("refused recipient: %v", err)
	}
	if len(e.b.Sent()) != 0 {
		t.Error("a refused send was recorded")
	}
	raw := Eml("s1", "jelle@harbour.test", "Sent mail", "Hi Wil")
	if err := snd.Send(e.ctx, "jelle@harbour.test", []string{"wil@example.org"}, raw); err != nil {
		t.Fatal(err)
	}
	got := e.b.Sent()
	if len(got) != 1 || got[0].From != "jelle@harbour.test" || len(got[0].Rcpt) != 1 || got[0].Rcpt[0] != "wil@example.org" || !strings.Contains(string(got[0].Raw), "Hi Wil") {
		t.Errorf("sent = %+v", got)
	}
	if err := snd.Send(e.ctx, "jelle@harbour.test", nil, raw); err == nil {
		t.Error("a send without recipients was accepted")
	}
}

func renameAndDeleteFolder(t *testing.T, e *env) {
	made, err := e.src.CreateFolder(e.ctx, "Clubs", "")
	if err != nil {
		t.Fatalf("create Clubs: %v", err)
	}
	e.b.Deliver("inbox", Eml("r1", "Club <info@club.example>", "Training", "x"), mailsrc.Flags{})
	inbox := e.folder("inbox")
	got := e.sync(inbox, mailsrc.SyncState{}, nil, time.Time{}, 0)
	if len(got.New) != 1 {
		t.Fatalf("inbox sync = %+v", got)
	}
	if _, err := e.src.Move(e.ctx, inbox, []string{got.New[0].ID}, made); err != nil {
		t.Fatalf("move into Clubs: %v", err)
	}
	renamed, err := e.src.RenameFolder(e.ctx, made, "Sport")
	if err != nil || renamed.Name != "Sport" || renamed.Path != "Sport" || renamed.Role != "" {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	listed := func(path string) *mailsrc.Folder {
		fs, err := e.src.Folders(e.ctx)
		if err != nil {
			t.Fatalf("folders: %v", err)
		}
		for i := range fs {
			if fs[i].Path == path {
				return &fs[i]
			}
		}
		return nil
	}
	if listed("Clubs") != nil {
		t.Error("the old name is still listed")
	}
	sport := listed("Sport")
	if sport == nil {
		t.Fatal("the new name is not listed")
	}
	if ch := e.sync(*sport, mailsrc.SyncState{}, nil, time.Time{}, 0); len(ch.New) != 1 || ch.New[0].Subject != "Training" {
		t.Errorf("the renamed folder lost its mail: %+v", ch)
	}
	if err := e.src.DeleteFolder(e.ctx, *sport); err != nil {
		t.Fatalf("delete Sport: %v", err)
	}
	if listed("Sport") != nil {
		t.Error("the deleted folder is still listed")
	}
	if e.folder("inbox").Total != 0 {
		t.Error("deleting a folder touched the Inbox")
	}
}

// markAllSeenAndEmpty covers the folder-wide operations: reading every unread message of a folder and nothing in the
// folders beside it, and emptying a folder for good with its count.
func markAllSeenAndEmpty(t *testing.T, e *env) {
	a := e.b.Deliver("junk", Eml("m1", "Spam <s@spam.example>", "Win", "x"), mailsrc.Flags{})
	b := e.b.Deliver("junk", Eml("m2", "Spam <s@spam.example>", "Win more", "x"), mailsrc.Flags{Seen: true})
	c := e.b.Deliver("junk", Eml("m3", "Spam <s@spam.example>", "Win again", "x"), mailsrc.Flags{Flagged: true})
	other := e.b.Deliver("inbox", Eml("m4", "Wil <wil@example.org>", "Hello", "x"), mailsrc.Flags{})
	junk := e.folder("junk")
	if err := e.src.MarkAllSeen(e.ctx, junk); err != nil {
		t.Fatalf("mark all seen: %v", err)
	}
	for _, id := range []string{a, b, c} {
		if fl, ok := e.b.Flags("junk", id); !ok || !fl.Seen {
			t.Errorf("%s after mark all seen = %+v (ok %v)", id, fl, ok)
		}
	}
	if fl, _ := e.b.Flags("junk", c); !fl.Flagged {
		t.Errorf("the star went with the read mark: %+v", fl)
	}
	if fl, _ := e.b.Flags("inbox", other); fl.Seen {
		t.Errorf("a message of another folder was read: %+v", fl)
	}
	if err := e.src.MarkAllSeen(e.ctx, junk); err != nil {
		t.Errorf("mark all seen twice: %v", err)
	}
	n, err := e.src.Empty(e.ctx, junk)
	if err != nil || n != 3 {
		t.Fatalf("empty = %d, %v; want 3", n, err)
	}
	if e.b.Count("junk") != 0 || e.b.Count("inbox") != 1 {
		t.Errorf("after empty junk = %d, inbox = %d", e.b.Count("junk"), e.b.Count("inbox"))
	}
	if n, err := e.src.Empty(e.ctx, junk); err != nil || n != 0 {
		t.Errorf("empty an empty folder = %d, %v", n, err)
	}
}

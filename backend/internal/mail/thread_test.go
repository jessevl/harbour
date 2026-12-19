// @file thread_test.go
// @description Table tests of threading: reply chains by References and In-Reply-To, a late parent joining two threads, two subjects with the same words a year apart, a forwarded message in a thread of its own, the normalised subject key, JMAP thread ids honoured, and threads never crossing accounts.
package mail

import (
	"context"
	"fmt"
	"testing"
	"time"

	"harbour/internal/mailsrc"
)

func TestSubjectKey(t *testing.T) {
	cases := map[string]string{
		"Re: Sports day":                    "sports day",
		"RE: Re: AW: Sports  day":           "sports day",
		"Fwd: Sports day":                   "sports day",
		"[School list] Re: Sports day":      "sports day",
		"Antw: Doorst: Sports day":          "sports day",
		"Re[2]: Sports day":                 "sports day",
		"Repair the car":                    "repair the car",
		"  Spaces   inside ":                "spaces inside",
		"Re: [Club] Re: Training woensdag ": "training woensdag",
	}
	for in, want := range cases {
		if got := subjectKey(in); got != want {
			t.Errorf("subjectKey(%q) = %q, want %q", in, got, want)
		}
	}
	if !isForward("Fwd: x") || !isForward("Re: Fw: x") || !isForward("Doorst: x") || isForward("Re: x") {
		t.Error("isForward")
	}
}

// index stores envelopes in the account's Inbox without starting a worker.
func (h *harness) index(envs ...mailsrc.Envelope) {
	h.t.Helper()
	ctx := context.Background()
	acct, _ := h.svc.Account(h.acc)
	src, err := h.svc.deps.Dial.IMAP(ctx, acct)
	if err != nil {
		h.t.Fatal(err)
	}
	fs, _ := src.Folders(ctx)
	if err := upsertFolders(h.app, h.acc.Id, fs); err != nil {
		h.t.Fatal(err)
	}
	inbox, err := h.svc.inboxFolder(h.acc.Id)
	if err != nil {
		h.t.Fatal(err)
	}
	cenv, err := h.svc.loadClassifyEnv(h.app, h.acc)
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.svc.indexEnvelopes(ctx, h.acc, inbox, envs, cenv); err != nil {
		h.t.Fatal(err)
	}
}

var envSeq int

func env(subject, msgID, inReplyTo string, refs []string, at time.Time) mailsrc.Envelope {
	envSeq++
	return mailsrc.Envelope{
		ID: fmt.Sprintf("1:%d", envSeq), UID: uint32(envSeq), MessageID: "<" + msgID + ">", InReplyTo: inReplyTo, References: refs,
		From: mailsrc.Address{Name: "Koos", Email: "koos@x.test"}, Subject: subject, Date: at,
	}
}

func (h *harness) threadCount() int { return h.count("mail_threads") }

func TestThreadingReplyChain(t *testing.T) {
	h := newHarness(t, Config{})
	now := time.Now()
	h.index(
		env("Car pool", "a@x", "", nil, now.Add(-3*time.Hour)),
		env("Re: Car pool", "b@x", "<a@x>", []string{"<a@x>"}, now.Add(-2*time.Hour)),
		env("Re: Re: Car pool", "c@x", "<b@x>", []string{"<a@x>", "<b@x>"}, now.Add(-1*time.Hour)),
		env("Something else", "d@x", "", nil, now),
	)
	if h.threadCount() != 2 {
		t.Fatalf("threads = %d, want 2", h.threadCount())
	}
	th := h.threadBySubject("Car pool")
	if th.GetInt("count") != 3 {
		t.Errorf("count = %d, want 3", th.GetInt("count"))
	}
	if th.GetString("subject") != "Car pool" {
		t.Errorf("subject = %q (the first message's)", th.GetString("subject"))
	}
}

func TestThreadingLateParentJoinsTwoThreads(t *testing.T) {
	h := newHarness(t, Config{})
	now := time.Now()
	// The reply arrives first and starts its own thread; then the parent, which it names, arrives.
	h.index(env("Re: Plans", "reply@x", "<parent@x>", []string{"<parent@x>"}, now))
	if h.threadCount() != 1 {
		t.Fatal("setup")
	}
	h.index(env("Plans", "parent@x", "", nil, now.Add(-time.Hour)))
	if h.threadCount() != 1 {
		t.Fatalf("threads = %d, want the late parent to join the reply's thread", h.threadCount())
	}
	if n := h.threadBySubject("Plans").GetInt("count"); n != 2 {
		t.Errorf("count = %d", n)
	}
}

func TestThreadingJoinsTwoExistingThreads(t *testing.T) {
	h := newHarness(t, Config{})
	now := time.Now()
	h.index(
		env("Alpha", "a@x", "", nil, now.Add(-5*time.Hour)),
		env("Beta", "b@x", "", nil, now.Add(-4*time.Hour)),
	)
	if h.threadCount() != 2 {
		t.Fatal("setup")
	}
	// A message that replies to both (References names both) joins them.
	h.index(env("Re: Alpha", "c@x", "<a@x>", []string{"<b@x>", "<a@x>"}, now))
	if h.threadCount() != 1 {
		t.Fatalf("threads = %d, want 1", h.threadCount())
	}
}

func TestThreadingSameSubjectAYearApartStaysApart(t *testing.T) {
	h := newHarness(t, Config{})
	now := time.Now()
	h.index(
		env("Parents evening", "old@x", "", nil, now.AddDate(-1, 0, 0)),
		env("Parents evening", "new@x", "", nil, now),
		env("Re: Parents evening", "soon@x", "", nil, now.Add(2*24*time.Hour)),
	)
	if h.threadCount() != 2 {
		t.Fatalf("threads = %d, want 2 (a year apart is a new conversation; days apart is the same)", h.threadCount())
	}
	var counts []int
	_ = h.app.DB().NewQuery("SELECT count FROM mail_threads ORDER BY count").Column(&counts)
	if fmt.Sprint(counts) != "[1 2]" {
		t.Errorf("counts = %v", counts)
	}
}

func TestThreadingForwardedMessageIsItsOwnThread(t *testing.T) {
	h := newHarness(t, Config{})
	now := time.Now()
	h.index(
		env("Sports day", "orig@x", "", nil, now.Add(-time.Hour)),
		env("Fwd: Sports day", "fwd@x", "", nil, now),
	)
	if h.threadCount() != 2 {
		t.Fatalf("threads = %d, want 2", h.threadCount())
	}
}

func TestThreadingHonoursJMAPThreadIDs(t *testing.T) {
	h := newHarness(t, Config{})
	now := time.Now()
	a := env("One subject", "a@x", "", nil, now.Add(-time.Hour))
	b := env("A completely different subject", "b@x", "", nil, now)
	a.ThreadID, b.ThreadID = "T1", "T1"
	c := env("One subject", "c@x", "", nil, now)
	c.ThreadID = "T2"
	h.index(a, b, c)
	if h.threadCount() != 2 {
		t.Fatalf("threads = %d, want 2 (T1 holds a and b, T2 holds c)", h.threadCount())
	}
}

func TestThreadsNeverCrossAccounts(t *testing.T) {
	h := newHarness(t, Config{})
	now := time.Now()
	h.index(env("Shared words", "a@x", "", nil, now))
	other := h.addAccount("", "home@mail.test", testPassword)
	inbox := h.copyFolder(other.Id, "INBOX", mailsrc.RoleInbox)
	cenv, _ := h.svc.loadClassifyEnv(h.app, other)
	// The reply names a Message-ID that only the first account holds.
	reply := env("Re: Shared words", "b@x", "<a@x>", []string{"<a@x>"}, now)
	if _, err := h.svc.indexEnvelopes(context.Background(), other, inbox, []mailsrc.Envelope{reply}, cenv); err != nil {
		t.Fatal(err)
	}
	if h.threadCount() != 2 {
		t.Fatalf("threads = %d, want one per account", h.threadCount())
	}
}

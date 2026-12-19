// @file worker_test.go
// @description Tests the sync worker against the in-memory provider: the first index of a 2,000-message mailbox, a new message reaching the Inbox and the realtime topic within a second, expunge removing the row and its cache entry, a flag set at the provider, `reconnect` on a changed password, `failing` and recovery, and a UIDVALIDITY reset.
package mail

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"harbour/internal/mailsrc"
)

func TestFirstIndexOf2000Messages(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	base := time.Now().Add(-48 * time.Hour)
	for i := 0; i < 2000; i++ {
		h.box.Deliver("INBOX", rawMail(mailSpec{from: fmt.Sprintf("p%d@x.test", i%40), subject: fmt.Sprintf("Subject %d", i), id: fmt.Sprintf("m%d@x.test", i), date: base.Add(time.Duration(i) * time.Second)}), mailsrc.Flags{})
	}
	start := time.Now()
	h.start()
	h.eventually(90*time.Second, "the first index to finish", func() bool {
		r, _ := h.app.FindRecordById("mail_accounts", h.acc.Id)
		return r != nil && r.GetString("state") == "ok"
	})
	h.waitIndexed(2000)
	t.Logf("first index of 2000 messages: %s", time.Since(start))
	if n := h.count("mail_threads"); n != 2000 {
		t.Errorf("threads = %d, want 2000 (distinct subjects)", n)
	}
	h.waitState("ok")
	h.eventually(5*time.Second, "the folder state", func() bool {
		f, _ := h.svc.inboxFolder(h.acc.Id)
		return f.GetInt("lastUid") == 2000
	})
	folder, _ := h.svc.inboxFolder(h.acc.Id)
	if folder.GetInt("count") != 2000 || folder.GetInt("lastUid") != 2000 {
		t.Errorf("folder state: count %d lastUid %d", folder.GetInt("count"), folder.GetInt("lastUid"))
	}
}

func TestNewMailReachesTheInboxAndRealtimeFast(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.start()
	h.waitState("ok")
	before := len(h.emits("mail/" + h.acc.Id))
	start := time.Now()
	h.deliver(mailSpec{from: "wil@example.org", subject: "Saturday?", body: "Can you bring Nina on Saturday?", id: "w1@x.test"})
	h.eventually(2*time.Second, "the thread row", func() bool {
		n := 0
		_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_threads WHERE inbox = TRUE").Row(&n)
		return n == 1
	})
	took := time.Since(start)
	if took > time.Second {
		t.Errorf("a new message took %s to reach the Inbox (budget 1 s in-process, 5 s overall)", took)
	}
	h.eventually(2*time.Second, "the realtime message", func() bool { return len(h.emits("mail/"+h.acc.Id)) > before })
	last := h.emits("mail/" + h.acc.Id)
	msg := last[len(last)-1].data.(map[string]any)
	th := h.threadBySubject("Saturday?")
	if ids, _ := msg["threads"].([]string); len(ids) == 0 {
		// the state message may come last; look for any message naming the thread
		found := false
		for _, e := range last {
			if m, ok := e.data.(map[string]any); ok {
				for _, id := range m["threads"].([]string) {
					found = found || id == th.Id
				}
			}
		}
		if !found {
			t.Errorf("no realtime message names thread %s: %v", th.Id, last)
		}
	}
	for _, e := range last {
		if s := fmt.Sprint(e.data); strings.Contains(s, "Saturday") || strings.Contains(s, "bring Nina") {
			t.Errorf("realtime carries mail text: %s", s)
		}
	}
	// The body is fetched ahead: snippet, cache entry, asks.
	h.eventually(3*time.Second, "the body to be fetched ahead", func() bool {
		m := h.message("Saturday?")
		return m.GetString("snippet") != "" && h.svc.cache.Has(m.Id)
	})
	m := h.message("Saturday?")
	if !m.GetBool("asks") || m.GetString("snippet") != "Can you bring Nina on Saturday?" {
		t.Errorf("asks %v snippet %q", m.GetBool("asks"), m.GetString("snippet"))
	}
}

func TestExpungeRemovesRowAndCacheEntry(t *testing.T) {
	h := newHarness(t, Config{Poll: 100 * time.Millisecond})
	id := h.deliver(mailSpec{from: "koos@x.test", subject: "Gone soon", id: "g@x.test"})
	h.start()
	h.waitState("ok")
	h.waitIndexed(1)
	h.eventually(3*time.Second, "cache entry", func() bool { return h.svc.cache.Has(h.message("Gone soon").Id) })
	msgID := h.message("Gone soon").Id
	h.box.Expunge("INBOX", id)
	h.eventually(3*time.Second, "the row to go", func() bool { return h.count("mail_messages") == 0 })
	if h.svc.cache.Has(msgID) || h.count("mail_cache") != 0 || h.count("mail_threads") != 0 {
		t.Errorf("cache entries %d, threads %d left after expunge", h.count("mail_cache"), h.count("mail_threads"))
	}
	var terms int
	_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_body_terms").Row(&terms)
	if terms != 0 {
		t.Errorf("%d body terms left", terms)
	}
}

func TestFlagSetAtTheProviderShows(t *testing.T) {
	h := newHarness(t, Config{Poll: 100 * time.Millisecond})
	id := h.deliver(mailSpec{from: "koos@x.test", subject: "Unread", id: "u@x.test"})
	h.start()
	h.waitIndexed(1)
	if h.threadBySubject("Unread").GetInt("unread") != 1 {
		t.Fatal("a new message is unread")
	}
	acct, _ := h.svc.Account(h.acc)
	src, _ := h.svc.deps.Dial.IMAP(context.Background(), acct)
	folder, _ := h.svc.inboxFolder(h.acc.Id)
	if err := src.SetFlags(context.Background(), folderOf(folder), []string{id}, mailsrc.Flags{Seen: true, Flagged: true}, mailsrc.Flags{}); err != nil {
		t.Fatal(err)
	}
	h.eventually(30*time.Second, "the flag", func() bool {
		return h.message("Unread").GetBool("seen")
	})
	if m := h.message("Unread"); !m.GetBool("flagged") || h.threadBySubject("Unread").GetInt("unread") != 0 {
		t.Errorf("flagged %v unread %d", m.GetBool("flagged"), h.threadBySubject("Unread").GetInt("unread"))
	}
}

func TestReconnectOnChangedPasswordAndRecovery(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.deliver(mailSpec{from: "koos@x.test", subject: "First", id: "f@x.test"})
	h.start()
	h.waitState("ok")
	// The password at the provider changes: the stored one is refused.
	h.box.Password = "something-else"
	h.sup.AccountChanged(h.acc.Id)
	h.waitState("reconnect")
	// The person enters the new password.
	secret, err := h.svc.seal(h.acc.Id, "something-else")
	if err != nil {
		t.Fatal(err)
	}
	rec, _ := h.app.FindRecordById("mail_accounts", h.acc.Id)
	rec.Set("secret", secret)
	if err := h.app.Save(rec); err != nil {
		t.Fatal(err)
	}
	h.sup.AccountChanged(h.acc.Id)
	h.waitState("ok")
}

func TestFailingAndRecovery(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.box.SetFailing(errors.New("the server is down"))
	h.start()
	h.waitState("failing")
	rec, _ := h.app.FindRecordById("mail_accounts", h.acc.Id)
	if !strings.Contains(rec.GetString("error"), "the server is down") {
		t.Errorf("error = %q", rec.GetString("error"))
	}
	h.box.SetFailing(nil)
	h.waitState("ok")
	if rec, _ = h.app.FindRecordById("mail_accounts", h.acc.Id); rec.GetString("error") != "" {
		t.Errorf("error not cleared: %q", rec.GetString("error"))
	}
}

func TestUIDValidityChangeRebuildsTheFolder(t *testing.T) {
	h := newHarness(t, Config{Poll: 100 * time.Millisecond})
	h.deliver(mailSpec{from: "a@x.test", subject: "Before", id: "b@x.test"})
	h.start()
	h.waitIndexed(1)
	h.box.Recreate("INBOX")
	h.deliver(mailSpec{from: "a@x.test", subject: "After", id: "a@x.test"})
	h.eventually(3*time.Second, "the rebuilt folder", func() bool {
		r, err := h.app.FindFirstRecordByFilter("mail_messages", "subject = 'After'")
		return err == nil && h.count("mail_messages") == 1 && r != nil
	})
}

func TestDeletedAccountStopsItsWorker(t *testing.T) {
	h := newHarness(t, Config{Poll: 50 * time.Millisecond})
	h.start()
	h.waitState("ok")
	if err := h.app.Delete(h.acc); err != nil {
		t.Fatal(err)
	}
	h.sup.AccountDeleted(h.acc.Id)
	h.sup.mu.Lock()
	n := len(h.sup.workers)
	h.sup.mu.Unlock()
	if n != 0 {
		t.Errorf("%d workers left", n)
	}
}

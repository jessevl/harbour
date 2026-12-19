// @file housekeeping_test.go
// @description Tests mark all as read and empty Trash or Spam over HTTP against the in-memory provider: both act on the provider and then the index, with the mail cache deleted; Empty is for Trash and Spam only and needs the confirmation; and only the account's people may act (a personal account is its owner's, the Home mailbox every adult's, a kid has none).
package mail_test

import (
	"net/http"
	"testing"
	"time"

	"harbour/internal/mailsrc"
)

// folderOfRole returns the id of an account's folder with a role.
func (m *mx) folderOfRole(account, role string) string {
	m.t.Helper()
	f, err := m.srv.App.FindFirstRecordByFilter("mail_folders", "account = {:a} && role = {:r}", map[string]any{"a": account, "r": role})
	if err != nil {
		m.t.Fatal(err)
	}
	return f.Id
}

func (m *mx) indexedIn(folder string) (all, unread int) {
	m.t.Helper()
	_ = m.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_messages WHERE folder = {:f}").Bind(map[string]any{"f": folder}).Row(&all)
	_ = m.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_messages WHERE folder = {:f} AND seen = FALSE").Bind(map[string]any{"f": folder}).Row(&unread)
	return all, unread
}

func (m *mx) waitFor(what string, cond func() bool) {
	m.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			m.t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestMarkAllReadAndEmptyAtTheProvider(t *testing.T) {
	m := newMX(t)
	inbox, junk, trash := m.folderOfRole(m.accPersonal, "inbox"), m.folderOfRole(m.accPersonal, "junk"), m.folderOfRole(m.accPersonal, "trash")
	m.personal.Deliver("Junk", raw("s@spam.test", "Win one", "j1@x.test", "x"), mailsrc.Flags{})
	m.personal.Deliver("Junk", raw("s@spam.test", "Win two", "j2@x.test", "x"), mailsrc.Flags{})
	m.personal.Deliver("Trash", raw("o@old.test", "Old", "t1@x.test", "x"), mailsrc.Flags{})
	m.svc.SyncNow(m.accPersonal)
	m.waitFor("the Junk and Trash mail to be indexed", func() bool {
		a, _ := m.indexedIn(junk)
		b, _ := m.indexedIn(trash)
		return a == 2 && b == 1
	})
	if code, _ := m.do("DELETE", "/api/mail/cache", "jelle", ""); code != http.StatusAccepted {
		t.Fatalf("empty the cache: %d", code)
	}

	// Mark all as read: the provider's flags and the index change; the unread counts follow.
	if _, unread := m.indexedIn(inbox); unread != 2 {
		t.Fatalf("unread in the Inbox = %d, want 2", unread)
	}
	if code, out := m.do("POST", "/api/mail/folders/"+inbox+"/read-all", "jelle", ""); code != http.StatusOK {
		t.Fatalf("read-all: %d %s", code, out)
	}
	if _, unread := m.indexedIn(inbox); unread != 0 {
		t.Errorf("unread in the Inbox after read-all = %d", unread)
	}
	var threadsUnread int
	_ = m.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_threads WHERE unread > 0 AND account = {:a}").Bind(map[string]any{"a": m.accPersonal}).Row(&threadsUnread)
	if threadsUnread != 0 {
		t.Errorf("%d threads still unread", threadsUnread)
	}
	for _, id := range []string{m.personal.Deliver("INBOX", raw("z@x.test", "later", "z1@x.test", "x"), mailsrc.Flags{})} {
		if fl, _ := m.personal.Flags("INBOX", id); fl.Seen {
			t.Error("a message that came after was read")
		}
	}

	// Empty needs Trash or Spam and a confirmation.
	if code, _ := m.do("POST", "/api/mail/folders/"+inbox+"/empty", "jelle", `{"confirm":true}`); code != http.StatusBadRequest {
		t.Errorf("empty the Inbox: %d, want 400", code)
	}
	if code, _ := m.do("POST", "/api/mail/folders/"+junk+"/empty", "jelle", `{}`); code != http.StatusBadRequest || m.personal.Count("Junk") != 2 {
		t.Errorf("empty Spam without confirm: %d, provider holds %d", code, m.personal.Count("Junk"))
	}
	// Mila has no access to Jelle's account; a kid has no mail.
	for who, want := range map[string]int{"mila": http.StatusNotFound, "nina": http.StatusForbidden, "anonymous": http.StatusUnauthorized} {
		if code, _ := m.do("POST", "/api/mail/folders/"+junk+"/empty", who, `{"confirm":true}`); code != want {
			t.Errorf("empty as %s: %d, want %d", who, code, want)
		}
		if code, _ := m.do("POST", "/api/mail/folders/"+junk+"/read-all", who, ""); code != want {
			t.Errorf("read-all as %s: %d, want %d", who, code, want)
		}
	}
	if m.personal.Count("Junk") != 2 {
		t.Fatalf("a refused request emptied Spam: %d", m.personal.Count("Junk"))
	}
	code, out := m.do("POST", "/api/mail/folders/"+junk+"/empty", "jelle", `{"confirm":true}`)
	if code != http.StatusOK || decode(t, out)["removed"].(float64) != 2 {
		t.Fatalf("empty Spam: %d %s", code, out)
	}
	if n, _ := m.indexedIn(junk); n != 0 || m.personal.Count("Junk") != 0 {
		t.Errorf("after empty: index %d, provider %d", n, m.personal.Count("Junk"))
	}
	if m.personal.Count("Trash") != 1 || m.personal.Count("INBOX") != 3 {
		t.Errorf("another folder changed: trash %d, inbox %d", m.personal.Count("Trash"), m.personal.Count("INBOX"))
	}
	if code, _ = m.do("POST", "/api/mail/folders/"+trash+"/empty", "jelle", `{"confirm":true}`); code != http.StatusOK || m.personal.Count("Trash") != 0 {
		t.Errorf("empty Trash: %d, provider %d", code, m.personal.Count("Trash"))
	}
}

func TestHomeMailboxHousekeepingBelongsToEveryAdult(t *testing.T) {
	m := newMX(t)
	junk := m.folderOfRole(m.accHome, "junk")
	m.home.Deliver("Junk", raw("s@spam.test", "Home spam", "hj1@x.test", "x"), mailsrc.Flags{})
	m.svc.SyncNow(m.accHome)
	m.waitFor("the Home Junk mail", func() bool { n, _ := m.indexedIn(junk); return n == 1 })
	inbox := m.folderOfRole(m.accHome, "inbox")
	if code, out := m.do("POST", "/api/mail/folders/"+inbox+"/read-all", "mila", ""); code != http.StatusOK {
		t.Errorf("Mila reads all of the Home Inbox: %d %s", code, out)
	}
	if code, out := m.do("POST", "/api/mail/folders/"+junk+"/empty", "mila", `{"confirm":true}`); code != http.StatusOK || m.home.Count("Junk") != 0 {
		t.Errorf("Mila empties Home Spam: %d %s, provider %d", code, out, m.home.Count("Junk"))
	}
}

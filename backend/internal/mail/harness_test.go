// @file harness_test.go
// @description Test harness for the index: a temporary app with a household, a Service over an in-memory provider (memsrc), accounts created straight in the database with sealed passwords, message builders, a realtime recorder and a polling helper with a hard cap.
// Used by: the other *_test.go files of package mail.
package mail

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
	"harbour/internal/testutil"
)

const testPassword = "pw-index-test"

type emitted struct {
	topic string
	data  any
}

type harness struct {
	t     *testing.T
	app   *tests.TestApp
	svc   *Service
	box   *memsrc.Box
	acc   *core.Record
	jelle *core.Record
	mila  *core.Record
	nina  *core.Record
	cards MapCards

	mu   sync.Mutex
	out  []emitted
	sup  *Supervisor
	slow bool // the search test makes the provider answer nothing
}

// newHarness builds the app, the household (Jelle and Mila adults, Nina a kid in group 5, Rie a helper) and a service
// whose provider is a memsrc box for jelle@mail.test. The worker is not started.
func newHarness(t *testing.T, cfg Config) *harness {
	t.Helper()
	backoffStart = 20 * time.Millisecond
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	h := &harness{t: t, app: app, box: memsrc.New("jelle@mail.test", testPassword), cards: MapCards{}}
	h.jelle = testutil.CreateAdmin(t, app, "jelle@example.com")
	h.mila = testutil.CreateAdult(t, app, "mila@example.com")
	h.nina = testutil.CreatePerson(t, app, testutil.Person{Name: "Nina", Role: "kid", SchoolGroup: "5"})
	h.svc = New(app, Deps{Dial: memsrc.Dialers(h.box), Config: cfg, Cards: h.cards})
	t.Cleanup(h.svc.pub.stop)
	h.svc.SetEmitter(func(topic string, data any, _ func(*core.Record) bool) {
		h.mu.Lock()
		h.out = append(h.out, emitted{topic, data})
		h.mu.Unlock()
	})
	h.acc = h.addAccount(h.jelle.Id, "jelle@mail.test", testPassword)
	return h
}

// addAccount stores an account row with a sealed password (owner "" makes it the Home mailbox).
func (h *harness) addAccount(owner, address, password string) *core.Record {
	h.t.Helper()
	col, err := h.app.FindCollectionByNameOrId("mail_accounts")
	if err != nil {
		h.t.Fatal(err)
	}
	r := core.NewRecord(col)
	r.Id = core.GenerateDefaultRandomId()
	r.Set("owner", owner)
	r.Set("address", address)
	r.Set("protocol", "imap")
	r.Set("auth", "password")
	r.Set("state", "indexing")
	r.Set("imapHost", "memsrc")
	r.Set("imapPort", 993)
	r.Set("imapSecurity", "tls")
	secret, err := h.svc.seal(r.Id, password)
	if err != nil {
		h.t.Fatal(err)
	}
	r.Set("secret", secret)
	if err := h.app.Save(r); err != nil {
		h.t.Fatal(err)
	}
	return r
}

// start runs the supervisor; it stops with the test.
func (h *harness) start() {
	h.t.Helper()
	sup, err := h.svc.Start(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	h.sup = sup
	h.t.Cleanup(sup.Stop)
}

// person returns the household.Person of a user record.
func (h *harness) person(u *core.Record) *household.Person {
	return &household.Person{ID: u.Id, Name: u.GetString("name"), Role: household.Role(u.GetString("role")), Admin: u.GetBool("admin"), Email: u.GetString("email")}
}

// eventually polls cond every 10 ms for at most d.
func (h *harness) eventually(d time.Duration, what string, cond func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatalf("timed out after %s waiting for %s", d, what)
}

// waitState waits for the account's state.
func (h *harness) waitState(state string) {
	h.t.Helper()
	h.eventually(10*time.Second, "account state "+state, func() bool {
		r, err := h.app.FindRecordById("mail_accounts", h.acc.Id)
		return err == nil && r.GetString("state") == state
	})
}

// waitIndexed waits until n messages are in the index.
func (h *harness) waitIndexed(n int) {
	h.t.Helper()
	h.eventually(60*time.Second, fmt.Sprintf("%d indexed messages", n), func() bool { return h.count("mail_messages") == n })
}

// waitFirstSync waits for the account's first sync to end. waitIndexed returns as soon as the rows are there, while the sync
// still announces its threads and fetches bodies ahead: a test that empties the cache or connects Compass then races it.
func (h *harness) waitFirstSync() {
	h.t.Helper()
	h.eventually(10*time.Second, "the first sync to end", func() bool {
		r, err := h.app.FindRecordById("mail_accounts", h.acc.Id)
		return err == nil && !r.GetDateTime("lastSyncAt").IsZero()
	})
}

func (h *harness) count(table string) int {
	var n int
	if err := h.app.DB().NewQuery("SELECT COUNT(*) FROM " + table).Row(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func (h *harness) emits(topic string) []emitted {
	h.svc.FlushRealtime()
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []emitted
	for _, e := range h.out {
		if e.topic == topic {
			out = append(out, e)
		}
	}
	return out
}

// mailSpec describes a test message.
type mailSpec struct {
	from, fromName, to, subject, body string
	id, inReplyTo, refs               string
	date                              time.Time
	headers                           map[string]string
	attach                            bool // a multipart message with a PDF attachment
}

func rawMail(m mailSpec) []byte {
	if m.to == "" {
		m.to = "jelle@mail.test"
	}
	if m.date.IsZero() {
		m.date = time.Now()
	}
	if m.body == "" {
		m.body = "Hello."
	}
	var b strings.Builder
	name := m.fromName
	if name == "" {
		name = m.from
	}
	fmt.Fprintf(&b, "From: %q <%s>\r\nTo: <%s>\r\nSubject: %s\r\nDate: %s\r\n", name, m.from, m.to, m.subject, m.date.Format(time.RFC1123Z))
	if m.id != "" {
		fmt.Fprintf(&b, "Message-ID: <%s>\r\n", m.id)
	}
	if m.inReplyTo != "" {
		fmt.Fprintf(&b, "In-Reply-To: <%s>\r\n", m.inReplyTo)
	}
	if m.refs != "" {
		var refs []string
		for _, r := range strings.Fields(m.refs) {
			refs = append(refs, "<"+r+">")
		}
		fmt.Fprintf(&b, "References: %s\r\n", strings.Join(refs, " "))
	}
	for k, v := range m.headers {
		fmt.Fprintf(&b, "%s: %s\r\n", k, v)
	}
	if m.attach {
		fmt.Fprintf(&b, "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n--B\r\nContent-Type: application/pdf; name=\"a.pdf\"\r\nContent-Disposition: attachment; filename=\"a.pdf\"\r\n\r\nxx\r\n--B--\r\n", m.body)
		return []byte(b.String())
	}
	fmt.Fprintf(&b, "MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n", m.body)
	return []byte(b.String())
}

// deliver puts a message in the INBOX of the box.
func (h *harness) deliver(m mailSpec) string {
	return h.box.Deliver("INBOX", rawMail(m), mailsrc.Flags{})
}

// threadOf returns the thread record of the message with a subject.
func (h *harness) threadBySubject(subject string) *core.Record {
	h.t.Helper()
	r, err := h.app.FindFirstRecordByFilter("mail_messages", "subject = {:s}", map[string]any{"s": subject})
	if err != nil {
		h.t.Fatalf("message %q: %v", subject, err)
	}
	th, err := h.app.FindRecordById("mail_threads", r.GetString("thread"))
	if err != nil {
		h.t.Fatal(err)
	}
	return th
}

// message returns the message record with a subject.
func (h *harness) message(subject string) *core.Record {
	h.t.Helper()
	r, err := h.app.FindFirstRecordByFilter("mail_messages", "subject = {:s}", map[string]any{"s": subject})
	if err != nil {
		h.t.Fatalf("message %q: %v", subject, err)
	}
	return r
}

// copyFolder makes a folder row for another account.
func (h *harness) copyFolder(accountID, path, role string) *core.Record {
	h.t.Helper()
	col, err := h.app.FindCollectionByNameOrId("mail_folders")
	if err != nil {
		h.t.Fatal(err)
	}
	r := core.NewRecord(col)
	r.Set("account", accountID)
	r.Set("path", path)
	r.Set("name", path)
	r.Set("role", role)
	r.Set("indexed", true)
	r.Set("uidValidity", 1)
	if err := h.app.Save(r); err != nil {
		h.t.Fatal(err)
	}
	return r
}

func mailsrcFlagsSeen() mailsrc.Flags { return mailsrc.Flags{Seen: true} }

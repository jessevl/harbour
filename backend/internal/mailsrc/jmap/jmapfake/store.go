// @file store.go
// @description The fake's data: mailboxes, emails, blobs, the change log behind Email/changes and the helpers tests use to change the account behind the client's back (deliver, expunge, set flags, forget the change history).
// Used by: fake.go, methods.go, methods_set.go and tests.
package jmapfake

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"time"

	"harbour/internal/mailsrc"
)

type mbox struct {
	id, name, parent, role string
	sort                   int
}

type email struct {
	id, blob, thread string
	seq              int
	raw              []byte
	boxes, kw        map[string]bool
	received         time.Time
	p                parsed
}

type logEntry struct {
	state int
	id    string
	kind  byte // 'c', 'u', 'd'
}

// Outgoing is a message submitted with EmailSubmission/set.
type Outgoing struct {
	From string
	Rcpt []string
	Raw  []byte
}

// Stored is a message as a test sees it.
type Stored struct {
	ID    string
	Raw   []byte
	Flags mailsrc.Flags
}

var defaultBoxes = []struct{ name, role string }{
	{"Inbox", "inbox"}, {"Drafts", "drafts"}, {"Sent", "sent"}, {"Archive", "archive"}, {"Trash", "trash"}, {"Junk", "junk"},
}

func (f *Fake) initStore() {
	for i, b := range defaultBoxes {
		f.mailboxes = append(f.mailboxes, &mbox{id: fmt.Sprintf("M%d", i+1), name: b.name, role: b.role, sort: i + 1})
	}
	f.nextBox = len(defaultBoxes) + 1
	f.blobs = map[string][]byte{}
	f.emails = map[string]*email{}
	f.identities = []string{f.Address}
	f.RefuseRcpt = map[string]bool{}
	f.minState, f.estate, f.mstate = 1, 1, 1
}

func (f *Fake) box(id string) *mbox {
	for _, m := range f.mailboxes {
		if m.id == id {
			return m
		}
	}
	return nil
}

func (f *Fake) roleBox(role string) *mbox {
	for _, m := range f.mailboxes {
		if m.role == role {
			return m
		}
	}
	return nil
}

// touch records a change to an email and tells the event streams. Callers hold f.mu.
func (f *Fake) touch(id string, kind byte) {
	f.estate++
	f.log = append(f.log, logEntry{state: f.estate, id: id, kind: kind})
	f.notify("Email", f.estate)
}

// notify sends a StateChange to every open event stream. Callers hold f.mu.
func (f *Fake) notify(typ string, n int) {
	for ch := range f.streams {
		select {
		case ch <- fmt.Sprintf(`{"@type":"StateChange","changed":{%q:{%q:"%s%d"}}}`, accountID, typ, strings.ToLower(typ[:1]), n):
		default:
		}
	}
}

func (f *Fake) newEmail(raw []byte, boxes, kw map[string]bool, at time.Time) *email {
	f.seq++
	id := fmt.Sprintf("E%d", f.seq)
	p := parse(raw)
	root := id
	switch {
	case len(p.References) > 0:
		root = p.References[0]
	case len(p.InReplyTo) > 0:
		root = p.InReplyTo[0]
	case len(p.MessageID) > 0:
		root = p.MessageID[0]
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(root))
	e := &email{id: id, blob: "B" + id, thread: fmt.Sprintf("T%x", h.Sum64()), seq: f.seq, raw: bytes.Clone(raw), boxes: boxes, kw: kw, received: at.UTC().Truncate(time.Second), p: p}
	f.emails[id] = e
	f.blobs[e.blob] = e.raw
	f.touch(id, 'c')
	return e
}

func keywords(fl mailsrc.Flags) map[string]bool {
	kw := map[string]bool{}
	for name, on := range map[string]bool{"$seen": fl.Seen, "$flagged": fl.Flagged, "$answered": fl.Answered, "$draft": fl.Draft} {
		if on {
			kw[name] = true
		}
	}
	return kw
}

func flagsOf(kw map[string]bool) mailsrc.Flags {
	return mailsrc.Flags{Seen: kw["$seen"], Flagged: kw["$flagged"], Answered: kw["$answered"], Draft: kw["$draft"]}
}

// sorted returns the emails in arrival order.
func (f *Fake) sorted() []*email {
	out := make([]*email, 0, len(f.emails))
	for _, e := range f.emails {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b *email) int {
		if c := a.received.Compare(b.received); c != 0 {
			return c
		}
		return a.seq - b.seq
	})
	return out
}

// Deliver puts a message into the mailbox with that role (as mail arriving) and returns its id.
func (f *Fake) Deliver(role string, raw []byte, flags mailsrc.Flags) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := f.roleBox(role)
	if m == nil {
		f.t.Fatalf("jmapfake: no mailbox with role %q", role)
	}
	return f.newEmail(raw, map[string]bool{m.id: true}, keywords(flags), time.Now()).id
}

// Expunge destroys a message.
func (f *Fake) Expunge(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.emails[id]; e != nil {
		delete(f.emails, id)
		delete(f.blobs, e.blob)
		f.touch(id, 'd')
	}
}

// SetFlags replaces a message's flags.
func (f *Fake) SetFlags(id string, flags mailsrc.Flags) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.emails[id]; e != nil {
		e.kw = keywords(flags)
		f.touch(id, 'u')
	}
}

// Flags returns a message's flags (ok false when it is not there).
func (f *Fake) Flags(id string) (mailsrc.Flags, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.emails[id]; e != nil {
		return flagsOf(e.kw), true
	}
	return mailsrc.Flags{}, false
}

// Messages lists what a mailbox (by role) holds, oldest first.
func (f *Fake) Messages(role string) []Stored {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := f.roleBox(role)
	var out []Stored
	for _, e := range f.sorted() {
		if m != nil && e.boxes[m.id] {
			out = append(out, Stored{ID: e.id, Raw: bytes.Clone(e.raw), Flags: flagsOf(e.kw)})
		}
	}
	return out
}

// Count is the number of messages in the mailbox with that role.
func (f *Fake) Count(role string) int { return len(f.Messages(role)) }

// ForgetChanges makes every state a client holds unusable: Email/changes answers cannotCalculateChanges, as a server
// does that has pruned its history.
func (f *Fake) ForgetChanges() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.estate++
	f.minState = f.estate
	f.log = nil
	f.notify("Email", f.estate)
}

// Outgoing returns the messages submitted so far.
func (f *Fake) Outgoing() []Outgoing {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.outgoing)
}

// RefuseRecipient makes a submission to the address fail.
func (f *Fake) RefuseRecipient(addr string) {
	f.mu.Lock()
	f.RefuseRcpt[strings.ToLower(addr)] = true
	f.mu.Unlock()
}

// AddIdentity lets the user send as another address ("*@domain" for any address of a domain).
func (f *Fake) AddIdentity(addr string) {
	f.mu.Lock()
	f.identities = append(f.identities, addr)
	f.mu.Unlock()
}

// Calls lists the API methods called so far, in order.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

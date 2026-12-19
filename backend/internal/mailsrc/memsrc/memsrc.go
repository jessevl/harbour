// @file memsrc.go
// @description The in-memory mail provider: a Box of folders and messages over Go maps with IMAP's change semantics (UIDs per folder, UIDVALIDITY, a modseq per change), the helpers tests use to change it, and Dialers that sign in to it. HARBOUR_FAKE=1 and fast unit tests use it instead of a server.
// Used by: internal/seed (the fake household's mailboxes), internal/server (HARBOUR_FAKE wiring), tests of internal/mail.
//
// A Box is one account's whole mail. Dialers hands out Sources and Senders by sign-in, so a wrong password is an
// ErrAuth as with a real server. Tests change the mailbox through the Box (Deliver, Expunge, SetFailing, ...).
package memsrc

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"harbour/internal/mailsrc"
)

type message struct {
	uid     uint32
	raw     []byte
	flags   mailsrc.Flags
	modseq  uint64
	arrived time.Time
}

type folder struct {
	path, role  string
	uidValidity uint32
	nextUID     uint32
	modseq      uint64
	msgs        []*message
}

// Outgoing is a message handed to the Sender.
type Outgoing struct {
	From string
	Rcpt []string
	Raw  []byte
}

// Box is one account's mailbox set.
type Box struct {
	Address, Password string

	mu       sync.Mutex
	folders  []*folder
	outgoing []Outgoing
	failing  error
	refuse   map[string]bool
	wake     map[chan struct{}]struct{}

	folderFail map[string]error        // a folder whose Sync fails
	watchFail  error                   // Watch fails at once
	drops      map[chan error]struct{} // one per running Watch: an error sent ends it
	syncs      map[string]int          // Sync calls per folder
	fetches    map[string]int          // Fetch calls per message id
}

// New makes a box with the usual folders (INBOX, Sent, Drafts, Archive, Trash, Junk).
func New(address, password string) *Box {
	b := &Box{Address: address, Password: password, refuse: map[string]bool{}, wake: map[chan struct{}]struct{}{},
		folderFail: map[string]error{}, drops: map[chan error]struct{}{}, syncs: map[string]int{}, fetches: map[string]int{}}
	for _, f := range []struct{ path, role string }{
		{"INBOX", mailsrc.RoleInbox}, {"Sent", mailsrc.RoleSent}, {"Drafts", mailsrc.RoleDrafts},
		{"Archive", mailsrc.RoleArchive}, {"Trash", mailsrc.RoleTrash}, {"Junk", mailsrc.RoleJunk},
	} {
		b.folders = append(b.folders, &folder{path: f.path, role: f.role, uidValidity: 1, nextUID: 1})
	}
	return b
}

func (b *Box) find(path string) *folder {
	for _, f := range b.folders {
		if f.path == path {
			return f
		}
	}
	return nil
}

func (f *folder) info() mailsrc.Folder {
	name := f.path
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return mailsrc.Folder{ID: f.path, Path: f.path, Name: name, Role: f.role, UIDValidity: f.uidValidity, UIDNext: f.nextUID, HighestModseq: f.modseq, Total: len(f.msgs)}
}

func id(f *folder, uid uint32) string { return fmt.Sprintf("%d:%d", f.uidValidity, uid) }

func (f *folder) byID(want string) (*message, error) {
	a, b, ok := strings.Cut(want, ":")
	uv, err1 := strconv.ParseUint(a, 10, 32)
	uid, err2 := strconv.ParseUint(b, 10, 32)
	if !ok || err1 != nil || err2 != nil || uint32(uv) != f.uidValidity {
		return nil, fmt.Errorf("%w: message %s is not in %s", mailsrc.ErrProtocol, want, f.path)
	}
	for _, m := range f.msgs {
		if m.uid == uint32(uid) {
			return m, nil
		}
	}
	return nil, fmt.Errorf("%w: message %s is no longer in %s", mailsrc.ErrProtocol, want, f.path)
}

// notify wakes every Watch. Callers hold b.mu.
func (b *Box) notify() {
	for ch := range b.wake {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (b *Box) add(f *folder, raw []byte, flags mailsrc.Flags, at time.Time) *message {
	f.modseq++
	m := &message{uid: f.nextUID, raw: bytes.Clone(raw), flags: flags, modseq: f.modseq, arrived: at}
	f.nextUID++
	f.msgs = append(f.msgs, m)
	b.notify()
	return m
}

// Deliver puts a message into a folder (as mail arriving) and returns its id. It creates the folder if it is new.
func (b *Box) Deliver(path string, raw []byte, flags mailsrc.Flags) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	f := b.find(path)
	if f == nil {
		f = &folder{path: path, uidValidity: 1, nextUID: 1}
		b.folders = append(b.folders, f)
	}
	return id(f, b.add(f, raw, flags, time.Now()).uid)
}

// Expunge removes messages by id, as the provider side deleting them.
func (b *Box) Expunge(path string, ids ...string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if f := b.find(path); f != nil {
		b.remove(f, ids)
	}
}

func (b *Box) remove(f *folder, ids []string) {
	for _, want := range ids {
		if m, err := f.byID(want); err == nil {
			f.msgs = slices.DeleteFunc(f.msgs, func(x *message) bool { return x == m })
		}
	}
	f.modseq++
	b.notify()
}

// Recreate empties a folder and gives it a new UIDVALIDITY.
func (b *Box) Recreate(path string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if f := b.find(path); f != nil {
		f.uidValidity++
		f.nextUID, f.msgs = 1, nil
		b.notify()
	}
}

// Flags returns the flags of a message (ok false when it is not there).
func (b *Box) Flags(path, msgID string) (mailsrc.Flags, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if f := b.find(path); f != nil {
		if m, err := f.byID(msgID); err == nil {
			return m.flags, true
		}
	}
	return mailsrc.Flags{}, false
}

// Count returns the number of messages in a folder.
func (b *Box) Count(path string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if f := b.find(path); f != nil {
		return len(f.msgs)
	}
	return 0
}

// HasFolder reports whether the box has a folder at path.
func (b *Box) HasFolder(path string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.find(path) != nil
}

// SetFailing makes every Source and Sender call return err until it is called with nil (a provider that is down).
func (b *Box) SetFailing(err error) {
	b.mu.Lock()
	b.failing = err
	b.mu.Unlock()
}

// FailFolder makes Sync of one folder return err until it is called with nil (a folder the server will not open).
func (b *Box) FailFolder(path string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err == nil {
		delete(b.folderFail, path)
		return
	}
	b.folderFail[path] = err
}

// DropWatches ends every running Watch with err, as a server or the network closing an IDLE connection.
func (b *Box) DropWatches(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.drops {
		select {
		case ch <- err:
		default:
		}
	}
}

// FailWatch makes Watch return err at once until it is called with nil (a server that refuses to watch).
func (b *Box) FailWatch(err error) {
	b.mu.Lock()
	b.watchFail = err
	b.mu.Unlock()
}

// Watching returns how many Watch calls are running.
func (b *Box) Watching() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.drops)
}

// Syncs returns how often a folder was synced.
func (b *Box) Syncs(path string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.syncs[path]
}

// Fetches returns how often a message was fetched.
func (b *Box) Fetches(msgID string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.fetches[msgID]
}

// RefuseRecipient makes Send fail for an address.
func (b *Box) RefuseRecipient(addr string) {
	b.mu.Lock()
	b.refuse[strings.ToLower(addr)] = true
	b.mu.Unlock()
}

// Outgoing returns the messages sent so far.
func (b *Box) Outgoing() []Outgoing {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.outgoing)
}

// Dialers returns dialers that sign in to one of the boxes by address and password.
func Dialers(boxes ...*Box) mailsrc.Dialers {
	pick := func(a mailsrc.Account) (*Box, error) {
		for _, b := range boxes {
			if strings.EqualFold(b.Address, a.Address) || (a.Username != "" && strings.EqualFold(b.Address, a.Username)) {
				if a.Password != b.Password {
					return nil, fmt.Errorf("%w: wrong password", mailsrc.ErrAuth)
				}
				return b, nil
			}
		}
		return nil, fmt.Errorf("%w: no such account", mailsrc.ErrAuth)
	}
	return mailsrc.Dialers{
		IMAP: func(_ context.Context, a mailsrc.Account) (mailsrc.Source, error) {
			b, err := pick(a)
			if err != nil {
				return nil, err
			}
			return &Source{b: b}, b.check()
		},
		SMTP: func(_ context.Context, a mailsrc.Account) (mailsrc.Sender, error) {
			b, err := pick(a)
			if err != nil {
				return nil, err
			}
			return &Sender{b: b}, b.check()
		},
	}
}

func (b *Box) check() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.failing
}

// SetFlags replaces the flags of a message, as the provider side changing them.
func (b *Box) SetFlags(path, msgID string, flags mailsrc.Flags) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if f := b.find(path); f != nil {
		if m, err := f.byID(msgID); err == nil {
			f.modseq++
			m.flags, m.modseq = flags, f.modseq
			b.notify()
		}
	}
}

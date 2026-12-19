// @file mailsrc.go
// @description The provider interface of mail: Source (reading and changing a mailbox), Sender (submitting a message) and the types they share. The adapters (imap, smtp, later jmap) and the in-memory source implement it; package mail only sees these interfaces.
// Used by: internal/mail, internal/mailsrc/*, internal/seed.
//
// The provider is the truth for mail: a Source never remembers a message, and everything it returns can be
// fetched again. Errors a person must see map to the `reason` of docs/api/mail.md through Reason.
package mailsrc

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// The reasons a connection or sign-in fails. They are wrapped with detail; test with errors.Is.
var (
	ErrAuth     = errors.New("mailsrc: sign-in refused")
	ErrTLS      = errors.New("mailsrc: secure connection failed")
	ErrConnect  = errors.New("mailsrc: cannot connect")
	ErrTimeout  = errors.New("mailsrc: timed out")
	ErrProtocol = errors.New("mailsrc: unexpected answer")
	// ErrNoWatch is returned by Watch when the server offers no way to wait for changes (no IDLE, no push).
	ErrNoWatch = errors.New("mailsrc: watching is not offered")
	// ErrRejected is wrapped by a Send that the server refused (a recipient or the data); see RejectedError.
	ErrRejected = errors.New("mailsrc: message refused")
)

// RejectedError says which recipient (or "" for the data) a server refused.
type RejectedError struct {
	Address string
	Detail  string
}

func (e *RejectedError) Error() string {
	if e.Address != "" {
		return fmt.Sprintf("%s: %s", e.Address, e.Detail)
	}
	return e.Detail
}

// Unwrap lets errors.Is(err, ErrRejected) hold.
func (e *RejectedError) Unwrap() error { return ErrRejected }

// Reason maps an error to the `reason` field of docs/api/mail.md: auth, tls, timeout, connect or protocol.
func Reason(err error) string {
	switch {
	case errors.Is(err, ErrAuth):
		return "auth"
	case errors.Is(err, ErrTLS):
		return "tls"
	case errors.Is(err, ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, ErrConnect):
		return "connect"
	default:
		return "protocol"
	}
}

// Security of a connection.
const (
	SecurityTLS      = "tls"
	SecuritySTARTTLS = "starttls"
	SecurityNone     = "none"
)

// Endpoint is a server address.
type Endpoint struct {
	Host     string
	Port     int
	Security string // tls, starttls, none
}

// Account is what a Source needs to sign in. The password is opened from its seal just before the call and kept nowhere.
type Account struct {
	Address, Username, Password string
	IMAP, SMTP                  Endpoint
	JMAPURL                     string
	LAN                         bool                                      // the admin allowed these hosts on the local network (netguard)
	Token                       func(ctx context.Context) (string, error) // XOAUTH2; nil means password
}

// Hosts lists the hosts of the account, for netguard's allow list when LAN is set.
func (a Account) Hosts() []string {
	var hosts []string
	for _, h := range []string{a.IMAP.Host, a.SMTP.Host} {
		if h != "" {
			hosts = append(hosts, h)
		}
	}
	if u, err := url.Parse(a.JMAPURL); err == nil && u.Hostname() != "" {
		hosts = append(hosts, u.Hostname())
	}
	return hosts
}

// Folder roles.
const (
	RoleInbox   = "inbox"
	RoleArchive = "archive"
	RoleSent    = "sent"
	RoleDrafts  = "drafts"
	RoleTrash   = "trash"
	RoleJunk    = "junk"
	RoleSnoozed = "snoozed" // the snooze folder: JMAP role snoozed, or a folder named Snoozed
)

// Folder is a mailbox at the provider.
type Folder struct {
	ID, Path, Name, Role string // role: inbox, archive, sent, drafts, trash, junk, ""
	UIDValidity, UIDNext uint32
	HighestModseq        uint64
	Total                int
}

// Address is a name and an e-mail address.
type Address struct{ Name, Email string }

// Flags are the flags Harbour reads and writes.
type Flags struct{ Seen, Flagged, Answered, Draft bool }

// Envelope is what the index keeps of a message.
type Envelope struct {
	ID                   string // IMAP: "<uidvalidity>:<uid>"; JMAP: the email id
	UID                  uint32
	ThreadID             string // JMAP only
	MessageID, InReplyTo string
	References           []string
	From                 Address
	To, Cc, ReplyTo      []Address
	Subject              string
	Date                 time.Time
	Flags                Flags
	Size                 int64
	HasAttachments       bool
	Calendar             string            // the iMIP method when there is a text/calendar part, else ""
	Headers              map[string]string // List-Id, List-Unsubscribe, Precedence, Auto-Submitted
	Preview              string            // JMAP preview; IMAP: "" (the snippet comes from the cache)
}

// SyncState is where a folder's sync stands. The zero value means "from the start".
type SyncState struct {
	UIDValidity   uint32
	LastUID       uint32
	HighestModseq uint64
	JMAPState     string
	// Known lists the ids the caller holds for the folder. Sync reports those that are no longer at the provider as
	// Gone; with nil it reports none (the caller cannot say what it has).
	Known []string
}

// FlagChange is a message whose flags changed.
type FlagChange struct {
	ID    string
	Flags Flags
}

// Changes is what changed in a folder since a SyncState.
type Changes struct {
	State SyncState
	Reset bool // UIDVALIDITY changed or the JMAP state is too old: the folder's index is rebuilt
	New   []Envelope
	// Flags are messages whose flags changed. A server without CONDSTORE cannot say what changed, so it lists the
	// current flags of the most recent messages, and the caller applies those that differ from its index.
	Flags []FlagChange
	Gone  []string
}

// Source reads and changes one account's mailboxes. A Source is safe for use by one goroutine at a time, except Watch,
// which uses a connection of its own.
type Source interface {
	Folders(ctx context.Context) ([]Folder, error)
	// Sync lists what changed in a folder since `since` (all of it when since is zero), limited to messages after
	// `window` and to `limit` new messages per call (0 means no limit); State.LastUID tells where the next call goes on.
	Sync(ctx context.Context, f Folder, since SyncState, window time.Time, limit int) (Changes, error)
	Fetch(ctx context.Context, f Folder, id string) ([]byte, error) // the whole RFC 5322 message, without setting \Seen
	SetFlags(ctx context.Context, f Folder, ids []string, set, clear Flags) error
	Move(ctx context.Context, from Folder, ids []string, to Folder) (map[string]string, error) // old id to new id when known
	Append(ctx context.Context, f Folder, raw []byte, flags Flags) (string, error)
	Delete(ctx context.Context, f Folder, ids []string) error // for good
	// MarkAllSeen sets \Seen on every unread message of f, however many the provider holds (not only those indexed).
	MarkAllSeen(ctx context.Context, f Folder) error
	// Empty deletes every message of f for good and returns how many went.
	Empty(ctx context.Context, f Folder) (int, error)
	CreateFolder(ctx context.Context, name, parent string) (Folder, error)
	// RenameFolder gives a folder a new name under the same parent and returns it as the provider now lists it.
	RenameFolder(ctx context.Context, f Folder, name string) (Folder, error)
	// DeleteFolder removes a folder at the provider, with the mail in it.
	DeleteFolder(ctx context.Context, f Folder) error
	// Search finds messages in the folders that match every part of the query that is set.
	Search(ctx context.Context, fs []Folder, q Query) ([]Envelope, error)
	// Watch blocks until ctx ends, calling changed when the folder changes (IMAP IDLE, JMAP push). ErrNoWatch when not offered.
	Watch(ctx context.Context, f Folder, changed func()) error
	Close() error
}

// Identity is an address the provider lets the account send from (a JMAP Identity).
type Identity struct {
	Email string
	Name  string
}

// IdentityLister is implemented by a Source that knows the addresses the account may send from (JMAP).
type IdentityLister interface {
	Identities(ctx context.Context) ([]Identity, error)
}

// Sender submits a message.
type Sender interface {
	Send(ctx context.Context, from string, rcpt []string, raw []byte) error
	Close() error
}

// Dialers open the connections of an account; package server passes the real ones in, HARBOUR_FAKE=1 the in-memory ones.
type Dialers struct {
	IMAP func(ctx context.Context, a Account) (Source, error)
	SMTP func(ctx context.Context, a Account) (Sender, error)
	JMAP func(ctx context.Context, a Account) (Source, Sender, error)
}

// Query is what Source.Search looks for; every part that is set must match. At least one part is set.
type Query struct {
	Text          string    // words in the message (all of them)
	From          string    // an address, or part of one, in the From header
	To            string    // an address, or part of one, in the To or Cc header
	HasAttachment bool      // only messages with an attachment
	After         time.Time // received at or after (zero: no bound); IMAP compares whole days only
	Before        time.Time // received before (zero: no bound); IMAP compares whole days only
	Unread        bool      // only messages without \Seen
	Flagged       bool      // only messages with \Flagged (the star)
}

// Empty reports whether nothing is asked for.
func (q Query) Empty() bool {
	return strings.TrimSpace(q.Text) == "" && strings.TrimSpace(q.From) == "" && strings.TrimSpace(q.To) == "" && !q.HasAttachment &&
		q.After.IsZero() && q.Before.IsZero() && !q.Unread && !q.Flagged
}

// RoleByName reads the common names in both languages. Only top-level looking names count: "Sent" but not "Sent items 2019".
func RoleByName(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "archive", "archief", "archived":
		return RoleArchive
	case "sent", "sent items", "sent mail", "verzonden", "verzonden items", "verzonden berichten":
		return RoleSent
	case "drafts", "draft", "concepten", "concept":
		return RoleDrafts
	case "trash", "deleted items", "deleted messages", "prullenbak", "verwijderde items":
		return RoleTrash
	case "snoozed":
		return RoleSnoozed
	case "junk", "junk e-mail", "junk email", "spam", "ongewenst", "ongewenste e-mail":
		return RoleJunk
	}
	return ""
}

// IsCalendarFile says whether a part is a calendar file: the type text/calendar, or a generic type (application/octet-stream,
// text/plain) that a mailer gave a name ending in .ics.
func IsCalendarFile(mediaType, filename string) bool {
	mt := strings.ToLower(strings.TrimSpace(mediaType))
	if strings.HasPrefix(mt, "text/calendar") {
		return true
	}
	return (mt == "application/octet-stream" || strings.HasPrefix(mt, "text/plain")) && strings.HasSuffix(strings.ToLower(strings.TrimSpace(filename)), ".ics")
}

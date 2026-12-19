// @file connectors.go
// @description Package connectors owns docs/api/connectors.md: the Provider interface, the Registry that keeps connectors, the errors providers return and the sealed tokens a connection holds. The sync loop (sync.go), live-only mode (live.go), Move into Harbour (move.go), Disconnect (disconnect.go), states (state.go), routes and jobs build on it.
// Used by: internal/server (wiring), internal/seed (the fake household's work feed), internal/mail (through mail.TokenSource), providers (connectors/icsfeed, later msgraph, google, icloud).
//
// A connector is one row per provider account; its calendars and address books are ordinary dav_collections of the
// owner with `connector` set, so visibility, DAV, search and the range work on them unchanged. Remote ids,
// versions and cursors live in side tables, never in the stored text. Only calling out: every provider is
// polled, nothing calls Harbour back, and every request goes through netguard (or, with HARBOUR_FAKE=1, through the
// in-process fakes that answer for the providers' real host names).
package connectors

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/secrets"
	"harbour/internal/visibility"
)

// Provider is one kind of connection. The framework owns scheduling, storage, states and conflicts; a provider only
// talks to its service and maps objects to iCalendar and vCard text.
type Provider interface {
	// Name is the provider's key: "microsoft", "google", "icloud", "caldav" or "ics".
	Name() string
	// Collections lists the provider's calendars and address books.
	Collections(ctx context.Context, c *Conn) ([]Remote, error)
	// Pull returns what changed in a collection since the cursor ("" lists everything). ErrCursorExpired makes the
	// caller list in full.
	Pull(ctx context.Context, c *Conn, r Remote, cursor string) (PullResult, error)
	// Push sends one local change. ErrPreconditionRemote answers a stale IfVersion.
	Push(ctx context.Context, c *Conn, r Remote, op PushOp) (remoteID, version string, err error)
	// Revoke ends the grant where the provider allows it.
	Revoke(ctx context.Context, c *Conn) (RevokeResult, error)
}

// Remote is a calendar or address book at the provider.
type Remote struct {
	ID, Kind, Name, Hue string // Kind: "calendar" or "addressbook"
	Primary             bool
}

// Change is one object that changed at the provider. Data is iCalendar or vCard text, already mapped.
type Change struct {
	RemoteID, Version string
	Deleted           bool
	Data              []byte
}

// PullResult is what Pull found. Full says Changes is every object of the collection (a listing, or a feed): whatever is
// stored and not in it is deleted. NotModified says nothing changed (a 304). Status is the HTTP status for the history
// of providers that have one. Feed carries what a feed learned about itself.
type PullResult struct {
	Changes     []Change
	Cursor      string
	Full        bool
	NotModified bool
	Status      int
	Feed        *FeedInfo
}

// FeedInfo is what an ICS feed says about itself.
type FeedInfo struct {
	SuggestedEvery string // "5m", "15m", "30m", "1h", "3h", "1d" or ""
	Details        string // "all" or "busy"
}

// PushOp is one local change to send: Kind is create, update or delete.
type PushOp struct {
	Kind, RemoteID, IfVersion string
	Data                      []byte
}

// RevokeResult says where the person finishes ending a grant.
type RevokeResult string

// The answers of Revoke (and of Disconnect's data.revoke).
const (
	RevokedAtProvider RevokeResult = "at-provider"
	ForgetOnly        RevokeResult = "forget-only"
	NotNeeded         RevokeResult = "not-needed"
)

// Errors providers return; the framework turns them into states (state.go).
var (
	// ErrRevoked: the provider refused the credentials. The connector becomes `revoked` at once.
	ErrRevoked = errors.New("connectors: credentials refused")
	// ErrUnreachable: the provider did not answer or answered 5xx. Counted; three in a row make the connector `failing`.
	ErrUnreachable = errors.New("connectors: provider unreachable")
	// ErrCursorExpired: the cursor is gone (Graph 410, Google 410, a DAV sync token); list in full.
	ErrCursorExpired = errors.New("connectors: cursor expired")
	// ErrPreconditionRemote: the provider answered 412 to a push; it changed in between and the next pull brings it.
	ErrPreconditionRemote = errors.New("connectors: the provider's version changed")
	// ErrTooLarge: a feed over 10 MiB (413 from the API).
	ErrTooLarge = errors.New("connectors: the feed is over 10 MiB")
	// ErrNotCalendar: the link does not give a calendar (422).
	ErrNotCalendar = errors.New("connectors: the link does not give a calendar")
	// ErrTooMany: more than 20,000 objects in one collection.
	ErrTooMany = errors.New("connectors: too many events to copy")
	// ErrIncomplete: the answer is not all of it (a feed cut off before END:VCALENDAR, a full listing that came back empty
	// while Harbour holds the collection's objects). The check fails and the stored copy stays as it was.
	ErrIncomplete = errors.New("connectors: the provider's answer was incomplete")
	// ErrLinkBroken: a feed's link answers 401, 403, 404 or 410 (a bot check, a redeploy, a link that was replaced). The
	// check fails and the polling goes on with backoff; after a day of it the words say the link no longer works.
	ErrLinkBroken = errors.New("connectors: the link does not give the calendar")
)

// ErrUnmappable: the provider's mapping cannot turn a stored object into the provider's format. Pushing it again fails
// the same way, so it is set aside like a refusal (pullpush.go).
var ErrUnmappable = errors.New("connectors: the object cannot be mapped to the provider's format")

// Unmappable marks a mapping failure of one object (the cause stays in the chain).
func Unmappable(err error) error { return fmt.Errorf("%w: %w", ErrUnmappable, err) }

// RefusedError is a provider's lasting refusal of one object: a 4xx other than 401, 412 and 429 (Google's
// forbiddenForNonOrganizer for an event one was invited to, a 403 on a read-only calendar, a 400 for an object it will not
// take). Sending the same object again gets the same answer, so a push that gets it is set aside (pullpush.go). Reason is
// the provider's short reason code, which is safe to keep in the history; its message is never kept.
type RefusedError struct {
	Status int
	Reason string
}

func (e *RefusedError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("connectors: the provider refused the object (%d %s)", e.Status, e.Reason)
	}
	return fmt.Sprintf("connectors: the provider refused the object (%d)", e.Status)
}

// Refused returns a RefusedError for a status that is a lasting refusal of one object, else nil: a 4xx other than 401,
// 404, 410, 412 and 429 (those have meanings of their own: credentials, gone, a stale version, a rate limit).
func Refused(status int, reason string) error {
	switch {
	case status < 400 || status > 499:
		return nil
	case status == 401, status == 404, status == 410, status == 412, status == 429:
		return nil
	}
	return &RefusedError{Status: status, Reason: safeReason(reason)}
}

// safeReason keeps a reason code to the characters a code has, and short: it is shown in the history.
func safeReason(s string) string {
	var b strings.Builder
	for _, c := range s {
		if b.Len() >= 80 {
			break
		}
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("_.,-", c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// RateLimitedError is a 429 with the time to wait.
type RateLimitedError struct{ After time.Duration }

func (e *RateLimitedError) Error() string { return "connectors: rate limited by the provider" }

// Conn is a connector opened for one run: its tokens are opened from the sealed column and never logged.
type Conn struct {
	ID, User, Provider, Account string
	Tokens                      *Tokens
	HTTP                        *http.Client
	Now                         func() time.Time
}

// Tokens is what a connection signs in with. It is sealed as JSON; a provider that refreshes a token changes it and the
// framework stores it back when Dirty is set.
type Tokens struct {
	Refresh  string            `json:"refresh,omitempty"`
	Access   map[string]Access `json:"access,omitempty"` // by resource ("graph", "outlook", "google")
	Password string            `json:"password,omitempty"`
	URL      string            `json:"url,omitempty"` // an ICS feed's link: a capability, so sealed
	Extra    map[string]string `json:"extra,omitempty"`

	dirty bool
}

// Access is an access token with its expiry.
type Access struct {
	Token   string    `json:"token"`
	Expires time.Time `json:"expires"`
}

// MarkDirty says the tokens changed and must be stored again.
func (t *Tokens) MarkDirty() { t.dirty = true }

// Dirty reports whether MarkDirty was called.
func (t *Tokens) Dirty() bool { return t.dirty }

// Options configure a Registry.
type Options struct {
	// Transport replaces the network: with HARBOUR_FAKE=1 and in tests it is the in-process fakes. Nil uses netguard.
	Transport http.RoundTripper
	// Now is the clock (a fake in tests); nil is time.Now.
	Now func() time.Time
	// OnProgress hears about the progress of a Move (done of total); tests use it. Nil is fine.
	OnProgress func(connector string, done, total int)
}

// MailAccounts is what connectors needs of mail to end an account (Disconnect). Creating the account a sign-in sets up is the optional MailCreator (mailspec.go); both are implemented by connectors/mailbridge.
type MailAccounts interface {
	Disconnect(ctx context.Context, accountID string) error
}

// Registry keeps the providers and does the work of the framework.
type Registry struct {
	app   core.App
	store *calstore.Store
	vis   *visibility.Service
	opts  Options
	live  *Live

	mu        sync.Mutex
	providers map[string]Provider
	mail      MailAccounts
	locks     map[string]*sync.Mutex // per connector: one run at a time
	moving    map[string]*Moving
	runs      map[string]int
	running   map[string]bool // a check is running: the state reads syncing without a row write
	pulling   map[string]int  // collections the connector itself is writing: the notifier must not queue a push for them
}

// New returns a registry. The sealed-secret box is the app's own.
func New(app core.App, store *calstore.Store, vis *visibility.Service, opts Options) *Registry {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	r := &Registry{app: app, store: store, vis: vis, opts: opts, providers: map[string]Provider{},
		locks: map[string]*sync.Mutex{}, moving: map[string]*Moving{}, runs: map[string]int{},
		running: map[string]bool{}, pulling: map[string]int{}}
	r.live = newLive(r)
	return r
}

// Register adds a provider.
func (r *Registry) Register(p Provider) {
	r.mu.Lock()
	r.providers[p.Name()] = p
	r.mu.Unlock()
}

func (r *Registry) provider(name string) (Provider, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.providers[name]
	return p, ok
}

// SetMail plugs in mail so Disconnect can end the mail account of a connector.
func (r *Registry) SetMail(m MailAccounts) {
	r.mu.Lock()
	r.mail = m
	r.mu.Unlock()
}

// Live returns the live-only mode: register it as the computed and remote plug-in of kind "connector".
func (r *Registry) Live() *Live { return r.live }

// Now is the registry's clock.
func (r *Registry) Now() time.Time { return r.opts.Now() }

func (r *Registry) box() (*secrets.Box, error) { return secrets.ForApp(r.app) }

// lock serialises the runs of one connector (sync, move, mode changes, live writes).
func (r *Registry) lock(id string) func() {
	r.mu.Lock()
	m, ok := r.locks[id]
	if !ok {
		m = &sync.Mutex{}
		r.locks[id] = m
	}
	r.mu.Unlock()
	m.Lock()
	return m.Unlock
}

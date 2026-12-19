// @file calstore.go
// @description The store of CalDAV and CardDAV objects: types, errors, the plug-in interfaces (notifier, computed collections, rewriters) and the household settings it reads.
// Used by: internal/visibility, internal/calendar, internal/contacts, internal/dav, internal/calstore/live.
//
// The text of an object is the truth; calstore keeps it, its index columns, its ETag and the collection's change counter
// (modseq) consistent inside one transaction per write. It writes with SQL on app.DB(), never through the record API,
// because writes are a hot path; the tables are still PocketBase collections so migrations, types and the dev dashboard work.
// calstore never imports visibility, calendar or dav: computed collections and the term rewriter are plugged in at
// wiring time through the interfaces below.
package calstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore/ical"
	"harbour/internal/calstore/idx"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
)

// Index holds the columns kept beside an object's text; ContactKey is one email or phone key of a card.
type (
	Index      = idx.Index
	ContactKey = idx.ContactKey
)

// Collection is a calendar or an address book.
type Collection struct {
	ID, Owner, Kind, Component, Slug, Name, Hue, Description, Source, Computed, Connector, Remote string
	// AlarmTimed and AlarmDay are the default reminder of the calendar for events with a time and for all-day events: a duration trigger such as "-PT15M", or empty for none.
	AlarmTimed, AlarmDay            string
	Work, LeaveOut                  bool
	Order                           int
	Modseq, PurgedModseq, RuleEpoch int64
}

// Family reports whether the collection belongs to the family space.
func (c *Collection) Family() bool { return c.Owner == "" }

// RemoteKind is the `computed` kind of a live-only connector collection: it is served from memory, and writes go to the
// provider through a Remote (remote.go) instead of failing.
const RemoteKind = "connector"

// ReadOnly reports whether nobody writes the collection through calstore: computed collections with no remote to write
// through, and ICS feeds (only their connector writes them, with Via "connector"). DAV writes from people also go
// through visibility.CanWrite.
func (c *Collection) ReadOnly() bool {
	return (c.Source == "computed" && c.Computed != RemoteKind) || c.Source == "ics"
}

// Object is one stored object, or the tombstone of a deleted one.
type Object struct {
	ID, Collection, Href, UID, Component, ETag, Folder string
	Data                                               []byte // empty for tombstones
	Modseq                                             int64
	Deleted                                            bool
	Updated                                            time.Time
	Index                                              Index
}

// PutOptions say how a write is made.
type PutOptions struct {
	IfMatch, IfNoneMatch string
	Via                  string  // "dav", "api", "job" or "connector": the carry-over applies to "dav" and "connector"
	Actor                string  // user id, for the activity log
	Folder               *string // cards: set the folder in the same transaction
}

// PutResult describes what a write did.
type PutResult struct {
	Object    *Object
	Created   bool
	Rewritten bool // the stored bytes differ from the bytes sent (carry-over, term EXDATEs, line endings)
	Unchanged bool // the bytes equal what was stored; nothing written
}

// Notifier hears about committed writes. Changed and removed hold object ids.
type Notifier interface {
	Changed(collectionID string, modseq int64, changed, removed []string)
	Rules(collectionID string, ruleEpoch int64)
}

// Computed provides a collection that keeps no rows (meals, birthdays): its sync token is a hash of its inputs.
type Computed interface {
	Version(ctx context.Context, viewer string, c *Collection) (string, error)
	List(ctx context.Context, viewer string, c *Collection) ([]ComputedObject, error)
}

// ComputedObject is one object of a computed collection.
type ComputedObject struct {
	Href, UID, ETag string
	Data            []byte
	Index           Index
}

// Rewriter may change an object's tree before it is stored (the term EXDATEs). It reports whether it did.
type Rewriter func(ctx context.Context, c *Collection, root *contentline.Component) (changed bool, err error)

// Errors: handlers map them to statuses.
var (
	ErrNotFound     = errors.New("calstore: not found")
	ErrPrecondition = errors.New("calstore: precondition failed") // 412
	ErrReadOnly     = errors.New("calstore: the collection is read-only")
	ErrExists       = errors.New("calstore: already exists")
	// ErrRemoteUnavailable is a write to a live-only collection that the provider did not take: nothing was changed (503).
	ErrRemoteUnavailable = errors.New("calstore: the provider did not answer")
)

// InvalidError is a failed precondition of the stored text: 403 with the element over DAV, 400 over the API.
type InvalidError struct{ Precondition, Message string }

func (e *InvalidError) Error() string { return fmt.Sprintf("%s: %s", e.Precondition, e.Message) }

// UIDConflictError says another object of the collection already has the UID (no-uid-conflict).
type UIDConflictError struct{ Href string }

func (e *UIDConflictError) Error() string { return "calstore: the UID is used by " + e.Href }

// Store is the object store.
type Store struct {
	app core.App

	mu        sync.RWMutex
	notifier  Notifier
	computed  map[string]Computed
	remotes   map[string]Remote
	rewriters []Rewriter
}

// New returns a store over the app's database.
func New(app core.App) *Store {
	return &Store{app: app, computed: map[string]Computed{}, remotes: map[string]Remote{}}
}

// SetNotifier sets who hears about committed writes.
func (s *Store) SetNotifier(n Notifier) {
	s.mu.Lock()
	s.notifier = n
	s.mu.Unlock()
}

// RegisterComputed registers the provider of a computed collection by its `computed` kind ("meals", "birthdays").
func (s *Store) RegisterComputed(kind string, c Computed) {
	s.mu.Lock()
	s.computed[kind] = c
	s.mu.Unlock()
}

// ComputedFor returns the provider registered for a kind.
func (s *Store) ComputedFor(kind string) (Computed, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.computed[kind]
	return c, ok
}

// RegisterRewriter adds a rewriter that runs on every calendar write, after the carry-over.
func (s *Store) RegisterRewriter(r Rewriter) {
	s.mu.Lock()
	s.rewriters = append(s.rewriters, r)
	s.mu.Unlock()
}

func (s *Store) rewritersCopy() []Rewriter {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Rewriter(nil), s.rewriters...)
}

// event is a committed write to announce after the transaction.
type event struct {
	collection       string
	modseq           int64
	changed, removed []string
	rules            bool
	ruleEpoch        int64
}

func (s *Store) notify(events []event) {
	s.mu.RLock()
	n := s.notifier
	s.mu.RUnlock()
	if n == nil {
		return
	}
	for _, e := range events {
		if e.rules {
			n.Rules(e.collection, e.ruleEpoch)
		} else {
			n.Changed(e.collection, e.modseq, e.changed, e.removed)
		}
	}
}

// household returns the display zone and the phone region from the household row (UTC and NL without one).
func (s *Store) household(app core.App) (*time.Location, string) {
	var row struct {
		TimeZone string `db:"timeZone"`
		Settings string `db:"settings"`
	}
	loc, region := time.UTC, "NL"
	err := app.DB().NewQuery("SELECT timeZone, COALESCE(settings, '') AS settings FROM household LIMIT 1").One(&row)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			// A missing table or a locked database must not stop a write; the defaults are safe.
			return loc, region
		}
		return loc, region
	}
	if l, err := time.LoadLocation(row.TimeZone); err == nil && row.TimeZone != "" {
		loc = l
	}
	var settings struct {
		PhoneRegion string `json:"phoneRegion"`
	}
	if json.Unmarshal([]byte(row.Settings), &settings) == nil && settings.PhoneRegion != "" {
		region = settings.PhoneRegion
	}
	return loc, region
}

// mapInvalid turns the readers' errors into InvalidError.
func mapInvalid(err error) error {
	var ie *ical.InvalidError
	if errors.As(err, &ie) {
		return &InvalidError{Precondition: ie.Precondition, Message: ie.Message}
	}
	var ve *vcard.InvalidError
	if errors.As(err, &ve) {
		return &InvalidError{Precondition: ve.Precondition, Message: ve.Message}
	}
	return err
}

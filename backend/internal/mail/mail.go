// @file mail.go
// @description Package mail owns docs/api/mail.md: accounts (this file, access.go, accounts.go, routes_accounts.go), and in later packages the sync workers, the index, trays, reading, findings and sending. Service holds what they share: the app, the provider dialers, address discovery, the sealed-secret box and the configuration.
// Used by: internal/server (wiring), internal/seed (the fake household's accounts).
//
// `mail` never imports the protocol adapters: internal/server passes them in as mailsrc.Dialers, and HARBOUR_FAKE=1
// passes the in-memory ones. Mail at rest lives only in the mail cache and the sealed outbox; an account row
// holds the sealed password and the sync state, nothing of the mail itself.
package mail

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/compass"
	"harbour/internal/discover"
	"harbour/internal/household"
	"harbour/internal/logos"
	"harbour/internal/mailsrc"
	"harbour/internal/secrets"
)

// Discoverer finds the settings of an address; *discover.Discoverer implements it.
type Discoverer interface {
	Discover(ctx context.Context, address string) (discover.Settings, error)
}

// Observer is told about changes to accounts. The sync supervisor implements it: an account added,
// changed or deleted starts, restarts or stops its worker, and "sync now" wakes it.
type Observer interface {
	AccountChanged(id string)
	AccountDeleted(id string)
	SyncNow(id string)
}

// Config is the mail section of the environment.
type Config struct {
	// CacheGB caps the mail cache (HARBOUR_MAIL_CACHE_GB, default 2).
	CacheGB float64
	// Poll is how often folders other than the Inbox are polled (HARBOUR_MAIL_POLL, default 5 minutes).
	Poll time.Duration
	// CacheBytes overrides CacheGB when set (tests use a cap of a few kilobytes).
	CacheBytes int64
}

// ConfigFromEnv reads the configuration through getenv (os.Getenv in production). Malformed or non-positive values
// fall back to the defaults.
func ConfigFromEnv(getenv func(string) string) Config {
	c := Config{CacheGB: 2, Poll: 5 * time.Minute}
	if f, err := strconv.ParseFloat(strings.TrimSpace(getenv("HARBOUR_MAIL_CACHE_GB")), 64); err == nil && f > 0 {
		c.CacheGB = f
	}
	if d, err := time.ParseDuration(strings.TrimSpace(getenv("HARBOUR_MAIL_POLL"))); err == nil && d > 0 {
		c.Poll = d
	}
	return c
}

// Deps are the collaborators of a Service.
type Deps struct {
	// Dial opens the connections of an account; the real adapters, or the in-memory ones with HARBOUR_FAKE=1.
	Dial mailsrc.Dialers
	// Discover finds settings for an address.
	Discover Discoverer
	// Config is the mail configuration.
	Config Config
	// Box seals passwords; nil uses the app's own key (secrets.ForApp).
	Box *secrets.Box
	// Cards finds the Family-book card of a sender for classification; nil reads the Family book from the store.
	Cards Cards
	// ImageClient fetches remote images for the proxy; nil uses a netguard client (tests pass one that may reach httptest servers).
	ImageClient *http.Client
	// UnsubscribeClient makes the one-click unsubscribe call; nil uses a netguard client (tests pass one that may reach httptest servers).
	UnsubscribeClient *http.Client
	// LookupTXT answers the DNS lookups of the DKIM check; nil uses the system resolver, for public names only (tests pass fixed keys).
	LookupTXT func(ctx context.Context, name string) ([]string, error)
	// Logos answers the logos of organisation senders (GET /api/mail/logo/{domain}); nil answers none.
	Logos *logos.Service
}

// Service is the mail feature.
type Service struct {
	app          core.App
	deps         Deps
	observer     Observer
	cards        Cards
	pub          *publisher
	cache        *Cache
	hooks        hooks
	locks        sync.Map          // account id -> *sync.Mutex, see lockAccount
	fetching     sync.Map          // message id -> *rawCall, see MessageRaw
	cal          *calendar.Service // findings are compared with and accepted into it (SetCalendar)
	findingLocks sync.Map          // thread id -> *sync.Mutex, see threadLock
	notices      mailNotices       // new-mail notices and their folding windows (notify.go)
	draftLocks   sync.Map          // draft id -> *sync.Mutex, see draftLock
	publicURL    func() string     // the address links back to Harbour start with (SetPublicURL)
	ai           *compass.Service  // Compass, the suite's AI service (SetAI); nil without it
	aiw          *aiWorker         // asks Compass in the background (ai.go)

	threadDetail func(p *household.Person, t *core.Record, d *ThreadDetail)

	imgOnce   sync.Once // imageClient
	imgClient *http.Client
	imgURLs   imgLists // remote image URLs of messages recently read
	imgRate   imgRate  // 50 a second per user in a token

	homeMoves homeMoves // undo journals and the ledger of copies of "Move to Home mailbox"

	unsubOnce sync.Once // unsubClient
	unsubHTTP *http.Client
	unsubRate minuteRate // 10 a minute per person
}

// New makes a Service. The sealed-secret box is opened on first use when deps.Box is nil.
func New(app core.App, deps Deps) *Service {
	s := &Service{app: app, deps: deps, cards: deps.Cards, pub: newPublisher(app)}
	if s.cards == nil {
		s.cards = NewStoreCards(app)
	}
	s.cache = newCache(s)
	excludeCacheFromBackups(app)
	s.installFindings()
	return s
}

// SetObserver plugs in whoever keeps the accounts' workers.
func (s *Service) SetObserver(o Observer) { s.observer = o }

// box returns the box that seals passwords.
func (s *Service) box() (*secrets.Box, error) {
	if s.deps.Box != nil {
		return s.deps.Box, nil
	}
	return secrets.ForApp(s.app)
}

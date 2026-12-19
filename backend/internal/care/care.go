// @file care.go
// @description The care service: the store and API of docs/api/care.md over the pure engine (care/engine). It holds the interfaces to what lives elsewhere (prepared mails through mail's drafts, notifications through push, adults' busy events through calendar), so mail and push fill them without touching this package.
// Used by: internal/server (wiring), internal/seed (care.go), internal/family (CareToday, through Question).
//
// Care is changed through this package and nothing else (the care tables have no API rules). Nothing the engine computes
// is stored; only what people decide is: places, rules, overrides, closures, stored handoffs, marks, away days,
// and asks.
package care

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/care/model"
	"harbour/internal/visibility"
)

// DraftSpec is a prepared mail: the person reads it in Compose before it goes.
type DraftSpec struct {
	To      []string
	Subject string
	Body    string
}

// Drafts is what care needs of mail (mail's drafts). Until mail wires it, nil: the answer is a mailto link.
type Drafts interface {
	// CreateDraft makes a draft in the owner's mail account and returns its id.
	CreateDraft(ctx context.Context, owner string, d DraftSpec) (string, error)
	// HasAccount says whether the owner has a mail account to make a draft in.
	HasAccount(ctx context.Context, owner string) bool
}

// AnswerLinks are the two links of an ask sent by mail.
type AnswerLinks struct{ Yes, No string }

// Notification kinds.
const (
	NoticeAsk     = "ask"
	NoticeAnswer  = "answer"
	NoticeCheckIn = "checkin"
)

// Notification is what a person is told. Text is built from data already redacted for the recipient.
type Notification struct {
	Kind  string
	Title string
	Body  string
	URL   string
	Tag   string
	Ask   string
	From  string // the user the notice speaks for (mail goes from their account), empty for the Home mailbox
	Links *AnswerLinks
}

// Notifier tells a person by web push, else by e-mail (push). It returns how: "push", "mail" or "none".
type Notifier interface {
	Notify(ctx context.Context, userID string, n Notification) (via string, err error)
}

// BusyEvents gives the adults' events in a window at the viewer's level (calendar).
type BusyEvents interface {
	Busy(ctx context.Context, viewer *core.Record, from, to model.Date) ([]model.BusyEvent, error)
}

// Sent is one notification the stub recorded.
type Sent struct {
	User string
	N    Notification
}

// StubNotifier records notifications and delivers none ("none"): the stand-in until push is wired.
type StubNotifier struct {
	mu   sync.Mutex
	sent []Sent
}

// Notify records the notification.
func (s *StubNotifier) Notify(_ context.Context, userID string, n Notification) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, Sent{User: userID, N: n})
	return "none", nil
}

// Sent returns what was recorded so far.
func (s *StubNotifier) Sent() []Sent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Sent(nil), s.sent...)
}

// Deps are the collaborators of the service; every field is optional.
type Deps struct {
	Drafts    Drafts
	Notifier  Notifier
	Events    BusyEvents
	PublicURL func() string
	Now       func() time.Time
}

// Service is the care API.
type Service struct {
	app   core.App
	store *calstore.Store
	vis   *visibility.Service
	deps  Deps
	// planMu runs one sync of the plan's handoff events at a time (plansync.go).
	planMu sync.Mutex
	// lists keeps each viewer's Care calendar until its version moves (projection.go).
	listMu sync.Mutex
	lists  map[string]keptList
	// writes counts record writes to the tables the stamp covers (stamp.go).
	writes atomic.Uint64
}

// New creates the service.
func New(app core.App, store *calstore.Store, vis *visibility.Service, deps Deps) *Service {
	if deps.Notifier == nil {
		deps.Notifier = &StubNotifier{}
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.PublicURL == nil {
		deps.PublicURL = func() string { return "" }
	}
	s := &Service{app: app, store: store, vis: vis, deps: deps}
	watchWrites(app, &s.writes)
	return s
}

// SetDrafts plugs in mail's drafts; call it before the server starts.
func (s *Service) SetDrafts(d Drafts) { s.deps.Drafts = d }

// SetNotifier plugs in push; call it before the server starts.
func (s *Service) SetNotifier(n Notifier) { s.deps.Notifier = n }

// SetEvents plugs in the adults' busy events.
func (s *Service) SetEvents(b BusyEvents) { s.deps.Events = b }

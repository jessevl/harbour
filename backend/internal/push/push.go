// @file push.go
// @description Notifications to a person (docs/api/care.md "Notifications"): web push to each of their subscriptions (VAPID + aes128gcm, push/webpush), else an e-mail notice through the Mailer.
// Used by: internal/care (the Notifier adapter), internal/server (wiring, routes, jobs).
//
// push defines the Mailer it needs; mail's sender (compose and the outbox) implements it. Without it the
// server wires RecordingMailer, which records the notices and sends nothing, and Notify says "mail" only when a notice
// was handed to a Mailer that took it. Every send declares its exit (`PUSH <kind>`) and is built from text the caller
// already redacted for the recipient. Outbound HTTP goes through netguard (the endpoint must be public); in fake mode
// the fake push service answers instead (fakepush).
package push

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/netguard"
	"harbour/internal/visibility"
)

// ErrNoSender is what a Mailer returns when there is no mail account to send from: the notice is not sent.
var ErrNoSender = errors.New("push: no mail account to send from")

// Mailer sends an immediate notice by e-mail (no outbox, no Undo). fromUser is the person the notice speaks for (the
// asker); the implementation uses their mail account, else the Home mailbox.
type Mailer interface {
	SendNotice(ctx context.Context, fromUser, to, subject, text string) error
}

// Links are the answer links of an ask.
type Links struct{ Yes, No string }

// Action is a button of a notification: the worker opens URL when it is chosen.
type Action struct {
	Action string `json:"action"`
	Title  string `json:"title"`
	URL    string `json:"url"`
}

// Hidden is what a device that turned the preview off is shown instead of the title and body.
type Hidden struct{ Title, Body string }

// Notification is one thing a person is told.
type Notification struct {
	Kind    string // ask, answer, checkin, away, mail, reminder
	Title   string
	Body    string
	URL     string
	Tag     string
	From    string // the user the notice speaks for (mail's From)
	Urgent  bool   // Urgency: high (asks)
	Links   *Links
	Actions []Action
	// NoMail keeps the notice from falling back to e-mail when no device took it (new mail, reminders).
	NoMail bool
	// Account is the mail account a mail notice is about; a device may narrow its notices by account.
	Account string
	// Hidden replaces Title and Body on devices that turned the preview off (mail).
	Hidden *Hidden
}

// Options configure the service. Every field is optional.
type Options struct {
	Mailer  Mailer
	Public  func() string // the public URL, for the VAPID subject
	Client  *http.Client  // default: netguard's client; the fake push service in fake mode
	Address func(ctx context.Context, userID string) string
	// AllowHosts are the hosts a subscription endpoint may name without the public-address check (fake mode only).
	AllowHosts []string
	Now        func() time.Time
}

// Service is push.
type Service struct {
	app  core.App
	opts Options

	mu  sync.Mutex
	key *vapidKey
}

// New creates the service.
func New(app core.App, opts Options) *Service {
	if opts.Client == nil {
		opts.Client = netguard.NewClient(netguard.Options{Timeout: 15 * time.Second})
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Public == nil {
		opts.Public = func() string { return "" }
	}
	for _, kind := range []string{"ask", "answer", "checkin", "away", "mail", "reminder"} {
		visibility.Exit("PUSH " + kind)
	}
	return &Service{app: app, opts: opts}
}

// SetMailer plugs in mail's sender; call it before the server starts.
func (s *Service) SetMailer(m Mailer) { s.opts.Mailer = m }

// Notice is one e-mail notice the recorder took.
type Notice struct{ From, To, Subject, Text string }

// RecordingMailer records notices and sends none: the stand-in until mail's sender exists, and the fake
// outbox of tests. With NoSender set it answers ErrNoSender, like an account-less household.
type RecordingMailer struct {
	NoSender bool
	mu       sync.Mutex
	sent     []Notice
}

// SendNotice records the notice.
func (r *RecordingMailer) SendNotice(_ context.Context, from, to, subject, text string) error {
	if r.NoSender {
		return ErrNoSender
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, Notice{From: from, To: to, Subject: subject, Text: text})
	return nil
}

// Sent returns the recorded notices.
func (r *RecordingMailer) Sent() []Notice {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Notice(nil), r.sent...)
}

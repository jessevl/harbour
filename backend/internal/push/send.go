// @file send.go
// @description Notify: a notification to a person by web push to each subscription (a 404 or 410 deletes it, a 429 or 5xx is retried by the care-notify job), else by e-mail through the Mailer.
// Used by: internal/care (Notifier adapter), jobs.go (the retry).
//
// The payload is {"title","body","url","tag","kind","actions"?}, at most 3 KiB, built from text the caller redacted for the recipient. A subscription is sent only the kinds it chose (care, mail, reminder), mail only for the accounts it chose, and a mail notice without sender or subject when it turned the preview off.
// The answer is how the person was reached: "push", "mail" or "none".
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/push/webpush"
)

// Subscription is a stored endpoint of a person with what it chose to be told (kinds, the mail accounts, the preview).
type Subscription struct {
	ID       string `db:"id" json:"id"`
	User     string `db:"user" json:"-"`
	Endpoint string `db:"endpoint" json:"endpoint"`
	P256dh   string `db:"p256dh" json:"-"`
	Auth     string `db:"auth" json:"-"`
	Label    string `db:"label" json:"label"`
	LastUsed string `db:"lastUsedAt" json:"lastUsedAt"`
	Failures int    `db:"failures" json:"-"`
	Preview  bool   `db:"preview" json:"preview"`

	KindsJSON string   `db:"kinds" json:"-"`
	MailJSON  string   `db:"mailAccounts" json:"-"`
	Kinds     []string `db:"-" json:"kinds"`
	Accounts  []string `db:"-" json:"mailAccounts"`
}

// subCols reads a subscription; the JSON columns are NULL on rows made before migration 038a ran.
const subCols = "id, `user`, endpoint, p256dh, auth, label, lastUsedAt, failures, preview, COALESCE(kinds, '') AS kinds, COALESCE(mailAccounts, '') AS mailAccounts"

// decode fills Kinds and Accounts from the JSON columns; a row with no kinds keeps the care default.
func (sub *Subscription) decode() {
	sub.Kinds, sub.Accounts = nil, nil
	_ = json.Unmarshal([]byte(sub.KindsJSON), &sub.Kinds)
	_ = json.Unmarshal([]byte(sub.MailJSON), &sub.Accounts)
	if sub.Kinds == nil {
		sub.Kinds = []string{GroupCare}
	}
	if sub.Accounts == nil {
		sub.Accounts = []string{}
	}
}

type payload struct {
	Title   string   `json:"title"`
	Body    string   `json:"body"`
	URL     string   `json:"url"`
	Tag     string   `json:"tag"`
	Kind    string   `json:"kind"`
	Actions []Action `json:"actions,omitempty"`
}

// outcome of one send to one endpoint.
type outcome int

const (
	sent outcome = iota
	gone
	retry
	rejected
)

// Notify tells a person. Web push to every subscription that chose this kind (and, for mail, this account) comes
// first; a person with none (or whose subscriptions all turned out gone) gets an e-mail notice when they have an
// address and a Mailer took it, except for notices that say NoMail (new mail, reminders).
func (s *Service) Notify(ctx context.Context, userID string, n Notification) (string, error) {
	subs, err := s.Subscriptions(userID)
	if err != nil {
		return "none", fmt.Errorf("list subscriptions of %s: %w", userID, err)
	}
	group := Group(n.Kind)
	reached := false
	for _, sub := range subs {
		if !sub.wants(group, n.Account) {
			continue
		}
		title, body := n.Title, n.Body
		if !sub.Preview && n.Hidden != nil {
			title, body = n.Hidden.Title, n.Hidden.Body
		}
		pl, err := json.Marshal(payload{Title: title, Body: body, URL: n.URL, Tag: n.Tag, Kind: n.Kind, Actions: n.Actions})
		if err != nil {
			return "none", err
		}
		if len(pl) > webpush.MaxPayload {
			pl, _ = json.Marshal(payload{Title: title, URL: n.URL, Tag: n.Tag, Kind: n.Kind})
		}
		switch s.send(ctx, sub, pl, n.Urgent) {
		case sent:
			reached = true
		case retry:
			reached = true // the job tries again
			s.queueRetry(ctx, sub, pl, n.Urgent)
		}
	}
	if reached {
		return "push", nil
	}
	if n.NoMail {
		return "none", nil
	}
	return s.mail(ctx, userID, n)
}

func (s *Service) mail(ctx context.Context, userID string, n Notification) (string, error) {
	if s.opts.Mailer == nil {
		return "none", nil
	}
	to := ""
	if s.opts.Address != nil {
		to = s.opts.Address(ctx, userID)
	}
	if to == "" {
		if rec, err := s.app.FindRecordById("users", userID); err == nil {
			to = rec.Email()
		}
	}
	if to == "" {
		return "none", nil
	}
	text := n.Body
	if n.Links != nil {
		text += "\n\nYes: " + n.Links.Yes + "\nI can't: " + n.Links.No
	}
	if err := s.opts.Mailer.SendNotice(ctx, n.From, to, n.Title, text); err != nil {
		if errors.Is(err, ErrNoSender) {
			return "none", nil
		}
		return "none", fmt.Errorf("send notice to %s: %w", userID, err)
	}
	return "mail", nil
}

// send posts one encrypted message and settles the subscription's row by the answer.
func (s *Service) send(ctx context.Context, sub Subscription, pl []byte, urgent bool) outcome {
	res := s.post(ctx, sub, pl, urgent)
	switch res {
	case sent:
		_, _ = s.app.DB().NewQuery("UPDATE push_subscriptions SET lastUsedAt = {:t}, failures = 0 WHERE id = {:id}").
			Bind(dbx.Params{"t": s.opts.Now().UTC().Format("2006-01-02 15:04:05.000Z"), "id": sub.ID}).Execute()
	case gone:
		_, _ = s.app.DB().NewQuery("DELETE FROM push_subscriptions WHERE id = {:id}").Bind(dbx.Params{"id": sub.ID}).Execute()
	default:
		_, _ = s.app.DB().NewQuery("UPDATE push_subscriptions SET failures = failures + 1 WHERE id = {:id}").Bind(dbx.Params{"id": sub.ID}).Execute()
	}
	return res
}

func (s *Service) post(ctx context.Context, sub Subscription, pl []byte, urgent bool) outcome {
	key, err := s.vapid()
	if err != nil {
		s.app.Logger().Error("push: no VAPID key", "error", err)
		return rejected
	}
	body, err := webpush.Encrypt(webpush.Subscription{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth}, pl, 0)
	if err != nil {
		s.app.Logger().Warn("push: cannot encrypt", "subscription", sub.ID, "error", err)
		return gone // a subscription whose keys are not usable can never receive anything
	}
	auth, err := webpush.VAPID(sub.Endpoint, s.subject(), key.priv, s.opts.Now().Add(12*time.Hour))
	if err != nil {
		return rejected
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return gone
	}
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Authorization", auth)
	if urgent {
		req.Header.Set("Urgency", "high")
	}
	resp, err := s.opts.Client.Do(req)
	if err != nil {
		s.app.Logger().Warn("push: send failed", "subscription", sub.ID, "error", withoutURL(err)) // never the endpoint: it is a capability
		return retry
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return sent
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return gone
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return retry
	}
	s.app.Logger().Warn("push: refused", "subscription", sub.ID, "status", strconv.Itoa(resp.StatusCode))
	return rejected
}

func (s *Service) subject() string {
	if u := strings.TrimSpace(s.opts.Public()); strings.HasPrefix(u, "https://") {
		return u
	}
	return "mailto:harbour@harbour.invalid"
}

// subscriptionByID reads one row.
func (s *Service) subscriptionByID(id string) (*Subscription, error) {
	var sub Subscription
	if err := s.app.DB().NewQuery("SELECT " + subCols + " FROM push_subscriptions WHERE id = {:id}").Bind(dbx.Params{"id": id}).One(&sub); err != nil {
		return nil, err
	}
	sub.decode()
	return &sub, nil
}

// Subscriptions lists a person's subscriptions.
func (s *Service) Subscriptions(userID string) ([]Subscription, error) {
	subs := []Subscription{}
	err := s.app.DB().NewQuery("SELECT " + subCols + " FROM push_subscriptions WHERE `user` = {:u} ORDER BY created").Bind(dbx.Params{"u": userID}).All(&subs)
	for i := range subs {
		subs[i].decode()
	}
	return subs, err
}

// withoutURL unwraps a *url.Error, whose text holds the request URL (here a capability URL).
func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

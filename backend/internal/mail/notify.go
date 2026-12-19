// @file notify.go
// @description New-mail notifications: a message newly stored in an Inbox-role folder that had synced before is told to the people who can read its thread, through push, when it is under 2 hours old, unread, not from the account's own addresses, and its thread is neither muted, snoozed nor in Updates. One notice per person and account per 60 seconds, tag `mail-<account>`; mail that arrives inside the window is folded into one "3 new mails in Home" when the window ends.
// Used by: worker.go (syncFolder, after a batch is indexed), server wiring (SetPush).
//
// A notice never falls back to e-mail (push.Notification.NoMail). A device that turned the preview off gets "New mail in <account>" instead of sender and subject; push decides per device. Nothing is told on a first index, so connecting an account does not flood the phone.
package mail

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
	"harbour/internal/push"
)

const (
	// noticeWindow is how long after a notice the next ones for the same person and account are folded.
	noticeWindow = 60 * time.Second
	// noticeMaxAge is how old a message may be and still be told.
	noticeMaxAge = 2 * time.Hour
	// noticeWakeGrace is how long after a thread woke from snooze its mail is not told: the move back is the wake.
	noticeWakeGrace = 15 * time.Minute
)

// Pusher is what mail needs of push.
type Pusher interface {
	Notify(ctx context.Context, userID string, n push.Notification) (string, error)
}

// mailNotices holds the pusher and the folding windows.
type mailNotices struct {
	mu     sync.Mutex
	push   Pusher
	window time.Duration // noticeWindow unless a test shortens it
	state  map[string]*noticeWindowState
}

type noticeWindowState struct {
	until   time.Time
	total   int // mails told or waiting in this window
	pending int // mails waiting for the window to end
	thread  string
	timer   *time.Timer
}

// SetPush plugs in push; without it nothing is told. Call it before the server starts.
func (s *Service) SetPush(p Pusher) {
	s.notices.mu.Lock()
	s.notices.push = p
	s.notices.mu.Unlock()
}

func (n *mailNotices) pusher() Pusher {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.push
}

type noticeRow struct {
	ID       string `db:"id"`
	Provider string `db:"providerId"`
	Thread   string `db:"thread"`
	FromName string `db:"fromName"`
	FromAddr string `db:"fromAddr"`
	Subject  string `db:"subject"`
	Date     string `db:"date"`
	Own      bool   `db:"own"`
	Seen     bool   `db:"seen"`
	Draft    bool   `db:"draft"`
	Muted    bool   `db:"muted"`
	Snoozed  string `db:"snoozedUntil"`
	WokeAt   string `db:"wokeAt"`
	Chip     string `db:"chip"`
}

const noticeQuery = `SELECT m.id, m.providerId, m.thread, m.fromName, m.fromAddr, m.subject, m.date, m.own, m.seen, m.draft,
	COALESCE(t.muted, FALSE) AS muted, COALESCE(t.snoozedUntil, '') AS snoozedUntil, COALESCE(t.wokeAt, '') AS wokeAt,
	COALESCE(t.chip, '') AS chip
	FROM mail_messages m JOIN mail_threads t ON t.id = m.thread WHERE m.id = {:id}`

// notifyNewMail tells the people who read the account about the messages a sync just stored in the folder. hadSynced
// says the folder had synced before; a first index tells nothing. moved holds the provider ids a rule files away from
// the Inbox; they are not told.
func (s *Service) notifyNewMail(ctx context.Context, acct, folder *core.Record, ids []string, hadSynced bool, moved map[string]bool) {
	if !hadSynced || len(ids) == 0 || folder.GetString("role") != mailsrc.RoleInbox || s.notices.pusher() == nil {
		return
	}
	now := s.now()
	perUser := map[string][]noticeRow{}
	var order []string
	adults, err := s.app.FindRecordsByFilter("users", "role = 'adult'", "created", 0, 0)
	if err != nil {
		s.app.Logger().Warn("mail: list adults to notify", "error", err)
		return
	}
	for _, id := range ids {
		var r noticeRow
		if err := s.app.DB().NewQuery(noticeQuery).Bind(dbx.Params{"id": id}).One(&r); err != nil {
			continue
		}
		if !s.worthTelling(r, now) || moved[r.Provider] {
			continue
		}
		t, err := s.app.FindRecordById("mail_threads", r.Thread)
		if err != nil {
			continue
		}
		for _, u := range adults {
			if s.canReadThread(&household.Person{ID: u.Id, Role: household.RoleAdult}, t) {
				if _, ok := perUser[u.Id]; !ok {
					order = append(order, u.Id)
				}
				perUser[u.Id] = append(perUser[u.Id], r)
			}
		}
	}
	name := acct.GetString("name")
	if name == "" {
		name = acct.GetString("address")
	}
	for _, u := range order {
		s.tell(ctx, u, acct.Id, name, perUser[u])
	}
}

// worthTelling applies the rules that keep a message from being told.
func (s *Service) worthTelling(r noticeRow, now time.Time) bool {
	if r.Own || r.Seen || r.Draft || r.Muted || r.Snoozed != "" || r.Chip == ChipUpdates {
		return false
	}
	if d, err := time.Parse("2006-01-02 15:04:05.000Z", r.Date); err != nil || now.Sub(d) > noticeMaxAge {
		return false
	}
	if r.WokeAt != "" {
		if w, err := time.Parse("2006-01-02 15:04:05.000Z", r.WokeAt); err == nil && now.Sub(w) < noticeWakeGrace {
			return false
		}
	}
	return true
}

func (n *mailNotices) windowLen() time.Duration {
	if n.window == 0 {
		return noticeWindow
	}
	return n.window
}

// tell sends the notice now when no window is open for the person and account, else folds the mail into the window.
func (s *Service) tell(ctx context.Context, user, account, name string, rows []noticeRow) {
	n := &s.notices
	key := user + "/" + account
	now := s.now()
	n.mu.Lock()
	if n.state == nil {
		n.state = map[string]*noticeWindowState{}
	}
	st := n.state[key]
	if st != nil && now.Before(st.until) {
		st.total += len(rows)
		st.pending += len(rows)
		st.thread = rows[len(rows)-1].Thread
		if st.timer == nil {
			st.timer = time.AfterFunc(st.until.Sub(now), func() { s.flushNotice(user, account, name, key) })
		}
		n.mu.Unlock()
		return
	}
	n.state[key] = &noticeWindowState{until: now.Add(n.windowLen()), total: len(rows)}
	n.mu.Unlock()
	s.sendNotice(ctx, user, account, name, rows, len(rows))
}

// flushNotice ends a window that folded mail: one notice with the count, and a new window.
func (s *Service) flushNotice(user, account, name, key string) {
	n := &s.notices
	n.mu.Lock()
	st := n.state[key]
	if st == nil || st.pending == 0 {
		n.mu.Unlock()
		return
	}
	total, thread := st.total, st.thread
	n.state[key] = &noticeWindowState{until: s.now().Add(n.windowLen())}
	n.mu.Unlock()
	s.sendNotice(context.Background(), user, account, name, []noticeRow{{Thread: thread}}, total)
}

// sendNotice builds and sends the notice for count mails; rows holds the mail itself when count is 1 and the notice
// comes straight from a sync.
func (s *Service) sendNotice(ctx context.Context, user, account, name string, rows []noticeRow, count int) {
	p := s.notices.pusher()
	if p == nil {
		return
	}
	hidden := &push.Hidden{Title: "New mail in " + name}
	note := push.Notification{Kind: "mail", Tag: "mail-" + account, NoMail: true, Account: account, Hidden: hidden}
	if count == 1 && len(rows) == 1 && rows[0].ID != "" {
		r := rows[0]
		sender := strings.TrimSpace(r.FromName)
		if sender == "" {
			sender = r.FromAddr
		}
		subject := strings.TrimSpace(r.Subject)
		if subject == "" {
			subject = "(no subject)"
		}
		note.Title = clip(sender, 80) + ": " + clip(subject, 120)
		note.URL = "/mail/inbox/" + r.Thread
	} else {
		note.Title = fmt.Sprintf("%d new mails in %s", count, name)
		note.URL = "/mail/inbox"
		hidden.Title = note.Title
		if count == 1 {
			note.URL = "/mail/inbox/" + rows[0].Thread
		}
	}
	if _, err := p.Notify(ctx, user, note); err != nil {
		s.app.Logger().Warn("mail: new-mail notice", "account", account, "error", err)
	}
}

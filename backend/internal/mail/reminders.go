// @file reminders.go
// @description "Remind me if nobody replies" (docs/api/mail.md "Reminders"): a row in `mail_reminders` says a thread, or a mail just sent (found by its Message-ID once it is indexed), should come back if nobody else has written in it by a time. The `mail-reminder-due` job, once a minute, looks at each due reminder: when a message from someone other than the account's own addresses arrived in the thread after the reminder was made it is dropped, else the thread gets `remindedAt` and the Inbox leads with it under "No reply yet" for seven days (or until a reply arrives). Nothing moves at the provider: unlike snooze, the thread is not in the Inbox folder, Harbour only lists it there.
// Used by: routes_index.go (the endpoints), rules.go (RegisterJobs), index.go (a reply cancels), boxes.go and snooze.go's neighbour backFromSnooze (the Inbox).
package mail

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

const (
	reminderMin  = time.Minute
	reminderMax  = 366 * 24 * time.Hour
	noReplyAfter = 7 * 24 * time.Hour
)

// ReminderView is one reminder in the pane's "Waiting for reply".
type ReminderView struct {
	ID     string     `json:"id"`
	Due    string     `json:"due"`
	Thread ThreadView `json:"thread"`
}

// ReminderInput is the body of POST /api/mail/reminders: the thread, or the outbox row of a mail just sent, and when;
// a null `due` cancels the thread's reminder.
type ReminderInput struct {
	Thread string  `json:"thread"`
	Outbox string  `json:"outbox"`
	Due    *string `json:"due"`
}

// SetReminder makes, moves or (with no time) cancels a reminder.
func (s *Service) SetReminder(p *household.Person, in ReminderInput) (*ReminderView, error) {
	var due time.Time
	if in.Due != nil {
		t, err := time.Parse(time.RFC3339, *in.Due)
		if err != nil {
			return nil, &FieldError{"due", "Give a time with an offset, like 2026-11-09T07:30:00+01:00, or null."}
		}
		if d := t.Sub(s.now()); d < reminderMin || d > reminderMax {
			return nil, &FieldError{"due", "Choose a time between a minute and a year ahead."}
		}
		due = t
	}
	var thread, account, messageID string
	switch {
	case in.Thread != "":
		t, acc, err := s.loadThreadOfAccount(p, in.Thread)
		if err != nil {
			return nil, err
		}
		thread, account = t.Id, acc.Id
	case in.Outbox != "":
		o, err := s.loadOutbox(p, in.Outbox)
		if err != nil {
			return nil, err
		}
		account, messageID = o.GetString("account"), o.GetString("messageId")
	default:
		return nil, &FieldError{"thread", "Give a thread or a sent mail."}
	}
	if in.Due == nil {
		if thread != "" {
			return nil, s.cancelReminders(s.app, thread)
		}
		return nil, nil
	}
	if thread != "" {
		if err := s.cancelReminders(s.app, thread); err != nil {
			return nil, err
		}
	}
	col, err := s.app.FindCollectionByNameOrId("mail_reminders")
	if err != nil {
		return nil, fmt.Errorf("find mail_reminders: %w", err)
	}
	rec := core.NewRecord(col)
	rec.Set("thread", thread)
	rec.Set("account", account)
	rec.Set("messageId", messageID)
	rec.Set("due", due.UTC())
	rec.Set("since", s.now().UTC())
	rec.Set("by", p.ID)
	if err := s.app.Save(rec); err != nil {
		return nil, fmt.Errorf("save reminder: %w", err)
	}
	v, err := s.reminderView(p, rec)
	if err != nil || v == nil {
		return &ReminderView{ID: rec.Id, Due: due.Format(time.RFC3339)}, nil //nolint:nilerr // a mail not indexed yet has no thread to show
	}
	return v, nil
}

// cancelReminders drops a thread's reminder and its "No reply yet" mark.
func (s *Service) cancelReminders(app core.App, thread string) error {
	if _, err := app.DB().NewQuery("DELETE FROM mail_reminders WHERE thread = {:t}").Bind(dbx.Params{"t": thread}).Execute(); err != nil {
		return fmt.Errorf("cancel reminder of %s: %w", thread, err)
	}
	if _, err := app.DB().NewQuery("UPDATE mail_threads SET remindedAt = '' WHERE id = {:t} AND remindedAt != ''").Bind(dbx.Params{"t": thread}).Execute(); err != nil {
		return fmt.Errorf("clear the mark of %s: %w", thread, err)
	}
	return nil
}

// threadOfReminder returns the reminder's thread, found by Message-ID while it has none yet.
func (s *Service) threadOfReminder(r *core.Record) string {
	if t := r.GetString("thread"); t != "" {
		return t
	}
	mid := r.GetString("messageId")
	if mid == "" {
		return ""
	}
	var ids []string
	if err := s.app.DB().NewQuery("SELECT thread FROM mail_messages WHERE account = {:a} AND messageId = {:m} LIMIT 1").Bind(dbx.Params{"a": r.GetString("account"), "m": mid}).Column(&ids); err != nil || len(ids) == 0 {
		return ""
	}
	r.Set("thread", ids[0])
	if err := s.app.Save(r); err != nil {
		return ""
	}
	return ids[0]
}

// repliedSince reports whether someone else wrote in the thread after `since`.
func (s *Service) repliedSince(thread string, since time.Time) (bool, error) {
	var n int
	err := s.app.DB().NewQuery("SELECT COUNT(*) FROM mail_messages WHERE thread = {:t} AND own = FALSE AND draft = FALSE AND date > {:s}").
		Bind(dbx.Params{"t": thread, "s": ledgerTime(since)}).Row(&n)
	if err != nil {
		return false, fmt.Errorf("look for a reply in %s: %w", thread, err)
	}
	return n > 0, nil
}

// reminderView shows a reminder with its thread, or nil when it has no thread yet, the person cannot read it, or a
// reply has come (the reminder is dropped then).
func (s *Service) reminderView(p *household.Person, r *core.Record) (*ReminderView, error) {
	id := s.threadOfReminder(r)
	if id == "" {
		return nil, nil
	}
	t, err := s.app.FindRecordById("mail_threads", id)
	if err != nil {
		return nil, nil //nolint:nilerr // the thread went
	}
	v, err := s.newViewer(p)
	if err != nil {
		return nil, err
	}
	if v.accsOf[t.GetString("account")] == nil {
		return nil, nil
	}
	if replied, err := s.repliedSince(id, r.GetDateTime("since").Time()); err != nil || replied {
		if replied {
			_, _ = s.app.DB().NewQuery("DELETE FROM mail_reminders WHERE id = {:i}").Bind(dbx.Params{"i": r.Id}).Execute()
		}
		return nil, err
	}
	tv, err := s.threadView(v, t)
	if err != nil {
		return nil, err
	}
	return &ReminderView{ID: r.Id, Due: v.time(r.GetDateTime("due").String()), Thread: tv}, nil
}

// ListReminders lists the person's reminders, soonest first.
func (s *Service) ListReminders(p *household.Person) ([]ReminderView, error) {
	accs, err := s.accountsOf(p)
	if err != nil {
		return nil, err
	}
	out := []ReminderView{}
	for _, a := range accs {
		recs, err := s.app.FindRecordsByFilter("mail_reminders", "account = {:a}", "due", 0, 0, dbx.Params{"a": a.Id})
		if err != nil {
			return nil, fmt.Errorf("list reminders: %w", err)
		}
		for _, r := range recs {
			v, err := s.reminderView(p, r)
			if err != nil {
				return nil, err
			}
			if v != nil {
				out = append(out, *v)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b ReminderView) int { return strings.Compare(a.Due, b.Due) })
	return out, nil
}

// RemindDue looks at every reminder whose time has come: a thread nobody replied in gets its "No reply yet" mark, the
// rest is just dropped. A reminder whose mail is still not indexed is kept for a day, then dropped.
func (s *Service) RemindDue(ctx context.Context) error {
	recs, err := s.app.FindRecordsByFilter("mail_reminders", "due <= {:now}", "due", 200, 0, dbx.Params{"now": ledgerTime(s.now())})
	if err != nil {
		return fmt.Errorf("list due reminders: %w", err)
	}
	for _, r := range recs {
		thread := s.threadOfReminder(r)
		if thread == "" {
			if s.now().Sub(r.GetDateTime("due").Time()) < 24*time.Hour {
				continue
			}
		} else if err := s.fireReminder(ctx, r, thread); err != nil {
			log.Printf("[mail] reminder %s: %v", r.Id, err)
			continue
		}
		if err := s.app.Delete(r); err != nil {
			log.Printf("[mail] drop reminder %s: %v", r.Id, err)
		}
	}
	return nil
}

func (s *Service) fireReminder(ctx context.Context, r *core.Record, thread string) error {
	replied, err := s.repliedSince(thread, r.GetDateTime("since").Time())
	if err != nil || replied {
		return err
	}
	t, err := s.app.FindRecordById("mail_threads", thread)
	if err != nil {
		return nil //nolint:nilerr // the thread went with its messages
	}
	t.Set("remindedAt", s.now().UTC())
	if err := s.app.Save(t); err != nil {
		return fmt.Errorf("mark thread %s: %w", thread, err)
	}
	if acc, err := s.app.FindRecordById("mail_accounts", t.GetString("account")); err == nil {
		if _, err := s.settle(ctx, acc, thread); err != nil {
			log.Printf("[mail] settle reminded thread %s: %v", thread, err)
		}
	}
	return nil
}

// noReplyThreads returns the threads whose reminder found no reply in the last seven days, newest mark first, for the
// first page of an Inbox listing, and keeps the pages from listing them again.
func (s *Service) noReplyThreads(v *viewer, accounts []string, o *listOpts, inbox bool) ([]ThreadView, error) {
	if !inbox {
		return nil, nil
	}
	since := ledgerTime(s.now().Add(-noReplyAfter))
	o.remindedSince = since
	if o.before != "" {
		return nil, nil
	}
	var out []ThreadView
	for _, a := range accounts {
		var ids []string
		if err := s.app.DB().NewQuery("SELECT id FROM mail_threads WHERE account = {:acc} AND remindedAt != '' AND remindedAt >= {:since} ORDER BY remindedAt DESC").Bind(dbx.Params{"acc": a, "since": since}).Column(&ids); err != nil {
			return nil, fmt.Errorf("list reminded threads of %s: %w", a, err)
		}
		for _, id := range ids {
			t, err := s.app.FindRecordById("mail_threads", id)
			if err != nil || !o.shows(t.GetString("chip")) {
				continue
			}
			tv, err := s.threadView(v, t)
			if err != nil {
				return nil, err
			}
			out = append(out, tv)
		}
	}
	return out, nil
}

func (s *Service) remindersHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	list, err := s.ListReminders(p)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, list)
}

func (s *Service) setReminderHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in ReminderInput
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	v, err := s.SetReminder(p, in)
	if err != nil {
		return reply(e, err)
	}
	if v == nil {
		return e.NoContent(http.StatusNoContent)
	}
	return e.JSON(http.StatusCreated, v)
}

func (s *Service) cancelReminderHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	r, err := s.app.FindRecordById("mail_reminders", e.Request.PathValue("id"))
	if err != nil || r.GetString("by") != p.ID {
		return router.NewNotFoundError("There is no such reminder.", nil)
	}
	if t := r.GetString("thread"); t != "" {
		if err := s.cancelReminders(s.app, t); err != nil {
			return reply(e, err)
		}
	} else if err := s.app.Delete(r); err != nil {
		return reply(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

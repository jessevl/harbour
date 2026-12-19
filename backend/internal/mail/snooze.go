// @file snooze.go
// @description Snooze (docs/api/mail.md "Snooze"): a thread moves at the provider into the account's own snooze folder (the folder with the role snoozed: JMAP's role, or a folder named "Snoozed", made when an IMAP account has none), and Harbour keeps the wake time and the folder it came from on the thread. The `mail-snooze-wake` job, once a minute, moves a due thread back to the Inbox; a thread the person moved out of the snooze folder meanwhile only has its time cleared. A new message from someone else wakes the thread at once (index.go makes it due, the job moves what is left).
// Used by: routes_index.go (POST /api/mail/threads/{id}/snooze), rules.go (RegisterJobs), index.go (a new message), boxes.go (the Snoozed box and "Back from snooze").
//
// The moves go through moveRows under the account's lock, as Archive does. If Harbour's data is lost the mail is still
// in the snooze folder, so it stays visible there.
package mail

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

const (
	snoozeMin  = time.Minute
	snoozeMax  = 366 * 24 * time.Hour
	wokeWindow = 24 * time.Hour
	snoozeName = "Snoozed"
)

// snoozeFolder returns the account's snooze folder, making "Snoozed" at the provider when it has none.
func (s *Service) snoozeFolder(ctx context.Context, acc *core.Record, src mailsrc.Source) (*core.Record, error) {
	if f, _ := s.roleFolder(acc.Id, mailsrc.RoleSnoozed); f != nil {
		return f, nil
	}
	fs, err := src.Folders(ctx)
	if err != nil {
		return nil, providerErr(err)
	}
	if !slices.ContainsFunc(fs, func(f mailsrc.Folder) bool { return roleOf(f) == mailsrc.RoleSnoozed }) {
		if _, err := src.CreateFolder(ctx, snoozeName, ""); err != nil {
			return nil, providerErr(err)
		}
		if fs, err = src.Folders(ctx); err != nil {
			return nil, providerErr(err)
		}
	}
	if err := upsertFolders(s.app, acc.Id, fs); err != nil {
		return nil, err
	}
	f, _ := s.roleFolder(acc.Id, mailsrc.RoleSnoozed)
	if f == nil {
		return nil, providerErr(errors.New("the provider did not create a snooze folder"))
	}
	return f, nil
}

// Snooze moves the thread into the snooze folder until a time (between a minute and a year ahead), or wakes it now
// when until is nil.
func (s *Service) Snooze(ctx context.Context, p *household.Person, threadID string, until *time.Time) (ThreadView, error) {
	t, acc, err := s.loadThreadOfAccount(p, threadID)
	if err != nil {
		return ThreadView{}, err
	}
	if until == nil {
		if t.GetDateTime("snoozedUntil").IsZero() {
			return s.threadViewFor(p, t)
		}
		if err := s.wake(ctx, acc, t.Id, false); err != nil {
			return ThreadView{}, err
		}
		return s.afterThreadChange(ctx, p, acc, t.Id)
	}
	if d := until.Sub(s.now()); d < snoozeMin || d > snoozeMax {
		return ThreadView{}, &FieldError{"until", "Choose a time between a minute and a year ahead."}
	}
	if err := s.snoozeThread(ctx, acc, t.Id, p.ID, *until); err != nil {
		return ThreadView{}, err
	}
	return s.afterThreadChange(ctx, p, acc, t.Id)
}

// snoozeThread moves the thread's messages (those not in Sent, Drafts or the snooze folder already) to the snooze
// folder and writes the time.
func (s *Service) snoozeThread(ctx context.Context, acc *core.Record, threadID, by string, until time.Time) error {
	defer s.lockAccount(acc.Id)()
	msgs, roles, err := s.threadMsgs(threadID)
	if err != nil {
		return err
	}
	var moving []*core.Record
	from := ""
	for _, m := range msgs {
		role := roles[m.GetString("folder")]
		if role == mailsrc.RoleSent || role == mailsrc.RoleDrafts || role == mailsrc.RoleSnoozed {
			continue
		}
		if role == mailsrc.RoleInbox || from == "" {
			from = m.GetString("folder")
		}
		moving = append(moving, m)
	}
	if len(moving) > 0 {
		err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
			to, err := s.snoozeFolder(ctx, acc, src)
			if err != nil {
				return err
			}
			for fid, group := range byFolder(moving) {
				fr, err := s.app.FindRecordById("mail_folders", fid)
				if err != nil {
					return err
				}
				if _, err := s.moveRows(ctx, src, acc, fr, to, group); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return wrapProvider(err)
		}
	}
	t, err := s.app.FindRecordById("mail_threads", threadID)
	if err != nil {
		return nil //nolint:nilerr // the thread went with its messages meanwhile
	}
	t.Set("snoozedUntil", until.UTC())
	t.Set("snoozedBy", by)
	if from != "" && t.GetString("snoozedFrom") == "" {
		t.Set("snoozedFrom", from)
	}
	t.Set("wokeAt", nil)
	if err := s.app.Save(t); err != nil {
		return fmt.Errorf("snooze thread %s: %w", threadID, err)
	}
	return nil
}

// wake moves what the thread still has in the snooze folder back to the Inbox and clears the time. When the person
// moved the thread out meanwhile there is nothing to move and only the time goes. markWoke sets "Back from snooze"
// when the thread moved.
func (s *Service) wake(ctx context.Context, acc *core.Record, threadID string, markWoke bool) error {
	defer s.lockAccount(acc.Id)()
	groups, err := s.messagesIn(threadID, mailsrc.RoleSnoozed)
	if err != nil {
		return err
	}
	moved := false
	if len(groups) > 0 {
		err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
			inbox, _ := s.roleFolder(acc.Id, mailsrc.RoleInbox)
			if inbox == nil {
				return providerErr(errors.New("the account has no inbox folder"))
			}
			for fid, msgs := range groups {
				fr, err := s.app.FindRecordById("mail_folders", fid)
				if err != nil {
					return err
				}
				if _, err := s.moveRows(ctx, src, acc, fr, inbox, msgs); err != nil {
					return err
				}
				moved = true
			}
			return nil
		})
		if err != nil {
			return wrapProvider(err)
		}
	}
	t, err := s.app.FindRecordById("mail_threads", threadID)
	if err != nil {
		return nil //nolint:nilerr // the thread went with its messages meanwhile
	}
	t.Set("snoozedUntil", nil)
	t.Set("snoozedBy", "")
	t.Set("snoozedFrom", "")
	if markWoke && moved {
		t.Set("wokeAt", s.now().UTC())
	}
	if err := s.app.Save(t); err != nil {
		return fmt.Errorf("wake thread %s: %w", threadID, err)
	}
	return nil
}

// WakeDue wakes every thread whose time has come, per account on the (account, snoozedUntil) index. A thread that
// fails (the provider is down) stays due and the next minute tries again.
func (s *Service) WakeDue(ctx context.Context) error {
	var accounts []string
	if err := s.app.DB().NewQuery("SELECT id FROM mail_accounts").Column(&accounts); err != nil {
		return fmt.Errorf("list mail accounts: %w", err)
	}
	for _, a := range accounts {
		var ids []string
		if err := s.app.DB().NewQuery(dueQuery).Bind(dbx.Params{"a": a, "now": ledgerTime(s.now())}).Column(&ids); err != nil {
			return fmt.Errorf("list snoozed threads of %s: %w", a, err)
		}
		if len(ids) == 0 {
			continue
		}
		acc, err := s.app.FindRecordById("mail_accounts", a)
		if err != nil {
			continue
		}
		for _, id := range ids {
			if err := s.wake(ctx, acc, id, true); err != nil {
				log.Printf("[mail] wake thread %s: %v", id, err)
				continue
			}
			if _, err := s.settle(ctx, acc, id); err != nil {
				log.Printf("[mail] settle woken thread %s: %v", id, err)
			}
		}
	}
	return nil
}

// dueQuery lists an account's snoozed threads whose time has come.
const dueQuery = "SELECT id FROM mail_threads WHERE account = {:a} AND snoozedUntil != '' AND snoozedUntil <= {:now} ORDER BY snoozedUntil LIMIT 200"

// wokeQuery lists an account's Inbox threads that woke in the last 24 hours ("Back from snooze").
const wokeQuery = "SELECT id, lastDate FROM mail_threads WHERE account = {:acc} AND wokeAt != '' AND wokeAt >= {:since} AND inbox = TRUE ORDER BY wokeAt DESC"

// wakeOnArrival makes a snoozed thread due and woke when a message from someone else lands in it; the job moves what
// is left in the snooze folder. It runs in the indexing transaction.
func (s *Service) wakeOnArrival(tx core.App, threadID string) error {
	now := ledgerTime(s.now())
	_, err := tx.DB().NewQuery("UPDATE mail_threads SET snoozedUntil = {:n}, wokeAt = {:n} WHERE id = {:t} AND snoozedUntil != ''").Bind(dbx.Params{"n": now, "t": threadID}).Execute()
	if err != nil {
		return fmt.Errorf("wake thread %s on arrival: %w", threadID, err)
	}
	return nil
}

// backFromSnooze returns the threads of the accounts that woke in the last 24 hours, newest wake first, for the first
// page of an Inbox listing under the chip, and keeps the pages from listing them again.
func (s *Service) backFromSnooze(v *viewer, accounts []string, o *listOpts, inbox bool) ([]ThreadView, error) {
	if !inbox {
		return nil, nil
	}
	since := ledgerTime(s.now().Add(-wokeWindow))
	o.wokeSince = since
	if o.before != "" {
		return nil, nil
	}
	var out []ThreadView
	for _, a := range accounts {
		var rows []idDate
		if err := s.app.DB().NewQuery(wokeQuery).Bind(dbx.Params{"acc": a, "since": since}).All(&rows); err != nil {
			return nil, fmt.Errorf("list woken threads of %s: %w", a, err)
		}
		for _, r := range rows {
			t, err := s.app.FindRecordById("mail_threads", r.ID)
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
	slices.SortStableFunc(out, func(a, b ThreadView) int { return strings.Compare(b.LastDate, a.LastDate) })
	return out, nil
}

// listSnoozed lists the threads in the accounts' snooze folders: those with a Harbour time first, soonest first, then
// the ones another app put there, newest first. There is no paging; the box is capped.
func (s *Service) listSnoozed(v *viewer, accounts []string, o listOpts) (ThreadList, error) {
	var rows []idDate
	for _, a := range accounts {
		var folders []string
		if err := s.app.DB().NewQuery("SELECT id FROM mail_folders WHERE account = {:a} AND role = {:r}").Bind(dbx.Params{"a": a, "r": mailsrc.RoleSnoozed}).Column(&folders); err != nil {
			return ThreadList{}, fmt.Errorf("find the snooze folders of %s: %w", a, err)
		}
		for _, f := range folders {
			var part []idDate
			if err := s.app.DB().NewQuery(snoozedQuery).Bind(dbx.Params{"folder": f, "limit": snoozedCap}).All(&part); err != nil {
				return ThreadList{}, fmt.Errorf("list snooze folder %s: %w", f, err)
			}
			rows = append(rows, part...)
		}
	}
	slices.SortStableFunc(rows, func(a, b idDate) int {
		switch {
		case (a.Until == "") != (b.Until == ""):
			if a.Until != "" {
				return -1
			}
			return 1
		case a.Until != b.Until:
			return strings.Compare(a.Until, b.Until)
		}
		return strings.Compare(b.LastDate, a.LastDate)
	})
	list := ThreadList{Box: "snoozed", Threads: []ThreadView{}}
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.ID] || len(list.Threads) == snoozedCap {
			continue
		}
		seen[r.ID] = true
		t, err := s.app.FindRecordById("mail_threads", r.ID)
		if err != nil {
			continue
		}
		tv, err := s.threadView(v, t)
		if err != nil {
			return list, err
		}
		list.Threads = append(list.Threads, tv)
	}
	return list, nil
}

const snoozedCap = 200

// snoozedQuery lists the threads with a message in a snooze folder with their wake time ("" for none).
const snoozedQuery = "SELECT t.id, t.lastDate, COALESCE(t.snoozedUntil, '') AS until FROM mail_threads t WHERE t.id IN (SELECT m.thread FROM mail_messages m WHERE m.folder = {:folder}) ORDER BY t.lastDate DESC LIMIT {:limit}"

// snoozeHandler is POST /api/mail/threads/{id}/snooze {until: ISO time with an offset | null}.
func (s *Service) snoozeHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		Until *string `json:"until"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	var until *time.Time
	if in.Until != nil {
		t, err := time.Parse(time.RFC3339, *in.Until)
		if err != nil {
			return fail(e, &FieldError{"until", "Give a time with an offset, like 2026-11-09T07:30:00+01:00, or null."})
		}
		until = &t
	}
	v, err := s.Snooze(e.Request.Context(), p, e.Request.PathValue("id"), until)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, v)
}

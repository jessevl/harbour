// @file send_job.go
// @description The mail-send job (compose.md, "The sender job"): claims a waiting row with one UPDATE, hands the sealed message to the provider (SMTP, or JMAP's submission) exactly once, copies it to Sent, removes the draft and the row, and on failure marks the row failed and retries for 24 hours; a refused password sets the account to reconnect.
// Used by: outbox.go (the job is queued there), notice.go (SendNow runs it inline), rules.go (RegisterJobs).
package mail

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/jobs"
	"harbour/internal/mailsrc"
)

// sendOutbox is the mail-send job.
func (s *Service) sendOutbox(ctx context.Context, id string) error {
	rec, err := s.app.FindRecordById("outbox", id)
	if err != nil {
		return nil // undone
	}
	now := s.now()
	if rec.GetString("state") == "sending" {
		if rec.GetString("error") == sentMarker {
			return s.finishSend(ctx, rec) // handed over before a restart: only the clean-up is left
		}
		if now.Sub(rec.GetDateTime("updated").Time()) > 10*time.Minute {
			s.markFailed(rec, uncertainSend)
		}
		return nil
	}
	due := rec.GetDateTime("undoUntil").Time()
	if at := rec.GetDateTime("sendAt"); !at.IsZero() && at.Time().After(due) {
		due = at.Time()
	}
	if now.Before(due) { // moved on since the job was queued
		if m := jobs.Get(s.app); m != nil {
			_, _ = m.Enqueue(ctx, sendJob, id, due)
		}
		return nil
	}
	res, err := s.app.DB().NewQuery("UPDATE outbox SET state = 'sending', error = '', updated = {:now} WHERE id = {:id} AND state IN ('waiting', 'failed')").
		Bind(dbx.Params{"now": now.UTC().Format("2006-01-02 15:04:05.000Z"), "id": id}).Execute()
	if err != nil {
		return fmt.Errorf("claim outbox %s: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil // Undo won
	}
	rec, err = s.app.FindRecordById("outbox", id)
	if err != nil {
		return nil
	}
	s.announce(rec.GetString("account"), "outbox")
	var sm sealedMessage
	if err := s.openJSON(outboxSealCtx+id, rec.GetString("sealed"), &sm); err != nil {
		s.markFailed(rec, "The message could not be opened.")
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(sm.Raw)
	if err != nil {
		s.markFailed(rec, "The message could not be opened.")
		return nil
	}
	acc, err := s.app.FindRecordById("mail_accounts", rec.GetString("account"))
	if err != nil {
		return nil
	}
	if err := s.submit(ctx, acc, sm.From, sm.Rcpt, raw); err != nil {
		s.failSend(ctx, rec, acc, err)
		return nil
	}
	rec.Set("error", sentMarker)
	if err := s.app.Save(rec); err != nil {
		s.app.Logger().Error("mail: could not record a sent message", "outbox", id, "error", err)
	}
	s.copyToSent(ctx, acc, raw)
	return s.finishSend(ctx, rec)
}

// submit hands a message to the provider: SMTP, or JMAP's submission.
func (s *Service) submit(ctx context.Context, acc *core.Record, from string, rcpt []string, raw []byte) error {
	a, err := s.Account(acc)
	if err != nil {
		return err
	}
	var snd mailsrc.Sender
	if acc.GetString("protocol") == "jmap" {
		if s.deps.Dial.JMAP == nil {
			return fmt.Errorf("%w: JMAP is not available", mailsrc.ErrProtocol)
		}
		var src mailsrc.Source
		if src, snd, err = s.deps.Dial.JMAP(ctx, a); err != nil {
			return err
		}
		defer src.Close()
	} else {
		if s.deps.Dial.SMTP == nil {
			return fmt.Errorf("%w: SMTP is not available", mailsrc.ErrProtocol)
		}
		if snd, err = s.deps.Dial.SMTP(ctx, a); err != nil {
			return err
		}
	}
	defer snd.Close()
	return snd.Send(ctx, from, rcpt, raw)
}

// copyToSent appends the sent message to Sent with \Seen when the account asks for it (IMAP; JMAP files it itself). A
// failure is logged: the message has gone, and it must not be sent again because the copy failed.
func (s *Service) copyToSent(ctx context.Context, acc *core.Record, raw []byte) {
	if acc.GetString("sentCopy") != "append" || acc.GetString("protocol") == "jmap" {
		return
	}
	err := s.withSource(ctx, acc, func(src mailsrc.Source) error {
		f, ok := s.providerFolder(ctx, src, acc.Id, mailsrc.RoleSent)
		if !ok {
			return fmt.Errorf("no Sent folder")
		}
		_, err := src.Append(ctx, f, raw, mailsrc.Flags{Seen: true})
		return err
	})
	if err != nil {
		s.app.Logger().Warn("mail: the sent copy was not filed", "account", acc.Id, "error", err)
	}
}

// finishSend removes the draft (here and at the provider) and the row, and asks the worker to look at Sent.
func (s *Service) finishSend(ctx context.Context, rec *core.Record) error {
	account := rec.GetString("account")
	if id := rec.GetString("draft"); id != "" {
		mu := s.draftLock(id)
		mu.Lock()
		if d, err := s.app.FindRecordById("mail_drafts", id); err == nil {
			if err := s.removeDraft(d, true); err != nil {
				s.app.Logger().Warn("mail: the draft of a sent message stays", "draft", id, "error", err)
			}
		}
		mu.Unlock()
	}
	if err := s.app.Delete(rec); err != nil {
		return fmt.Errorf("remove sent message %s: %w", rec.Id, err)
	}
	s.announce(account, "outbox")
	s.SyncNow(account)
	return nil
}

func (s *Service) markFailed(rec *core.Record, reason string) {
	rec.Set("state", "failed")
	rec.Set("error", clip(reason, 1000))
	if err := s.app.Save(rec); err != nil {
		s.app.Logger().Error("mail: could not mark a message failed", "outbox", rec.Id, "error", err)
	}
	s.announce(rec.GetString("account"), "outbox")
}

// failSend records a refusal. A refused password stops at once and sets the account to reconnect; a refused recipient
// or data is final until the person retries; anything else is tried again with a growing wait for 24 hours.
func (s *Service) failSend(ctx context.Context, rec, acc *core.Record, err error) {
	attempts := rec.GetInt("attempts") + 1
	rec.Set("attempts", attempts)
	var rej *mailsrc.RejectedError
	switch {
	case errors.Is(err, mailsrc.ErrAuth):
		_, _ = s.app.DB().NewQuery("UPDATE mail_accounts SET state = 'reconnect', error = {:e} WHERE id = {:id}").
			Bind(dbx.Params{"e": "The server refused the password.", "id": acc.Id}).Execute()
		s.markFailed(rec, "The mail server refused the sign-in. Sign in to the account again.")
		return
	case errors.As(err, &rej) || errors.Is(err, mailsrc.ErrRejected):
		s.markFailed(rec, clip(err.Error(), 400))
		return
	}
	s.markFailed(rec, clip(err.Error(), 400))
	if s.now().Sub(rec.GetDateTime("created").Time()) > retryFor {
		return
	}
	wait := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 30 * time.Minute}[min(attempts-1, 5)]
	if m := jobs.Get(s.app); m != nil {
		_, _ = m.Enqueue(ctx, sendJob, rec.Id, s.now().Add(wait))
	}
}

// registerSendJob registers the sender and the draft copy with the job manager.
func (s *Service) registerSendJob(m *jobs.Manager) {
	m.Register(sendJob, func(ctx context.Context, j jobs.Job) error { return s.sendOutbox(ctx, j.Target) }, jobs.Options{Concurrency: 2, MaxAttempts: 5, Priority: 10, Timeout: 10 * time.Minute})
	m.Register(draftSyncJob, func(ctx context.Context, j jobs.Job) error { return s.syncDraft(ctx, j.Target) }, jobs.Options{Concurrency: 2, Timeout: 5 * time.Minute})
}

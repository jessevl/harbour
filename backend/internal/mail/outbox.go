// @file outbox.go
// @description The sealed outbox (compose.md, "Sending" and "The sender job"): Send builds the message and keeps it sealed in `outbox` with an Undo window of 10 seconds (or a Send later time between 1 minute and 1 year ahead); Undo deletes the row while it has not started sending; the `mail-send` job, queued for the later of the two times in the jobs table so a restart loses nothing, hands the message to the provider exactly once, copies it to Sent, removes the draft and the row, and retries failures for 24 hours.
// Used by: routes_compose.go, notice.go, imip.go.
//
// A row is claimed by one UPDATE from `waiting` (or `failed`) to `sending`; Undo is one DELETE from `waiting` (or
// `failed`). Whichever runs first wins, so Undo and the job never both do. A message handed to the provider is never
// handed over again: a row still `sending` after a restart is reported as uncertain, not resent.
package mail

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/jobs"
)

const (
	sendJob       = "mail-send"
	undoWindow10  = 10 * time.Second
	minSendLater  = time.Minute
	maxSendLater  = 366 * 24 * time.Hour
	retryFor      = 24 * time.Hour
	sentMarker    = "sent"
	uncertainSend = "It is not certain this was sent. Check Sent before trying again."
)

// sealedMessage is what an outbox row holds sealed: the envelope and the bytes.
type sealedMessage struct {
	From string   `json:"from"`
	Rcpt []string `json:"rcpt"`
	Raw  string   `json:"raw"` // base64
}

// queueSpec describes a message to queue.
type queueSpec struct {
	Account *core.Record
	User    string
	Draft   string
	Built   builtMessage
	Subject string
	SendAt  time.Time     // zero: as soon as the Undo window ends
	NoJob   bool          // the caller runs the send itself at once (notices); a failed send still queues its retries
	Undo    time.Duration // the Undo window; 0 sends at once (notices)
}

// SendResult is the answer of a send.
type SendResult struct {
	Outbox    string  `json:"outbox"`
	UndoUntil string  `json:"undoUntil"`
	SendAt    *string `json:"sendAt"`
}

// OutboxView is one waiting or failed row for the pane's Scheduled and the status line. Never the body.
type OutboxView struct {
	ID        string   `json:"id"`
	Account   string   `json:"account"`
	Draft     string   `json:"draft"`
	Subject   string   `json:"subject"`
	To        []string `json:"to"`
	SendAt    *string  `json:"sendAt"`
	UndoUntil string   `json:"undoUntil"`
	State     string   `json:"state"`
	Error     string   `json:"error"`
}

func rfc(t time.Time, loc *time.Location) string { return t.In(loc).Format(time.RFC3339) }

// enqueue seals the message into the outbox and queues the sender job.
func (s *Service) enqueue(ctx context.Context, q queueSpec) (SendResult, error) {
	var res SendResult
	col, err := s.app.FindCollectionByNameOrId("outbox")
	if err != nil {
		return res, fmt.Errorf("find outbox: %w", err)
	}
	rec := core.NewRecord(col)
	rec.Id = core.GenerateDefaultRandomId()
	sealed, err := s.sealJSON(outboxSealCtx+rec.Id, sealedMessage{From: q.Built.From, Rcpt: q.Built.Rcpt, Raw: base64.StdEncoding.EncodeToString(q.Built.Raw)})
	if err != nil {
		return res, err
	}
	now := s.now()
	undoUntil := now.Add(q.Undo)
	due := undoUntil
	if q.SendAt.After(due) {
		due = q.SendAt
	}
	rec.Set("account", q.Account.Id)
	rec.Set("user", q.User)
	rec.Set("draft", q.Draft)
	rec.Set("sealed", sealed)
	rec.Set("messageId", q.Built.MessageID)
	rec.Set("subject", clip(q.Subject, 200))
	rec.Set("toNames", q.Built.ToNames)
	rec.Set("undoUntil", undoUntil)
	if !q.SendAt.IsZero() {
		rec.Set("sendAt", q.SendAt)
	}
	rec.Set("state", "waiting")
	s.dropFailedOf(q.Draft)
	if err := s.app.Save(rec); err != nil {
		return res, fmt.Errorf("queue message: %w", err)
	}
	if !q.NoJob {
		m := jobs.Get(s.app)
		if m == nil {
			_ = s.app.Delete(rec)
			return res, fmt.Errorf("the job queue is not running")
		}
		if _, err := m.Enqueue(ctx, sendJob, rec.Id, due); err != nil {
			_ = s.app.Delete(rec)
			return res, err
		}
	}
	loc := s.householdZone()
	res = SendResult{Outbox: rec.Id, UndoUntil: rfc(undoUntil, loc)}
	if !q.SendAt.IsZero() {
		at := rfc(q.SendAt, loc)
		res.SendAt = &at
	}
	s.announce(q.Account.Id, "outbox")
	return res, nil
}

// dropFailedOf removes the failed rows of a draft that is being sent again: Open draft on a failed row leaves the row in
// Scheduled, and a second copy of the same message must not wait there (or be retried) next to the new one.
func (s *Service) dropFailedOf(draft string) {
	if draft == "" {
		return
	}
	recs, err := s.app.FindRecordsByFilter("outbox", "draft = {:d} && state = 'failed'", "", 0, 0, dbx.Params{"d": draft})
	if err != nil {
		return
	}
	for _, r := range recs {
		_ = s.app.Delete(r)
	}
}

// SendDraft sends a draft: version must be the one the person sees, sendAt (optional) is a Send later time.
func (s *Service) SendDraft(ctx context.Context, p *household.Person, id string, version int, sendAt *time.Time) (SendResult, error) {
	mu := s.draftLock(id)
	mu.Lock()
	defer mu.Unlock()
	rec, err := s.loadDraftRecord(p, id)
	if err != nil {
		return SendResult{}, err
	}
	d, err := s.draftOf(rec)
	if err != nil {
		return SendResult{}, err
	}
	if version != d.Version {
		return SendResult{}, &StaleError{Draft: d}
	}
	if len(d.To)+len(d.Cc)+len(d.Bcc) == 0 {
		return SendResult{}, fieldErr("to", "Add someone to send this to.")
	}
	now := s.now()
	var at time.Time
	if sendAt != nil {
		at = *sendAt
		if at.Before(now.Add(minSendLater)) || at.After(now.Add(maxSendLater)) {
			return SendResult{}, fieldErr("sendAt", "Pick a time from a minute to a year ahead.")
		}
	}
	acc, err := s.loadAccount(p, d.Account)
	if err != nil {
		return SendResult{}, router.NewForbiddenError("You may not send from that account.", nil)
	}
	if acc.GetString("state") == "reconnect" {
		return SendResult{}, router.NewApiError(http.StatusServiceUnavailable, "Sign in to this account again to send from it.", nil)
	}
	built, err := s.buildMessage(d, acc, true)
	if err != nil {
		return SendResult{}, err
	}
	res, err := s.enqueue(ctx, queueSpec{Account: acc, User: p.ID, Draft: id, Built: built, Subject: d.Subject, SendAt: at, Undo: undoWindow10})
	if err != nil {
		return res, err
	}
	return res, nil
}

func (s *Service) loadOutbox(p *household.Person, id string) (*core.Record, error) {
	rec, err := s.app.FindRecordById("outbox", id)
	if err != nil || rec.GetString("user") != p.ID {
		return nil, router.NewNotFoundError("That message is not waiting to be sent.", nil)
	}
	return rec, nil
}

// Undo takes a waiting message back: the row goes and the draft opens
// again. After sending has started it is a 409.
func (s *Service) Undo(ctx context.Context, p *household.Person, id string) (string, error) {
	rec, err := s.loadOutbox(p, id)
	if err != nil {
		return "", err
	}
	res, err := s.app.DB().NewQuery("DELETE FROM outbox WHERE id = {:id} AND state IN ('waiting', 'failed')").Bind(dbx.Params{"id": id}).Execute()
	if err != nil {
		return "", fmt.Errorf("undo %s: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", router.NewApiError(http.StatusConflict, "Already sent.", nil)
	}
	_, _ = s.app.DB().NewQuery("DELETE FROM jobs WHERE type = {:t} AND target = {:id} AND state = 'pending'").Bind(dbx.Params{"t": sendJob, "id": id}).Execute()
	s.announce(rec.GetString("account"), "outbox")
	return rec.GetString("draft"), nil
}

func (s *Service) viewOutbox(rec *core.Record) OutboxView {
	loc := s.householdZone()
	v := OutboxView{ID: rec.Id, Account: rec.GetString("account"), Draft: rec.GetString("draft"), Subject: rec.GetString("subject"), To: []string{},
		UndoUntil: rfc(rec.GetDateTime("undoUntil").Time(), loc), State: rec.GetString("state"), Error: rec.GetString("error")}
	_ = rec.UnmarshalJSONField("toNames", &v.To)
	if t := rec.GetDateTime("sendAt"); !t.IsZero() {
		at := rfc(t.Time(), loc)
		v.SendAt = &at
	}
	return v
}

// ListOutbox lists the person's waiting and failed messages. Scheduled ones are the rows with a sendAt.
func (s *Service) ListOutbox(p *household.Person) ([]OutboxView, error) {
	recs, err := s.app.FindRecordsByFilter("outbox", "user = {:u}", "undoUntil", 0, 0, dbx.Params{"u": p.ID})
	if err != nil {
		return nil, fmt.Errorf("list outbox: %w", err)
	}
	out := make([]OutboxView, 0, len(recs))
	for _, r := range recs {
		out = append(out, s.viewOutbox(r))
	}
	return out, nil
}

// RetryOutbox queues a failed message again.
func (s *Service) RetryOutbox(ctx context.Context, p *household.Person, id string) (OutboxView, error) {
	rec, err := s.loadOutbox(p, id)
	if err != nil {
		return OutboxView{}, err
	}
	res, err := s.app.DB().NewQuery("UPDATE outbox SET state = 'waiting', error = '' WHERE id = {:id} AND state = 'failed'").Bind(dbx.Params{"id": id}).Execute()
	if err != nil {
		return OutboxView{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return OutboxView{}, router.NewApiError(http.StatusConflict, "This message is not waiting for a retry.", nil)
	}
	if m := jobs.Get(s.app); m != nil {
		if _, err := m.Enqueue(ctx, sendJob, id, time.Time{}); err != nil {
			return OutboxView{}, err
		}
	}
	rec, _ = s.app.FindRecordById("outbox", id)
	s.announce(rec.GetString("account"), "outbox")
	return s.viewOutbox(rec), nil
}

// RescheduleOutbox changes the Send later time of a waiting scheduled message.
func (s *Service) RescheduleOutbox(p *household.Person, id string, sendAt time.Time) (OutboxView, error) {
	rec, err := s.loadOutbox(p, id)
	if err != nil {
		return OutboxView{}, err
	}
	now := s.now()
	if sendAt.Before(now.Add(minSendLater)) || sendAt.After(now.Add(maxSendLater)) {
		return OutboxView{}, fieldErr("sendAt", "Pick a time from a minute to a year ahead.")
	}
	if rec.GetString("state") != "waiting" || rec.GetDateTime("sendAt").IsZero() {
		return OutboxView{}, router.NewApiError(http.StatusConflict, "Only a scheduled message waiting to go can move.", nil)
	}
	res, err := s.app.DB().NewQuery("UPDATE outbox SET sendAt = {:at} WHERE id = {:id} AND state = 'waiting'").
		Bind(dbx.Params{"at": sendAt.UTC().Format("2006-01-02 15:04:05.000Z"), "id": id}).Execute()
	if err != nil {
		return OutboxView{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return OutboxView{}, router.NewApiError(http.StatusConflict, "Already sent.", nil)
	}
	due := sendAt
	if u := rec.GetDateTime("undoUntil").Time(); u.After(due) {
		due = u
	}
	_, _ = s.app.DB().NewQuery("UPDATE jobs SET runAfter = {:at} WHERE type = {:t} AND target = {:id} AND state = 'pending'").
		Bind(dbx.Params{"at": due.UTC().Format("2006-01-02 15:04:05.000Z"), "t": sendJob, "id": id}).Execute()
	if m := jobs.Get(s.app); m != nil {
		m.Poke()
	}
	rec, _ = s.app.FindRecordById("outbox", id)
	s.announce(rec.GetString("account"), "outbox")
	return s.viewOutbox(rec), nil
}

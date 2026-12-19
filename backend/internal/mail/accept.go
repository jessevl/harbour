// @file accept.go
// @description Acting on a finding (docs/api/mail.md, "Acting on a finding"): accept writes through the calendar service (an event, a patch of the instance it matched, an invitation), dismiss keeps the finding so it is not offered again, undo within 24 hours removes what accept made or reverts its patch. Each accept is one request and records what it wrote in `result`, with the ETags Undo compares.
// Used by: routes_findings.go.
//
// Nothing is written without a person's request, and nothing is written to a calendar the person may not write.
package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calendar"
	"harbour/internal/calstore/ical"
	"harbour/internal/extract"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

// undoWindow is how long after an accept it can be undone.
const undoWindow = 24 * time.Hour

// AcceptInput is the body of POST /api/mail/findings/{id}/accept.
type AcceptInput struct {
	Edits    json.RawMessage `json:"edits"`
	Calendar string          `json:"calendar"`
	// Response answers an invite finding: accepted (the default), tentative or declined.
	Response string `json:"response"`
	// Picks are the UIDs of the events of an `ics` finding to add (the finding offers all of them; at least one is needed).
	Picks []string `json:"picks"`
}

// resultObject is one object an accept wrote. Created objects are removed by Undo; the others are patched back with
// Revert. ETag is the object's ETag right after the write.
type resultObject struct {
	Collection string       `json:"collection"`
	ID         string       `json:"id"`
	ETag       string       `json:"etag"`
	Created    bool         `json:"created,omitempty"`
	Revert     *revertPatch `json:"revert,omitempty"`
}

type revertPatch struct {
	Scope        string                 `json:"scope"`
	RecurrenceID string                 `json:"recurrenceId,omitempty"`
	Changes      map[string]ical.Change `json:"changes"`
}

type findingResult struct {
	Kind    string         `json:"kind"`
	Objects []resultObject `json:"objects"`
	At      string         `json:"at"`
	By      string         `json:"by"`
	Outbox  string         `json:"outbox,omitempty"` // the REPLY of an accepted invitation, taken back with it by Undo
	Answer  string         `json:"answer,omitempty"` // an invitation's PARTSTAT as answered (accepted, tentative, declined), so the card says what was answered
}

func conflict(msg string) error { return router.NewApiError(http.StatusConflict, msg, nil) }

// loadFinding finds a finding the person may act on (the account's people) and locks its thread.
func (s *Service) loadFinding(p *household.Person, id string) (rec, thread, account *core.Record, unlock func(), err error) {
	rec, err = s.app.FindRecordById("mail_findings", id)
	if err != nil {
		return nil, nil, nil, nil, router.NewNotFoundError("That finding does not exist.", nil)
	}
	thread, account, err = s.loadThreadOfAccount(p, rec.GetString("thread"))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	mu := s.threadLock(thread.Id)
	mu.Lock()
	if rec, err = s.app.FindRecordById("mail_findings", id); err != nil {
		mu.Unlock()
		return nil, nil, nil, nil, router.NewNotFoundError("That finding does not exist.", nil)
	}
	return rec, thread, account, mu.Unlock, nil
}

// AcceptFinding performs the finding's action.
func (s *Service) AcceptFinding(ctx context.Context, p *household.Person, id string, in AcceptInput) (FindingView, error) {
	rec, thread, account, unlock, err := s.loadFinding(p, id)
	if err != nil {
		return FindingView{}, err
	}
	defer unlock()
	if s.cal == nil {
		return FindingView{}, router.NewApiError(http.StatusServiceUnavailable, "The calendar is not available.", nil)
	}
	switch st := rec.GetString("state"); {
	case st == StateAccepted:
		return FindingView{}, conflict("This is already added.")
	case st == extract.StateKnown:
		return FindingView{}, conflict("This is already in the calendar.")
	case st == extract.StateSuperseded || st == StateDismissed:
		return FindingView{}, conflict("A later message replaced this, or you dismissed it.")
	}
	v := viewerOfPerson(p)
	var res findingResult
	switch rec.GetString("kind") {
	case extract.KindEvent:
		res, err = s.acceptEvent(ctx, v, rec, in, account.GetString("owner"))
	case extract.KindInvite:
		res, err = s.acceptInvite(ctx, p, rec, in)
	case extract.KindIcs:
		res, err = s.acceptIcs(ctx, v, p, rec, in)
	default:
		err = conflict("There is nothing to do for this finding.")
	}
	if err != nil {
		return FindingView{}, err
	}
	res.At, res.By = time.Now().UTC().Format(time.RFC3339), p.ID
	if rec.GetString("kind") == extract.KindEvent {
		res.Kind = "event"
		if !res.Objects[0].Created {
			res.Kind = "patch"
		}
	}
	rec.Set("state", StateAccepted)
	rec.Set("result", res)
	rec.Set("actedBy", p.ID)
	rec.Set("actedAt", time.Now())
	if err := s.app.Save(rec); err != nil {
		return FindingView{}, fmt.Errorf("save finding %s: %w", rec.Id, err)
	}
	if _, err := s.settle(ctx, account, thread.Id); err != nil {
		return FindingView{}, err
	}
	return viewOfFinding(rec), nil
}

// acceptEvent adds an event finding to the calendar, or patches the instance it matched. owner is the mail account's
// owner ("" for the Home mailbox): an event in the reader's own mail that names no one is for them.
func (s *Service) acceptEvent(ctx context.Context, v visibility.Viewer, rec *core.Record, in AcceptInput, owner string) (findingResult, error) {
	payload, lang := readPayload(rec)
	ep := payload.Event
	if ep == nil {
		return findingResult{}, conflict("This finding has no event.")
	}
	if len(in.Edits) > 0 {
		if err := json.Unmarshal(in.Edits, ep); err != nil {
			return findingResult{}, router.NewBadRequestError("The edits are not readable.", nil)
		}
	}
	var m storedMatch
	if raw := rec.GetString("match"); raw != "" && raw != "null" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	if m.Object != "" {
		changes := map[string]ical.Change{}
		revert := map[string]ical.Change{}
		if car, ok := m.Changes["car"].(bool); ok {
			changes["car"] = ical.Change{From: jsonOf(!car), To: jsonOf(car)}
			revert["car"] = ical.Change{From: jsonOf(car), To: jsonOf(!car)}
		}
		if len(changes) == 0 {
			return findingResult{}, conflict("This is already in the calendar.")
		}
		obj, err := s.patchObject(ctx, v, m.Object, scopeOf(m.RecurrenceID), deref(m.RecurrenceID), changes, revert)
		if err != nil {
			return findingResult{}, err
		}
		return findingResult{Kind: "patch", Objects: []resultObject{obj}}, nil
	}
	collection, err := s.writableFamily(ctx, v, in.Calendar)
	if err != nil {
		return findingResult{}, err
	}
	ep.For = readerFor(ep.For, owner, v.User)
	return s.createEvent(ctx, v, rec, *ep, collection, lang)
}

func (s *Service) createEvent(ctx context.Context, v visibility.Viewer, rec *core.Record, ep eventPayload, collection, lang string) (findingResult, error) {
	ev := ical.Event{
		Summary: ep.Summary, Start: &ep.Start, End: ep.End, AllDay: ep.AllDay, Location: ep.Location, For: ep.For, Car: ep.Car,
		Source: s.messageIDOf(rec.GetString("message")),
	}
	if ep.Place != nil {
		ev.Place = *ep.Place
	}
	ev.Description = describe(ep.ArriveBy, lang)
	out, err := s.cal.Create(ctx, v, calendar.CreateInput{Collection: collection, Event: &ev})
	if err != nil {
		return findingResult{}, calendar.APIError(err)
	}
	return findingResult{Kind: "event", Objects: []resultObject{{Collection: out.Object.Collection, ID: out.Object.ID, ETag: out.Object.ETag, Created: true}}}, nil
}

// patchObject patches an event (series or one occurrence) and records how to patch it back.
func (s *Service) patchObject(ctx context.Context, v visibility.Viewer, id, scope, rid string, changes, revert map[string]ical.Change) (resultObject, error) {
	out, err := s.cal.Patch(ctx, v, id, calendar.PatchInput{Scope: scope, RecurrenceID: rid, Changes: changes}, "")
	if err != nil {
		return resultObject{}, calendar.APIError(err)
	}
	if len(out.Conflicts) > 0 {
		return resultObject{}, conflict("The event changed since this mail was read: " + strings.Join(out.Conflicts, ", ") + ".")
	}
	return resultObject{Collection: out.Object.Collection, ID: out.Object.ID, ETag: out.Object.ETag, Revert: &revertPatch{Scope: scope, RecurrenceID: rid, Changes: revert}}, nil
}

// DismissFinding keeps the finding as dismissed, so the same finding is not offered again.
func (s *Service) DismissFinding(ctx context.Context, p *household.Person, id string) (FindingView, error) {
	rec, thread, account, unlock, err := s.loadFinding(p, id)
	if err != nil {
		return FindingView{}, err
	}
	defer unlock()
	if st := rec.GetString("state"); st != extract.StateOffered && st != extract.StateKnown {
		return FindingView{}, conflict("Only a finding that is still offered can be dismissed.")
	}
	rec.Set("state", StateDismissed)
	rec.Set("actedBy", p.ID)
	rec.Set("actedAt", time.Now())
	if err := s.app.Save(rec); err != nil {
		return FindingView{}, fmt.Errorf("save finding %s: %w", id, err)
	}
	s.app.Logger().Info("mail: finding dismissed", "kind", rec.GetString("kind"), "confidence", rec.GetFloat("confidence"))
	if _, err := s.settle(ctx, account, thread.Id); err != nil {
		return FindingView{}, err
	}
	return viewOfFinding(rec), nil
}

// UndoFinding takes an accept back within 24 hours: what it created is removed (tombstones), what it patched is
// patched back, and the finding is offered again. It is a 409 after that, or when the objects changed since.
func (s *Service) UndoFinding(ctx context.Context, p *household.Person, id string) (FindingView, error) {
	rec, thread, account, unlock, err := s.loadFinding(p, id)
	if err != nil {
		return FindingView{}, err
	}
	defer unlock()
	st := rec.GetString("state")
	if st != StateAccepted && st != StateDismissed {
		return FindingView{}, conflict("There is nothing to undo.")
	}
	group := []*core.Record{rec}
	if st == StateAccepted {
		if time.Since(rec.GetDateTime("actedAt").Time()) > undoWindow {
			return FindingView{}, conflict("This was added more than a day ago. Change the event itself.")
		}
		if s.cal == nil {
			return FindingView{}, router.NewApiError(http.StatusServiceUnavailable, "The calendar is not available.", nil)
		}
		var res findingResult
		if err := json.Unmarshal([]byte(rec.GetString("result")), &res); err != nil {
			return FindingView{}, conflict("There is nothing to undo.")
		}
		v := viewerOfPerson(p)
		if err := s.undoObjects(ctx, v, res.Objects); err != nil {
			return FindingView{}, err
		}
		s.undoReply(ctx, p, res.Outbox)
	}
	for _, r := range group {
		r.Set("state", extract.StateOffered)
		r.Set("result", nil)
		r.Set("actedBy", "")
		r.Set("actedAt", nil)
		if err := s.app.Save(r); err != nil {
			return FindingView{}, fmt.Errorf("save finding %s: %w", r.Id, err)
		}
	}
	if err := s.reconcileUnlocked(ctx, thread.Id); err != nil {
		return FindingView{}, err
	}
	if _, err := s.settle(ctx, account, thread.Id); err != nil {
		return FindingView{}, err
	}
	fresh, err := s.app.FindRecordById("mail_findings", id)
	if err != nil {
		return FindingView{}, router.NewNotFoundError("That finding does not exist.", nil)
	}
	return viewOfFinding(fresh), nil
}

// undoObjects removes or reverts what an accept wrote. Every object is checked before any is changed.
func (s *Service) undoObjects(ctx context.Context, v visibility.Viewer, objs []resultObject) error {
	last := map[string]string{} // the newest ETag recorded per object: an accept may write one object twice
	for _, o := range objs {
		last[o.ID] = o.ETag
	}
	for id, etag := range last {
		cur, err := s.cal.Object(ctx, v, id)
		if err != nil {
			return conflict("The event was changed or removed since, so it was left as it is.")
		}
		if cur.ETag != etag {
			return conflict("The event was changed since, so it was left as it is.")
		}
	}
	for i := len(objs) - 1; i >= 0; i-- {
		o := objs[i]
		if o.Created {
			if err := s.cal.Delete(ctx, v, o.ID, "series", "", last[o.ID]); err != nil {
				return calendar.APIError(err)
			}
			continue
		}
		if o.Revert == nil {
			continue
		}
		if _, err := s.cal.Patch(ctx, v, o.ID, calendar.PatchInput{Scope: o.Revert.Scope, RecurrenceID: o.Revert.RecurrenceID, Changes: o.Revert.Changes}, ""); err != nil {
			return calendar.APIError(err)
		}
	}
	return nil
}

// ---- helpers -------------------------------------------------------------------------------------------------------

type storedPayload struct {
	Event *eventPayload `json:"event"`
	Lang  string        `json:"lang"`
}

func readPayload(rec *core.Record) (storedPayload, string) {
	var p storedPayload
	_ = json.Unmarshal([]byte(rec.GetString("payload")), &p)
	if p.Lang == "" {
		p.Lang = "en"
	}
	return p, p.Lang
}

func jsonOf(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func scopeOf(rid *string) string {
	if rid != nil {
		return "occurrence"
	}
	return "series"
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// messageIDOf is the Message-ID of an indexed message, as written in the mail.
func (s *Service) messageIDOf(messageID string) string {
	if m, err := s.app.FindRecordById("mail_messages", messageID); err == nil {
		return m.GetString("messageId")
	}
	return ""
}

// describe is the event's description: where to be and when.
func describe(arriveBy *string, lang string) string {
	if arriveBy == nil {
		return ""
	}
	if lang == "nl" {
		return "Wees er uiterlijk " + *arriveBy + "."
	}
	return "Be there by " + *arriveBy + "."
}

// writableFamily is the calendar an event is added to: the one asked for, else the Family calendar.
func (s *Service) writableFamily(ctx context.Context, v visibility.Viewer, want string) (string, error) {
	if want != "" {
		return want, nil
	}
	cols, err := s.cal.Collections(ctx, v)
	if err != nil {
		return "", calendar.APIError(err)
	}
	for _, c := range cols {
		if c.Kind == "calendar" && c.Family && c.Slug == "family" {
			return c.ID, nil
		}
	}
	return "", conflict("There is no Family calendar to add this to.")
}

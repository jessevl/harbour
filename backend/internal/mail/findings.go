// @file findings.go
// @description Findings of a message (docs/api/mail.md, Findings): what extract returns for a thread's cached messages is stored in `mail_findings` keyed by (message, key); a run replaces the findings that are still offered, known or superseded and keeps the ones a person acted on (accepted, dismissed). FindingView is their API shape.
// Used by: rollup.go (reconcile, thread detail), accept.go, routes_findings.go, facts.go; registered on the body hook in New.
//
// The payload column holds the kind's own object under its kind ({"event": {...}}) and the message's `lang`; the same
// object is the API's. Findings are suggestions: nothing here writes to a calendar, accept.go does when a person acts.
package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/calstore/ical"
	"harbour/internal/extract"
)

// Finding states beyond extract's.
const (
	StateAccepted  = "accepted"
	StateDismissed = "dismissed"
)

// eventPayload is the `event` of an event finding, as the API shows it.
type eventPayload struct {
	Summary  string         `json:"summary"`
	Start    ical.DateTime  `json:"start"`
	End      *ical.DateTime `json:"end"`
	AllDay   bool           `json:"allDay"`
	Location string         `json:"location"`
	Place    *string        `json:"place"`
	For      []string       `json:"for"`
	Car      bool           `json:"car"`
	ArriveBy *string        `json:"arriveBy"`
	RRule    *string        `json:"rrule"`
	Role     *string        `json:"role"`
}

// storedMatch is the `match` of an event finding: the instance it was compared with and what would change on it.
type storedMatch struct {
	Object       string         `json:"object"`
	RecurrenceID *string        `json:"recurrenceId"`
	Changes      map[string]any `json:"changes,omitempty"`
}

// FindingView is a finding as GET /api/mail/threads/{id} lists it.
type FindingView struct {
	ID           string          `json:"id"`
	Thread       string          `json:"thread"`
	Message      string          `json:"message"`
	Kind         string          `json:"kind"`
	State        string          `json:"state"`
	Confidence   float64         `json:"confidence"`
	Key          string          `json:"key"`
	Evidence     string          `json:"evidence"`
	Event        json.RawMessage `json:"event,omitempty"`
	Invite       json.RawMessage `json:"invite,omitempty"`
	Ics          json.RawMessage `json:"ics,omitempty"`
	Match        any             `json:"match"`
	Result       any             `json:"result"`
	Drift        any             `json:"drift"`
	SupersededBy *string         `json:"supersededBy"`
	Created      string          `json:"created"`
}

// viewOfFinding shapes a stored finding.
func viewOfFinding(r *core.Record) FindingView {
	v := FindingView{
		ID: r.Id, Thread: r.GetString("thread"), Message: r.GetString("message"), Kind: r.GetString("kind"), State: r.GetString("state"),
		Confidence: r.GetFloat("confidence"), Key: r.GetString("key"), Evidence: r.GetString("evidence"),
		Created: r.GetDateTime("created").Time().UTC().Format(time.RFC3339),
	}
	var payload map[string]json.RawMessage
	_ = json.Unmarshal([]byte(r.GetString("payload")), &payload)
	switch v.Kind {
	case extract.KindEvent:
		v.Event = payload["event"]
	case extract.KindInvite:
		v.Invite = payload["invite"]
	case extract.KindIcs:
		v.Ics = payload["ics"]
	}
	for field, dst := range map[string]*any{"match": &v.Match, "result": &v.Result, "drift": &v.Drift} {
		if raw := r.GetString(field); raw != "" && raw != "null" {
			_ = json.Unmarshal([]byte(raw), dst)
		}
	}
	if s := r.GetString("supersededBy"); s != "" {
		v.SupersededBy = &s
	}
	return v
}

// threadLock serialises the writers of one thread's findings (the sync worker's hook and a person's action).
func (s *Service) threadLock(thread string) *sync.Mutex {
	m, _ := s.findingLocks.LoadOrStore(thread, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// SetCalendar plugs in the calendar findings are compared with and accepted into, and gives it the lookup of
// X-HARBOUR-SOURCE (calendars.md, `source`).
func (s *Service) SetCalendar(c *calendar.Service) {
	s.cal = c
	c.SetSourceResolver(s.sourceOf)
}

// installFindings registers extraction on the body hook and the rollup on the thread answer.
func (s *Service) installFindings() {
	s.OnBody(func(ctx context.Context, msg *core.Record, _ []byte, _ string) {
		if thread := msg.GetString("thread"); thread != "" {
			// A failure here costs one thread its findings until the next body: it is logged, never fatal to the sync.
			if err := s.reconcileThread(ctx, thread); err != nil {
				s.app.Logger().Warn("mail: findings of thread", "thread", thread, "error", err)
			}
		}
	})
	s.SetThreadDetail(s.addRollup)
}

// ExtractMessage reads one message that was opened (not fetched ahead) for findings and refreshes its thread. The
// reader calls it after serving a body; a message whose body is not cached is skipped.
func (s *Service) ExtractMessage(ctx context.Context, messageID string) error {
	msg, err := s.app.FindRecordById("mail_messages", messageID)
	if err != nil {
		return nil // gone meanwhile
	}
	thread := msg.GetString("thread")
	if err := s.reconcileThread(ctx, thread); err != nil {
		return err
	}
	acc, err := s.app.FindRecordById("mail_accounts", msg.GetString("account"))
	if err != nil {
		return nil
	}
	_, err = s.settle(ctx, acc, thread)
	return err
}

// findingRows lists a thread's stored findings, oldest first.
func (s *Service) findingRows(threadID string) ([]*core.Record, error) {
	recs, err := s.app.FindRecordsByFilter("mail_findings", "thread = {:t}", "created,id", 0, 0, dbx.Params{"t": threadID})
	if err != nil {
		return nil, fmt.Errorf("list findings of thread %s: %w", threadID, err)
	}
	return recs, nil
}

func rowKey(message, key string) string { return message + "\x00" + key }

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// eventOf converts extract's event data to the API's.
func eventOf(e *extract.EventData) eventPayload {
	p := eventPayload{Summary: e.Title, AllDay: e.AllDay, For: nonNil(e.For), Car: e.Car, ArriveBy: e.ArriveBy, RRule: e.RRule, Role: e.Role}
	p.Start = dateTimeOf(e.Start, e.AllDay)
	if e.End != nil {
		end := dateTimeOf(*e.End, e.AllDay)
		p.End = &end
	}
	if e.Place != nil {
		p.Location, p.Place = e.Place.Text, e.Place.Ref
	}
	return p
}

// dateTimeOf writes a wall-clock value as an event time; the zone is added when the event is made.
func dateTimeOf(wall string, allDay bool) ical.DateTime {
	if allDay || len(wall) == 10 {
		return ical.DateTime{Date: wall[:min(10, len(wall))]}
	}
	return ical.DateTime{DateTime: wall}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// payloadOf builds the stored payload of a finding.
func payloadOf(f extract.Finding, lang string, tz string) ([]byte, error) {
	out := map[string]any{"lang": lang}
	switch f.Kind {
	case extract.KindEvent:
		p := eventOf(f.Event)
		if p.Start.DateTime != "" {
			p.Start.TZID = tz
		}
		if p.End != nil && p.End.DateTime != "" {
			p.End.TZID = tz
		}
		out["event"] = p
	case extract.KindInvite:
		out["invite"] = f.Invite
	case extract.KindIcs:
		out["ics"] = icsPayload(f.Ics, tz)
	}
	return json.Marshal(out)
}

// matchOf converts an event finding's match; recurrence ids become RFC 3339 times in the household's zone.
func matchOf(e *extract.EventData, loc *time.Location) *storedMatch {
	if e == nil || e.Match == nil {
		return nil
	}
	m := &storedMatch{Object: e.Match.Event}
	if e.Match.RecurrenceID != nil {
		if t, err := time.ParseInLocation("2006-01-02T15:04:05", *e.Match.RecurrenceID, loc); err == nil {
			rid := t.Format(time.RFC3339)
			m.RecurrenceID = &rid
		}
	}
	if e.Match.Changes.Car {
		m.Changes = map[string]any{"car": true}
	}
	return m
}

// icsEvent is one event of a calendar file as the API shows it; times carry the household's zone like an event finding's.
type icsEvent struct {
	UID      string         `json:"uid"`
	Summary  string         `json:"summary"`
	Start    ical.DateTime  `json:"start"`
	End      *ical.DateTime `json:"end"`
	AllDay   bool           `json:"allDay"`
	Location *string        `json:"location"`
	RRule    *string        `json:"rrule"`
	Known    bool           `json:"known"`
}

// icsPayload is the stored payload of a calendar-file finding: its name and its events.
func icsPayload(d *extract.IcsData, tz string) map[string]any {
	events := make([]icsEvent, 0, len(d.Events))
	for _, e := range d.Events {
		p := eventOf(&extract.EventData{Title: e.Title, Start: e.Start, End: e.End, AllDay: e.AllDay})
		if p.Start.DateTime != "" {
			p.Start.TZID = tz
		}
		if p.End != nil && p.End.DateTime != "" {
			p.End.TZID = tz
		}
		events = append(events, icsEvent{UID: e.UID, Summary: e.Title, Start: p.Start, End: p.End, AllDay: e.AllDay, Location: e.Location, RRule: e.RRule, Known: e.Known})
	}
	return map[string]any{"name": d.Name, "events": events}
}

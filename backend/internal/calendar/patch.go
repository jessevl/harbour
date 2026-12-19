// @file patch.go
// @description Changing and deleting events: per-property merge for the series and occurrence scopes, the series split of the following scope, moves between calendars, and deletes by scope.
// Used by: routes.go (PATCH and DELETE /api/calendar/events/{id}).
//
// Whole-object changes (following, a move, deleting a series) need If-Match; a stale one is 412 with the current object.
// A split is not one transaction (calstore has no multi-object write): the new object is written first, then the old
// one is cut, and the new one is removed again when the cut fails.
package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/recur"
	"harbour/internal/visibility"
)

// PatchInput is the body of PATCH /api/calendar/events/{id}.
type PatchInput struct {
	Scope        string                 `json:"scope"`
	RecurrenceID string                 `json:"recurrenceId"`
	Collection   string                 `json:"collection"`
	Changes      map[string]ical.Change `json:"changes"`
}

// PatchResult is the answer of a PATCH.
type PatchResult struct {
	Object    ObjectJSON  `json:"object"`
	Conflicts []string    `json:"conflicts"`
	Previous  *ObjectJSON `json:"previous,omitempty"` // a split: the series before recurrenceId
}

// Scopes of a change or delete.
const (
	scopeSeries     = "series"
	scopeOccurrence = "occurrence"
	scopeFollowing  = "following"
)

func checkScope(scope, rid string, recurs bool) (string, error) {
	if scope == "" {
		scope = scopeSeries
	}
	switch scope {
	case scopeSeries:
		return scope, nil
	case scopeOccurrence, scopeFollowing:
		if rid == "" {
			return "", badFields("recurrenceId is needed for this scope.", map[string]string{"recurrenceId": "required"})
		}
		if _, err := time.Parse(time.RFC3339, rid); err != nil {
			return "", badFields("recurrenceId must be an RFC 3339 time.", map[string]string{"recurrenceId": "not an RFC 3339 time"})
		}
		return scope, nil
	}
	return "", badFields("Unknown scope.", map[string]string{"scope": "series, occurrence or following"})
}

// preconditionFailed is 412 with the current object, so the client can show what changed.
func (s *Service) preconditionFailed(ctx context.Context, v visibility.Viewer, id string) error {
	data := map[string]any{}
	if f, err := s.facts(); err == nil {
		if oj, _, err := s.answer(ctx, v, id, f); err == nil {
			data["object"] = oj
		}
	}
	return &reqError{Status: http.StatusPreconditionFailed, Message: "Someone changed this since you opened it.", Data: data}
}

func needIfMatch(ifMatch string) error {
	if ifMatch == "" {
		return &reqError{Status: http.StatusPreconditionRequired, Message: "This change needs If-Match with the event's ETag."}
	}
	return nil
}

// editable loads an object the viewer may change as a whole (everything level, writable collection).
func (s *Service) editable(ctx context.Context, v visibility.Viewer, id string) (objectView, error) {
	ov, ok, err := s.openObject(ctx, v, id)
	if err != nil {
		return ov, err
	}
	if !ok {
		return ov, apiNotFound("Event")
	}
	if ov.Coll.ReadOnly || ov.Level < visibility.Everything {
		return ov, forbidden("You may not change this event.")
	}
	return ov, nil
}

// Patch changes an event.
func (s *Service) Patch(ctx context.Context, v visibility.Viewer, id string, in PatchInput, ifMatch string) (*PatchResult, error) {
	ov, err := s.editable(ctx, v, id)
	if err != nil {
		return nil, err
	}
	f, err := s.facts()
	if err != nil {
		return nil, err
	}
	scope, err := checkScope(in.Scope, in.RecurrenceID, true)
	if err != nil {
		return nil, err
	}
	if err := guardPlanPatch(v, ov, f, in, scope); err != nil {
		return nil, err
	}
	move := in.Collection != "" && in.Collection != ov.Obj.Collection
	if scope == scopeFollowing || move {
		if err := needIfMatch(ifMatch); err != nil {
			return nil, err
		}
		if ifMatch != ov.Obj.ETag && ifMatch != "*" {
			return nil, s.preconditionFailed(ctx, v, id)
		}
	}
	var dest view
	if move {
		if dest, err = s.writableCollection(ctx, v, in.Collection); err != nil {
			return nil, err
		}
	}
	if c, ok := in.Changes["termOnly"]; ok && string(c.To) == "true" && s.closedDays(ctx, f) == nil {
		return nil, errTermCalendar
	}
	if err := checkPeople(in.Changes, f); err != nil {
		return nil, err
	}

	res := &PatchResult{Conflicts: []string{}}
	targetID := id
	switch scope {
	case scopeFollowing:
		newID, prevID, conflicts, err := s.split(ctx, v, ov, f, in, ifMatch)
		if err != nil {
			return nil, err
		}
		res.Conflicts = conflicts
		if newID == "" { // recurrenceId was the first instance: the same as series
			targetID = prevID
		} else {
			targetID = newID
			if oj, _, err := s.answer(ctx, v, prevID, f); err == nil {
				res.Previous = oj
			}
		}
	default:
		var conflicts []string
		_, err := s.store.Edit(ctx, id, ifMatchFor(ifMatch, move), func(root *contentline.Component) error {
			var err error
			conflicts, err = ical.Apply(root, ical.Scope(scope), in.RecurrenceID, in.Changes, f.TZ)
			return err
		}, calstore.PutOptions{Via: "api", Actor: v.User})
		if err != nil {
			return nil, s.mapEdit(ctx, v, id, err)
		}
		if conflicts != nil {
			res.Conflicts = conflicts
		}
	}
	if move && scope != scopeFollowing {
		cur, err := s.store.ObjectByID(ctx, targetID)
		if err != nil {
			return nil, err
		}
		moved, err := s.store.Move(ctx, cur.Collection, cur.Href, dest.C.ID, cur.Href, cur.ETag, false)
		if err != nil {
			return nil, s.mapEdit(ctx, v, id, err)
		}
		targetID = moved.ID
	}
	s.afterWrite(ctx, ov.Obj.Collection)
	oj, _, err := s.answer(ctx, v, targetID, f)
	if err != nil {
		return nil, err
	}
	res.Object = *oj
	return res, nil
}

func ifMatchFor(ifMatch string, move bool) string {
	if ifMatch == "*" {
		return ""
	}
	return ifMatch
}

// mapEdit turns the store's precondition error into 412 with the current object, and wraps validation errors of Apply as 400.
func (s *Service) mapEdit(ctx context.Context, v visibility.Viewer, id string, err error) error {
	var invalid *ical.InvalidError
	switch {
	case errors.Is(err, calstore.ErrPrecondition):
		return s.preconditionFailed(ctx, v, id)
	case errors.As(err, &invalid), errors.As(err, new(*calstore.InvalidError)), errors.As(err, new(*calstore.UIDConflictError)), errors.Is(err, calstore.ErrNotFound), errors.Is(err, calstore.ErrReadOnly):
		return err
	}
	var rq *reqError
	if errors.As(err, &rq) {
		return err
	}
	// Apply's plain errors (unknown field, a bad value, an occurrence of a single event) are the caller's mistake.
	return badFields(err.Error(), map[string]string{"changes": err.Error()})
}

func checkPeople(changes map[string]ical.Change, f facts) error {
	fields := map[string]string{}
	if c, ok := changes["for"]; ok {
		var ids []string
		if json.Unmarshal(c.To, &ids) == nil {
			for _, id := range ids {
				if f.person(id) == nil {
					fields["for"] = "unknown person " + id
				}
			}
		}
	}
	if len(fields) > 0 {
		return badFields("Some fields are wrong.", fields)
	}
	return nil
}

// afterWrite queues the term-exdates job when the term calendar itself changed.
func (s *Service) afterWrite(ctx context.Context, collectionID string) {
	if s.termTouched(ctx, collectionID) {
		s.enqueueTermJob(ctx)
	}
}

// ---- the split ------------------------------------------------------------------------------------------------------

// split cuts the series before recurrenceId and starts a new object there with the changes applied. It returns the new
// object's id (empty when recurrenceId is the first instance, which is a series change of the old one) and the old id.
func (s *Service) split(ctx context.Context, v visibility.Viewer, ov objectView, f facts, in PatchInput, ifMatch string) (newID, oldID string, conflicts []string, err error) {
	oldID = ov.Obj.ID
	tz := f.TZ
	root, err := contentline.Parse(ov.Obj.Data)
	if err != nil {
		return "", oldID, nil, err
	}
	master := masterOf(root)
	if master == nil {
		return "", oldID, nil, badFields("The event has no master.", map[string]string{"event": "no VEVENT"})
	}
	rid, _ := time.Parse(time.RFC3339, in.RecurrenceID)
	first, ok := masterStart(root, tz)
	if !ok {
		return "", oldID, nil, badFields("The event has no start.", map[string]string{"event": "no DTSTART"})
	}
	if master.Get("RRULE") == nil && master.Get("RDATE") == nil {
		return "", oldID, nil, badFields("The event does not repeat.", map[string]string{"scope": "the event does not repeat"})
	}
	if !rid.After(first) {
		var cs []string
		_, err := s.store.Edit(ctx, oldID, ifMatchFor(ifMatch, false), func(r *contentline.Component) error {
			var err error
			cs, err = ical.Apply(r, ical.ScopeSeries, "", in.Changes, tz)
			return err
		}, calstore.PutOptions{Via: "api", Actor: v.User})
		if err != nil {
			return "", oldID, nil, s.mapEdit(ctx, v, oldID, err)
		}
		return "", oldID, cs, nil
	}

	rule := ""
	if l := master.Get("RRULE"); l != nil {
		rule = l.Value
	}
	total := ruleCount(rule)
	before := 0
	if rule != "" {
		if before, err = countBefore(root, master, first, rid, tz); err != nil {
			return "", oldID, nil, badFields("The recurrence cannot be expanded.", map[string]string{"rrule": err.Error()})
		}
		if total > 0 && before >= total {
			return "", oldID, nil, badFields("recurrenceId is not an instance.", map[string]string{"recurrenceId": "after the last instance"})
		}
	}
	startDT, _, _ := ical.Read(root, tz)
	if startDT.Start == nil {
		return "", oldID, nil, badFields("The event has no start.", map[string]string{"event": "no DTSTART"})
	}

	// The new object: everything of the old one, from recurrenceId on.
	nroot := root.Clone()
	nm := masterOf(nroot)
	uid := ical.NewUUID()
	for _, c := range nroot.Children {
		if c.Name == "VEVENT" {
			c.Set(contentline.NewTextLine("UID", uid))
		}
	}
	for _, c := range append([]*contentline.Component{}, nroot.Children...) {
		if c == nm || c.Name != "VEVENT" {
			continue
		}
		if t, ok := ridOf(nroot, c, tz); ok && t.Before(rid) {
			nroot.RemoveChild(c)
		}
	}
	keepFrom := func(t time.Time) bool { return !t.Before(rid) }
	filterDates(nroot, nm, "EXDATE", tz, keepFrom)
	filterDates(nroot, nm, "RDATE", tz, keepFrom)
	// A rule the caller sends is the whole new rule: it is compared with the old one as stored, not with the shortened one.
	if _, newRule := in.Changes["rrule"]; total > 0 && !newRule {
		nm.Set(contentline.NewLine("RRULE", withEnd(rule, total-before, "")))
	}
	moves := map[string]ical.Change{"start": {To: mustJSON(likeStart(rid, *startDT.Start, nroot, tz))}}
	if startDT.End != nil {
		end, _, err := instantOf(*startDT.End, root, tz)
		st, _, err2 := instantOf(*startDT.Start, root, tz)
		if err == nil && err2 == nil {
			moves["end"] = ical.Change{To: mustJSON(likeStart(rid.Add(end.Sub(st)), *startDT.End, nroot, tz))}
		}
	}
	if _, err := ical.Apply(nroot, ical.ScopeSeries, "", moves, tz); err != nil {
		return "", oldID, nil, badFields(err.Error(), map[string]string{"changes": err.Error()})
	}
	if len(in.Changes) > 0 {
		if conflicts, err = ical.Apply(nroot, ical.ScopeSeries, "", in.Changes, tz); err != nil {
			return "", oldID, nil, badFields(err.Error(), map[string]string{"changes": err.Error()})
		}
	}
	touch(nm)
	put, err := s.store.Put(ctx, ov.Obj.Collection, uid+".ics", nroot.Bytes(), calstore.PutOptions{Via: "api", Actor: v.User, IfNoneMatch: "*"})
	if err != nil {
		return "", oldID, nil, err
	}

	// Cut the old one.
	_, err = s.store.Edit(ctx, oldID, ifMatchFor(ifMatch, false), func(r *contentline.Component) error {
		return cutBefore(r, rid, before, tz)
	}, calstore.PutOptions{Via: "api", Actor: v.User})
	if err != nil {
		_ = s.store.Delete(ctx, put.Object.Collection, put.Object.Href, "")
		return "", oldID, nil, s.mapEdit(ctx, v, oldID, err)
	}
	return put.Object.ID, oldID, conflicts, nil
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// countBefore counts the rule's own instances from first up to (not including) rid, ignoring EXDATE, RDATE, overrides and term time.
func countBefore(root, master *contentline.Component, first, rid time.Time, tz *time.Location) (int, error) {
	stripped := contentline.NewComponent("VCALENDAR")
	for _, c := range root.Children {
		if c.Name != "VEVENT" {
			stripped.AddChild(c.Clone())
		}
	}
	m := master.Clone()
	m.Remove(func(l *contentline.Line) bool {
		return l.Name == "EXDATE" || l.Name == "RDATE" || l.Name == "X-HARBOUR-TERM-ONLY"
	})
	stripped.AddChild(m)
	insts, err := recur.Expand(stripped, recur.Options{From: first.Add(-time.Second), To: rid, Display: tz, MaxInstances: 20000})
	if err != nil {
		return 0, err
	}
	return len(insts), nil
}

// cutBefore ends the master before rid: the rule stops (COUNT cut to before, else UNTIL), and overrides, EXDATEs and RDATEs from rid on go.
func cutBefore(root *contentline.Component, rid time.Time, before int, tz *time.Location) error {
	m := masterOf(root)
	if m == nil {
		return fmt.Errorf("no master")
	}
	ev, _, err := ical.Read(root, tz)
	if err != nil || ev.Start == nil {
		return fmt.Errorf("the event has no start")
	}
	if l := m.Get("RRULE"); l != nil {
		if ruleCount(l.Value) > 0 {
			l.Value = withEnd(l.Value, before, "")
		} else {
			l.Value = withEnd(l.Value, 0, untilBefore(rid, *ev.Start, tz))
		}
	}
	for _, c := range append([]*contentline.Component{}, root.Children...) {
		if c == m || c.Name != "VEVENT" {
			continue
		}
		if t, ok := ridOf(root, c, tz); ok && !t.Before(rid) {
			root.RemoveChild(c)
		}
	}
	before2 := func(t time.Time) bool { return t.Before(rid) }
	filterDates(root, m, "EXDATE", tz, before2)
	filterDates(root, m, "RDATE", tz, before2)
	touch(m)
	return nil
}

// ---- delete ---------------------------------------------------------------------------------------------------------

// Delete removes an event, an occurrence or a tail of the series. A whole event goes to Recently deleted (deleted.go);
// an occurrence or a tail is an edit of the series (an EXDATE, a shorter rule), which the app undoes with another edit.
func (s *Service) Delete(ctx context.Context, v visibility.Viewer, id, scope, recurrenceID, ifMatch string) error {
	return s.remove(ctx, v, id, scope, recurrenceID, ifMatch, true)
}

// remove is Delete; `keep` false (`keep=0`, Undo of Duplicate) deletes a whole event without a kept copy in Recently deleted.
func (s *Service) remove(ctx context.Context, v visibility.Viewer, id, scope, recurrenceID, ifMatch string, keep bool) error {
	ov, err := s.editable(ctx, v, id)
	if err != nil {
		return err
	}
	f, err := s.facts()
	if err != nil {
		return err
	}
	if scope, err = checkScope(scope, recurrenceID, true); err != nil {
		return err
	}
	if err := guardPlanDelete(v, ov, scope); err != nil {
		return err
	}
	tz := f.TZ
	switch scope {
	case scopeSeries:
		if err := needIfMatch(ifMatch); err != nil {
			return err
		}
		if err := s.deleteKeeping(ctx, v, ov, ifMatch, keep); err != nil {
			return s.mapEdit(ctx, v, id, err)
		}
	case scopeOccurrence:
		rid, _ := time.Parse(time.RFC3339, recurrenceID)
		_, err := s.store.Edit(ctx, id, "", func(root *contentline.Component) error {
			return dropOccurrence(root, rid, tz)
		}, calstore.PutOptions{Via: "api", Actor: v.User})
		if err != nil {
			return s.mapEdit(ctx, v, id, err)
		}
	case scopeFollowing:
		if err := needIfMatch(ifMatch); err != nil {
			return err
		}
		rid, _ := time.Parse(time.RFC3339, recurrenceID)
		root, err := contentline.Parse(ov.Obj.Data)
		if err != nil {
			return err
		}
		first, _ := masterStart(root, tz)
		if !rid.After(first) {
			if err := s.deleteKeeping(ctx, v, ov, ifMatch, keep); err != nil {
				return s.mapEdit(ctx, v, id, err)
			}
			break
		}
		before := 0
		if m := masterOf(root); m != nil && m.Get("RRULE") != nil {
			if before, err = countBefore(root, m, first, rid, tz); err != nil {
				return badFields("The recurrence cannot be expanded.", map[string]string{"rrule": err.Error()})
			}
		}
		_, err = s.store.Edit(ctx, id, ifMatchFor(ifMatch, false), func(r *contentline.Component) error {
			return cutBefore(r, rid, before, tz)
		}, calstore.PutOptions{Via: "api", Actor: v.User})
		if err != nil {
			return s.mapEdit(ctx, v, id, err)
		}
	}
	s.afterWrite(ctx, ov.Obj.Collection)
	return nil
}

// dropOccurrence gives the instance an EXDATE and removes its override; an RDATE instance loses its RDATE instead.
func dropOccurrence(root *contentline.Component, rid time.Time, tz *time.Location) error {
	m := masterOf(root)
	if m == nil {
		return fmt.Errorf("no master")
	}
	if m.Get("RRULE") == nil && m.Get("RDATE") == nil {
		return fmt.Errorf("the event does not repeat")
	}
	for _, c := range append([]*contentline.Component{}, root.Children...) {
		if c == m || c.Name != "VEVENT" {
			continue
		}
		if t, ok := ridOf(root, c, tz); ok && t.Equal(rid) {
			root.RemoveChild(c)
		}
	}
	ev, _, err := ical.Read(root, tz)
	if err != nil || ev.Start == nil {
		return fmt.Errorf("the event has no start")
	}
	wasRDate := false
	for _, d := range ev.RDates {
		if t, _, err := instantOf(d, root, tz); err == nil && t.Equal(rid) {
			wasRDate = true
		}
	}
	if wasRDate {
		filterDates(root, m, "RDATE", tz, func(t time.Time) bool { return !t.Equal(rid) })
	} else {
		ex := append([]ical.DateTime{}, ev.ExDates...)
		ex = append(ex, likeStart(rid, *ev.Start, root, tz))
		if _, err := ical.Apply(root, ical.ScopeSeries, "", map[string]ical.Change{"exdates": {To: mustJSON(ex)}}, tz); err != nil {
			return err
		}
	}
	touch(m)
	return nil
}

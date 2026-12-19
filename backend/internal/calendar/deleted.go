// @file deleted.go
// @description Recently deleted events: the list of a person's restorable events of the last 30 days, Restore (from the list, or Undo of a delete by the event's id), Delete for good, and the purge the daily dav-purge job runs.
// Used by: routes.go (GET /api/calendar/deleted, POST /api/calendar/deleted/{id}/restore, DELETE /api/calendar/deleted/{id}, POST /api/calendar/events/{id}/restore), hooks.go (the purge).
//
// Who sees a kept event is who could change it now: a person who may write its calendar and sees the event at
// Everything (as editable asks of a live event). Anyone else gets nothing of it, not even that it exists: the list
// leaves it out and the other routes answer 404. Restoring never mails the guests; a cancellation sent with the delete
// stays sent, and the app says so.
package calendar

import (
	"context"
	"errors"
	"net/http"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/visibility"
)

// DeletedJSON is one row of Recently deleted: enough to recognise the event, never more than its restorer sees anyway.
type DeletedJSON struct {
	ID         string         `json:"id"`
	Object     string         `json:"object"`
	Collection string         `json:"collection"`
	Summary    string         `json:"summary"`
	Start      *ical.DateTime `json:"start,omitempty"`
	End        *ical.DateTime `json:"end,omitempty"`
	AllDay     bool           `json:"allDay"`
	Repeats    bool           `json:"repeats"`
	Guests     int            `json:"guests"`
	// DeletedBy is the person who deleted it ("" when not known); Via is "app" or "phone".
	DeletedBy string `json:"deletedBy"`
	Via       string `json:"via"`
	DeletedAt string `json:"deletedAt"`
}

// deletedLimit caps the list; thirty days of one household's deletes stay well under it.
const deletedLimit = 200

// keptView is a kept copy the viewer may see and restore, with its parsed text.
type keptView struct {
	D    calstore.Deleted
	Coll view
	Root *contentline.Component
}

// restorable checks a kept copy against the viewer: a writable calendar they see the event of at Everything.
func (s *Service) restorable(ctx context.Context, v visibility.Viewer, d calstore.Deleted, coll *view, f facts) (keptView, bool) {
	var cv view
	if coll != nil {
		cv = *coll
	} else {
		var ok bool
		var err error
		if cv, ok, err = s.viewOf(ctx, v, d.Collection); err != nil || !ok {
			return keptView{}, false
		}
	}
	if cv.ReadOnly || cv.C.Kind != "calendar" || cv.C.Source == "computed" {
		return keptView{}, false
	}
	root, err := contentline.Parse(d.Data)
	if err != nil {
		return keptView{}, false
	}
	ix, err := ical.ReadIndex(root, f.TZ)
	if err != nil {
		return keptView{}, false
	}
	if s.vis.ObjectLevel(v, &cv.C, cv.Level, ix) < visibility.Everything {
		return keptView{}, false
	}
	return keptView{D: d, Coll: cv, Root: root}, true
}

// RecentlyDeleted lists the viewer's restorable events deleted in the last 30 days, newest first.
func (s *Service) RecentlyDeleted(ctx context.Context, v visibility.Viewer) ([]DeletedJSON, error) {
	f, err := s.facts()
	if err != nil {
		return nil, err
	}
	cals, err := s.calendars(ctx, v)
	if err != nil {
		return nil, err
	}
	byID := map[string]view{}
	var ids []string
	for _, c := range cals {
		if !c.ReadOnly && c.C.Source != "computed" {
			byID[c.C.ID] = c
			ids = append(ids, c.C.ID)
		}
	}
	kept, err := s.store.DeletedIn(ctx, ids, time.Now().Add(-calstore.KeepDeleted), deletedLimit)
	if err != nil {
		return nil, err
	}
	out := []DeletedJSON{}
	for _, d := range kept {
		c := byID[d.Collection]
		kv, ok := s.restorable(ctx, v, d, &c, f)
		if !ok {
			continue
		}
		out = append(out, deletedJSON(kv, f))
	}
	return out, nil
}

func deletedJSON(kv keptView, f facts) DeletedJSON {
	out := DeletedJSON{ID: kv.D.ID, Object: kv.D.Object, Collection: kv.D.Collection, DeletedBy: kv.D.DeletedBy, Via: "app",
		DeletedAt: kv.D.DeletedAt.UTC().Format(time.RFC3339)}
	if kv.D.Via == "dav" {
		out.Via = "phone"
	}
	if f.person(kv.D.DeletedBy) == nil {
		out.DeletedBy = "" // someone since removed from the household
	}
	if m, _, err := ical.Read(kv.Root, f.TZ); err == nil {
		m = ical.ForClient(m, kv.Root, f.TZ)
		out.Summary, out.Start, out.End, out.AllDay = m.Summary, m.Start, m.End, m.AllDay
		out.Repeats = m.RRule != "" || len(m.RDates) > 0
		out.Guests = len(m.Attendees)
	}
	return out
}

// kept loads a kept copy by its id for the viewer; one they may not restore is not found.
func (s *Service) kept(ctx context.Context, v visibility.Viewer, id string, f facts) (keptView, error) {
	d, err := s.store.DeletedByID(ctx, id)
	if errors.Is(err, calstore.ErrNotFound) {
		return keptView{}, apiNotFound("Deleted event")
	}
	if err != nil {
		return keptView{}, err
	}
	if d.DeletedAt.Before(time.Now().Add(-calstore.KeepDeleted)) {
		return keptView{}, apiNotFound("Deleted event") // waiting for tonight's purge
	}
	kv, ok := s.restorable(ctx, v, *d, nil, f)
	if !ok {
		return keptView{}, apiNotFound("Deleted event")
	}
	return kv, nil
}

var errRestored = &reqError{Status: http.StatusConflict, Message: "This event is in the calendar again already."}

// Restore puts a kept event back in its calendar and answers it as GET /api/calendar/objects/{id} does. The text is
// touched as every edit is (DTSTAMP, LAST-MODIFIED, SEQUENCE), so the ETag moves even where the bytes would not.
func (s *Service) Restore(ctx context.Context, v visibility.Viewer, id string) (*ObjectJSON, error) {
	f, err := s.facts()
	if err != nil {
		return nil, err
	}
	kv, err := s.kept(ctx, v, id, f)
	if err != nil {
		return nil, err
	}
	res, err := s.store.Restore(ctx, kv.D.ID, func(root *contentline.Component) error {
		if m := masterOf(root); m != nil {
			touch(m)
		}
		return nil
	}, calstore.PutOptions{Via: "api", Actor: v.User})
	switch {
	case errors.Is(err, calstore.ErrExists):
		return nil, errRestored
	case errors.Is(err, calstore.ErrNotFound):
		return nil, apiNotFound("Deleted event")
	case err != nil:
		return nil, err
	}
	s.afterWrite(ctx, res.Object.Collection)
	oj, _, err := s.answer(ctx, v, res.Object.ID, f)
	return oj, err
}

// RestoreObject is Undo of a delete: it restores the newest kept copy of the event with that id. An event that is
// live again answers 409 through Restore (its UID is in the calendar), only to someone who may restore it.
func (s *Service) RestoreObject(ctx context.Context, v visibility.Viewer, objectID string) (*ObjectJSON, error) {
	d, err := s.store.LastDeletedOf(ctx, objectID)
	if errors.Is(err, calstore.ErrNotFound) {
		return nil, apiNotFound("Deleted event")
	}
	if err != nil {
		return nil, err
	}
	return s.Restore(ctx, v, d.ID)
}

// ForgetDeleted is Delete for good: the kept copy goes, and the event cannot be restored any more.
func (s *Service) ForgetDeleted(ctx context.Context, v visibility.Viewer, id string) error {
	f, err := s.facts()
	if err != nil {
		return err
	}
	if _, err := s.kept(ctx, v, id, f); err != nil {
		return err
	}
	return s.store.ForgetDeleted(ctx, id)
}

// deleteKeeping deletes an event as a person's delete, which Recently deleted keeps (unless `keep` is false: the copy a
// person has just made and takes back is not worth keeping).
func (s *Service) deleteKeeping(ctx context.Context, v visibility.Viewer, ov objectView, ifMatch string, keep bool) error {
	if !keep {
		return s.store.Delete(ctx, ov.Obj.Collection, ov.Obj.Href, ifMatchFor(ifMatch, false))
	}
	return s.store.DeleteKeeping(ctx, ov.Obj.Collection, ov.Obj.Href, ifMatchFor(ifMatch, false), calstore.Deleter{Person: v.User, Via: "api"})
}

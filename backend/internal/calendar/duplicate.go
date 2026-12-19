// @file duplicate.go
// @description Duplicating an event: the stored text is copied with a new UID and href, so every property Harbour does not know, the alarms, X-HARBOUR-FOR and the car come along. The guests, the organizer, the SEQUENCE, the per-occurrence overrides and X-HARBOUR-SOURCE do not: a copy is a new plan nobody has been told about, and it is not the mail the original came from. Same time, same repeat rule. A care plan's handoff, a care event and anything in a feed or a computed calendar cannot be duplicated.
// Used by: routes.go (POST /api/calendar/objects/{id}/duplicate).
package calendar

import (
	"context"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/recur"
	"harbour/internal/visibility"
)

// DuplicateInput is the body of POST /api/calendar/objects/{id}/duplicate.
type DuplicateInput struct {
	// Collection is where the copy goes; empty for the original's calendar, or the caller's own when that is not writable.
	Collection string `json:"collection"`
}

var errNoDuplicate = &reqError{Status: http.StatusConflict, Message: "This event cannot be duplicated."}

// duplicateText copies the stored text of an event for a new object. It fails for a care event.
func duplicateText(data []byte, uid string) ([]byte, error) {
	root, err := contentline.Parse(data)
	if err != nil {
		return nil, err
	}
	var master *contentline.Component
	for _, ch := range root.Children {
		if ch.Name == "VEVENT" && ch.Get("RECURRENCE-ID") == nil {
			master = ch
			break
		}
	}
	if master == nil {
		return nil, errNoDuplicate
	}
	for _, name := range []string{props.PropCarePlan, props.PropHandoff, props.PropCareKind} {
		if master.Get(name) != nil {
			return nil, errNoDuplicate
		}
	}
	for _, ch := range append([]*contentline.Component(nil), root.Children...) {
		if ch.Name == "VEVENT" && ch != master {
			root.RemoveChild(ch)
		}
	}
	drop := map[string]bool{"ATTENDEE": true, "ORGANIZER": true, "SEQUENCE": true, props.PropSource: true}
	master.Remove(func(l *contentline.Line) bool { return drop[strings.ToUpper(l.Name)] })
	stamp := ical.Now().UTC().Format("20060102T150405Z")
	master.Set(contentline.NewTextLine("UID", uid))
	master.Set(contentline.NewLine("DTSTAMP", stamp))
	master.Set(contentline.NewLine("CREATED", stamp))
	master.Set(contentline.NewLine("LAST-MODIFIED", stamp))
	return root.Bytes(), nil
}

// Duplicate copies an event the viewer may change as a whole.
func (s *Service) Duplicate(ctx context.Context, v visibility.Viewer, id string, in DuplicateInput) (*CreateResult, error) {
	ov, ok, err := s.openObject(ctx, v, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apiNotFound("Event")
	}
	if ov.Level < visibility.Everything {
		return nil, forbidden("You may not copy this event.")
	}
	if ov.Coll.C.Source == "ics" || (ov.Coll.C.Source == "computed" && ov.Coll.C.Computed != calstore.RemoteKind) {
		return nil, errNoDuplicate
	}
	f, err := s.facts()
	if err != nil {
		return nil, err
	}
	var dest view
	switch {
	case in.Collection != "":
		dest, err = s.writableCollection(ctx, v, in.Collection)
	case !ov.Coll.ReadOnly:
		dest = ov.Coll
	default:
		var c *calstore.Collection
		if c, err = s.store.CollectionBySlug(ctx, v.User, "calendar", "personal"); err == nil {
			dest, err = s.writableCollection(ctx, v, c.ID)
		}
	}
	if err != nil {
		return nil, err
	}
	uid := ical.NewUUID()
	text, err := duplicateText(ov.Obj.Data, uid)
	if err != nil {
		return nil, err
	}
	root, err := contentline.Parse(text)
	if err != nil {
		return nil, err
	}
	if _, _, _, err := recur.Span(root, f.TZ); err != nil {
		return nil, badFields("The recurrence cannot be expanded.", map[string]string{"rrule": err.Error()})
	}
	res, err := s.store.Put(ctx, dest.C.ID, uid+".ics", text, calstore.PutOptions{Via: "api", Actor: v.User, IfNoneMatch: "*"})
	if err != nil {
		return nil, err
	}
	// The copy of a past event is placed from its own instances, so the answer keeps the ones before today.
	out, insts, err := s.answerFrom(ctx, v, res.Object.ID, f, false)
	if err != nil {
		return nil, err
	}
	return &CreateResult{Object: *out, Instances: insts}, nil
}

func (s *Service) duplicateEvent(e *core.RequestEvent, v visibility.Viewer) error {
	var in DuplicateInput
	if e.Request.ContentLength != 0 {
		if err := bind(e, &in); err != nil {
			return err
		}
	}
	out, err := s.Duplicate(e.Request.Context(), v, e.Request.PathValue("id"), in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, out)
}

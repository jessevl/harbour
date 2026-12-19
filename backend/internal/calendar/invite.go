// @file invite.go
// @description POST /api/calendar/events/{id}/invitations (compose.md, "Invitations"): the calendar's one route into mail. The calendar defines Inviter and mail implements it, so the calendar never imports mail; the server plugs it in at wiring.
// Used by: routes.go (RegisterRoutes), internal/server (SetInviter).
package calendar

import (
	"context"
	"io"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/visibility"
)

// Inviter sends the invitation (or cancellation) of an event as iMIP from the viewer's mail account and answers the
// outbox row. body is the request's JSON.
type Inviter interface {
	InviteJSON(ctx context.Context, v visibility.Viewer, eventID string, body []byte) (any, error)
	// EventChanged is told of a write made through the API: before is nil for a new event and after is nil for a deleted
	// one. Mail sends the guests what they are owed (a request, a cancellation, and an update only when update is set).
	EventChanged(ctx context.Context, v visibility.Viewer, before, after *ObjectJSON, update bool)
}

// SetInviter plugs in mail; without it the route answers 503.
func (s *Service) SetInviter(i Inviter) { s.inviter = i }

func (s *Service) inviteEvent(e *core.RequestEvent, v visibility.Viewer) error {
	if s.inviter == nil {
		return router.NewApiError(http.StatusServiceUnavailable, "Mail is not available, so invitations cannot be sent.", nil)
	}
	body, err := io.ReadAll(http.MaxBytesReader(e.Response, e.Request.Body, 64<<10))
	if err != nil {
		return badFields("The request body is not readable.", map[string]string{"body": err.Error()})
	}
	out, err := s.inviter.InviteJSON(e.Request.Context(), v, e.Request.PathValue("id"), body)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusAccepted, out)
}

// told hands a write made through the API to mail, which decides whether guests are to hear of it. A failure is
// logged and never fails the write: the event is saved either way.
func (s *Service) told(ctx context.Context, v visibility.Viewer, before, after *ObjectJSON, update bool) {
	if s.inviter == nil || (before == nil && after == nil) {
		return
	}
	s.inviter.EventChanged(ctx, v, before, after, update)
}

// guestsOf reports whether the stored event has guests.
func guestsOf(o *ObjectJSON) bool { return o != nil && len(o.Master.Attendees) > 0 }

// beforeWrite reads the event as it is before a write, only when someone could be told of the write.
func (s *Service) beforeWrite(ctx context.Context, v visibility.Viewer, id string) *ObjectJSON {
	if s.inviter == nil {
		return nil
	}
	o, err := s.Object(ctx, v, id)
	if err != nil {
		return nil
	}
	return o
}

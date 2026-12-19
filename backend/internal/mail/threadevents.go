// @file threadevents.go
// @description The `events` of a thread's answer (mail.md): the events made from its mails, found by the calendar through their X-HARBOUR-SOURCE and filtered by visibility there. Nothing is stored on the thread.
// Used by: trays.go (GetThread).
package mail

import (
	"context"

	"harbour/internal/calendar"
	"harbour/internal/household"
)

// eventsOf lists the events made from the given messages. Without a calendar, or when the lookup fails, the thread
// answers without them: the line is a convenience and never fails the thread.
func (s *Service) eventsOf(p *household.Person, msgs []MessageView) []calendar.MailEventJSON {
	out := []calendar.MailEventJSON{}
	if s.cal == nil || len(msgs) == 0 {
		return out
	}
	ids := make([]string, 0, len(msgs))
	for _, m := range msgs {
		if m.MessageID != "" {
			ids = append(ids, m.MessageID)
		}
	}
	evs, err := s.cal.EventsFromMessages(context.Background(), viewerOfPerson(p), ids)
	if err != nil {
		s.app.Logger().Warn("mail: events of thread", "error", err)
		return out
	}
	return evs
}

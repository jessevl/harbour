// @file mailevents.go
// @description The events made from a thread's mails (mail.md, `events`): the live events whose X-HARBOUR-SOURCE (the `sourceMessage` index column) is one of the thread's Message-IDs, as the viewer may see them. The reverse of source.go: there the calendar asks mail for an event's thread, here mail asks the calendar for a thread's events.
// Used by: internal/mail (the thread's answer).
//
// X-HARBOUR-SOURCE is kept only at Everything (harbour-properties.json, level "everything"), so an event the viewer sees
// at a lower level is left out: listing it would tell where it came from, which its own answer hides.
package calendar

import (
	"context"
	"fmt"
	"time"

	"harbour/internal/calstore/ical"
	"harbour/internal/visibility"
)

// MailEventJSON is one event made from a mail of a thread.
type MailEventJSON struct {
	Collection string `json:"collection"`
	Object     string `json:"object"`
	Title      string `json:"title"`
	Start      string `json:"start"`
	End        string `json:"end"`
	AllDay     bool   `json:"allDay"`
}

// EventsFromMessages lists the events made from any of the given messages that the viewer sees at Everything, by
// start. The Message-IDs may carry their angle brackets.
func (s *Service) EventsFromMessages(ctx context.Context, v visibility.Viewer, messageIDs []string) ([]MailEventJSON, error) {
	out := []MailEventJSON{}
	seen := map[string]bool{}
	var ids []string
	for _, id := range messageIDs {
		if b := ical.BareMessageID(id); b != "" && !seen[b] {
			seen[b] = true
			ids = append(ids, b)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	objs, err := s.store.BySource(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("events from messages: %w", err)
	}
	if len(objs) == 0 {
		return out, nil
	}
	f, err := s.basics()
	if err != nil {
		return nil, err
	}
	views := map[string]*view{}
	for _, o := range objs {
		cv, ok := views[o.Collection]
		if !ok {
			vw, found, err := s.viewOf(ctx, v, o.Collection)
			if err != nil {
				return nil, err
			}
			if found && vw.C.Kind == "calendar" {
				cv = &vw
			}
			views[o.Collection] = cv
		}
		if cv == nil || s.vis.ObjectLevel(v, &cv.C, cv.Level, o.Index) < visibility.Everything {
			continue
		}
		out = append(out, MailEventJSON{
			Collection: o.Collection, Object: o.ID, Title: o.Index.Summary,
			Start: o.Index.DTStart.In(f.TZ).Format(time.RFC3339), End: o.Index.DTEnd.In(f.TZ).Format(time.RFC3339), AllDay: o.Index.AllDay,
		})
	}
	return out, nil
}

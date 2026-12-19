// @file source.go
// @description The `source` of an instance (calendars.md): the mail an event was made from, read from X-HARBOUR-SOURCE (the message's Message-ID), with its origin line "From a mail from De Berkhof". The mail package plugs in the lookup, so calendar never imports it. The thread is named only to a viewer who reads that mail; everyone who sees the event at Everything gets the line. Without a lookup, or with the message gone from the mail cache, the line is "From a mail".
// Used by: instances.go.
package calendar

import "harbour/internal/visibility"

// SourceJSON is where an event came from. Thread is empty when the viewer does not read that mail.
type SourceJSON struct {
	MessageID string `json:"messageId"`
	Thread    string `json:"thread"`
	Label     string `json:"label"`
}

// SourceResolver finds the thread of a message, when the viewer may read it, and the name of its sender ("De Berkhof");
// either may be empty.
type SourceResolver func(v visibility.Viewer, messageID string) (thread, sender string)

// SetSourceResolver plugs in mail's lookup; call it before the server starts.
func (s *Service) SetSourceResolver(r SourceResolver) { s.source = r }

// mailOrigin is the origin line of an event made from a mail.
func mailOrigin(sender string) string {
	if sender == "" {
		return "From a mail"
	}
	return "From a mail from " + sender
}

func (s *Service) sourceOf(v visibility.Viewer, messageID string) *SourceJSON {
	out := &SourceJSON{MessageID: messageID, Label: mailOrigin("")}
	if s.source != nil {
		thread, sender := s.source(v, messageID)
		out.Thread, out.Label = thread, mailOrigin(sender)
	}
	return out
}

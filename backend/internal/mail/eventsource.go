// @file eventsource.go
// @description The calendar's lookup of X-HARBOUR-SOURCE (calendars.md, `source`): the thread of the mail an event was made from, only when the viewer reads that thread, and who sent it. The sender is named by their card in the Family book (an organisation by its name, a person who works at a known place by the place, anyone else by their own name), else by the name in the message's From, else by the address. The calendar turns it into the origin line "From a mail from De Berkhof"; a viewer who does not read the mail gets the line without the thread.
// Used by: findings.go (SetCalendar gives it to the calendar).
package mail

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/household"
	"harbour/internal/visibility"
)

// sourceOf finds the message an event was made from. thread is empty for a viewer who does not read it; sender is
// empty when the message is no longer in the mail cache (the cache is never the truth, so the line then says less).
func (s *Service) sourceOf(v visibility.Viewer, messageID string) (thread, sender string) {
	bare := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(messageID), "<"), ">")
	var row struct {
		Thread   string `db:"thread"`
		FromAddr string `db:"fromAddr"`
		FromName string `db:"fromName"`
	}
	err := s.app.DB().NewQuery("SELECT thread, fromAddr, fromName FROM mail_messages WHERE messageId IN ({:a}, {:b}) AND thread != '' ORDER BY date ASC LIMIT 1").
		Bind(dbx.Params{"a": bare, "b": "<" + bare + ">"}).One(&row)
	if err != nil {
		return "", ""
	}
	sender = s.senderName(row.FromAddr, row.FromName)
	t, err := s.app.FindRecordById("mail_threads", row.Thread)
	if err == nil && s.canReadThread(&household.Person{ID: v.User, Role: v.Role}, t) {
		thread = t.Id
	}
	return thread, sender
}

// senderName names the sender of a mail as the household knows them.
func (s *Service) senderName(addr, display string) string {
	places, senders := s.familyBook(nil)
	for _, sd := range senders {
		if sd.Address != strings.ToLower(strings.TrimSpace(addr)) {
			continue
		}
		if sd.Place != nil {
			for _, p := range places {
				if p.Ref == *sd.Place && p.Name != "" {
					return p.Name
				}
			}
		}
		if sd.Name != "" {
			return sd.Name
		}
	}
	if name := strings.Trim(strings.TrimSpace(display), `"'`); name != "" {
		return name
	}
	return strings.TrimSpace(addr)
}

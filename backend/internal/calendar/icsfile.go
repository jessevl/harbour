// @file icsfile.go
// @description A calendar file stored event by event, as the file wrote it: the text of one event of a file (the series and its overrides, the time zones they name, the file's header without METHOD, no X-HARBOUR-* line a stranger wrote) and storing it in a calendar, or over the event already stored under its UID. Shared by the mail's calendar-file finding and the calendar's own import, so there is one importer.
// Used by: internal/mail (accept_ics.go) and importfile.go.
package calendar

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/visibility"
)

// FileObject is one event stored from a calendar file; Created is false when it replaced the event under its UID.
type FileObject struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
	ETag       string `json:"etag"`
	Created    bool   `json:"created"`
}

// IcsObjectText is the stored text of one event of a calendar file: a VCALENDAR with the file's own header lines
// (without METHOD), the time zones its lines name, and every VEVENT with that UID (the series and its overrides).
// The VEVENT lines are the file's, byte for byte, except X-HARBOUR-* lines, which only Harbour writes; the master gets
// X-HARBOUR-SOURCE when source (a mail's Message-ID) is given. False when the file has no event with that UID.
func IcsObjectText(file *contentline.Component, uid, source string) ([]byte, bool) {
	out := contentline.NewComponent("VCALENDAR")
	for _, l := range file.Lines {
		if l.Name != "METHOD" {
			out.Add(l.Clone())
		}
	}
	var events []*contentline.Component
	zones := map[string]bool{}
	for _, c := range file.Children {
		if c.Name != "VEVENT" {
			continue
		}
		if l := c.Get("UID"); l == nil || strings.TrimSpace(l.Value) != uid {
			continue
		}
		e := c.Clone()
		e.Remove(func(l *contentline.Line) bool { return props.IsHarbour(l.Name) })
		if l := e.Get("RECURRENCE-ID"); l == nil && source != "" {
			e.Add(contentline.NewLine(props.PropSource, source))
		}
		collectZones(e, zones)
		events = append(events, e)
	}
	if len(events) == 0 {
		return nil, false
	}
	for _, c := range file.Children {
		if c.Name == "VTIMEZONE" {
			if l := c.Get("TZID"); l != nil && zones[strings.TrimSpace(l.Value)] {
				out.AddChild(c.Clone())
			}
		}
	}
	for _, e := range events {
		out.AddChild(e)
	}
	return out.Bytes(), true
}

// collectZones notes every TZID a component and its alarms name.
func collectZones(c *contentline.Component, zones map[string]bool) {
	for _, l := range c.Lines {
		for _, v := range l.ParamValues("TZID") {
			zones[v] = true
		}
	}
	for _, ch := range c.Children {
		collectZones(ch, zones)
	}
}

// StoreFileEvent stores one event's text from a file: over the event stored under its UID that the viewer sees in
// full and may write, else as a new event in collection. calstore.ErrPrecondition when the UID's href in that
// collection is taken by an event the viewer cannot update.
func (s *Service) StoreFileEvent(ctx context.Context, v visibility.Viewer, collection, uid string, text []byte) (FileObject, error) {
	if old := s.storedByUID(ctx, v, []string{uid})[uid]; old != "" {
		out, _, err := s.ReplaceText(ctx, v, old, text)
		if err != nil {
			return FileObject{}, err
		}
		return FileObject{Collection: out.Collection, ID: out.ID, ETag: out.ETag}, nil
	}
	out, created, err := s.CreateText(ctx, v, collection, uid, text)
	if err != nil {
		return FileObject{}, err
	}
	return FileObject{Collection: out.Collection, ID: out.ID, ETag: out.ETag, Created: created}, nil
}

// storedByUID maps each UID that is already stored in an event the viewer sees in full and may write to that event's
// id (the oldest such, when a UID is in several calendars).
func (s *Service) storedByUID(ctx context.Context, v visibility.Viewer, uids []string) map[string]string {
	out := map[string]string{}
	if len(uids) == 0 {
		return out
	}
	vals := make([]any, len(uids))
	for i, u := range uids {
		vals[i] = u
	}
	var rows []struct {
		ID  string `db:"id"`
		UID string `db:"uid"`
	}
	err := s.app.DB().Select("id", "uid").From("dav_objects").
		Where(dbx.And(dbx.In("uid", vals...), dbx.HashExp{"component": "VEVENT", "deletedAt": ""})).
		OrderBy("created").All(&rows)
	if err != nil {
		return out
	}
	for _, r := range rows {
		if out[r.UID] != "" {
			continue
		}
		ov, ok, err := s.openObject(ctx, v, r.ID)
		if err != nil || !ok || ov.Level < visibility.Everything || ov.Coll.ReadOnly {
			continue
		}
		out[r.UID] = r.ID
	}
	return out
}

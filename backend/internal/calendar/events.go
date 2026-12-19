// @file events.go
// @description Creating events: from the panel's JSON or from a typed line the server parses again with the same grammar, with defaults, validation and the answer's next 62 days of instances.
// Used by: routes.go (POST /api/calendar/events).
package calendar

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
	"harbour/internal/extract/when"
	"harbour/internal/recur"
	"harbour/internal/visibility"
)

// CreateInput is the body of POST /api/calendar/events: an event, or a typed line.
type CreateInput struct {
	Collection string      `json:"collection"`
	Event      *ical.Event `json:"event"`
	Entry      *EntryInput `json:"entry"`
	// UID keeps the UID of an invitation that is stored (iMIP) so a later CANCEL or update finds it; not part of the JSON body.
	UID string `json:"-"`
}

// EntryInput is a typed line with the moment the client parsed it and the fields a person changed by clicking a chip.
type EntryInput struct {
	Text string `json:"text"`
	Now  string `json:"now"`
	// View is the first day (YYYY-MM-DD) of the week on screen; a bare weekday is read inside it when it is not the current week.
	View  string          `json:"view,omitempty"`
	Edits json.RawMessage `json:"edits"`
}

// CreateResult is the answer of a create.
type CreateResult struct {
	Object    ObjectJSON     `json:"object"`
	Instances []InstanceJSON `json:"instances"`
}

// writableCollection finds a collection the viewer may write.
func (s *Service) writableCollection(ctx context.Context, v visibility.Viewer, id string) (view, error) {
	cv, ok, err := s.viewOf(ctx, v, id)
	if err != nil {
		return view{}, err
	}
	if !ok || cv.C.Kind != "calendar" {
		return view{}, &reqError{Status: 404, Message: "Calendar not found."}
	}
	if cv.ReadOnly {
		return view{}, forbidden("You may not add events to this calendar.")
	}
	return cv, nil
}

// Create makes an event.
func (s *Service) Create(ctx context.Context, v visibility.Viewer, in CreateInput) (*CreateResult, error) {
	f, err := s.facts()
	if err != nil {
		return nil, err
	}
	var ev ical.Event
	collID := in.Collection
	switch {
	case in.Entry != nil:
		var cal string
		if ev, cal, err = s.fromEntry(ctx, v, f, in.Entry); err != nil {
			return nil, err
		}
		if collID == "" {
			slug, owner := "personal", v.User
			if cal == "family" {
				slug, owner = "family", ""
			}
			c, err := s.store.CollectionBySlug(ctx, owner, "calendar", slug)
			if err != nil {
				return nil, badFields("There is no calendar to put this in.", map[string]string{"collection": "not found"})
			}
			collID = c.ID
		}
	case in.Event != nil:
		ev = *in.Event
	default:
		return nil, badFields("Send an event or an entry.", map[string]string{"event": "required"})
	}
	if collID == "" {
		return nil, badFields("Choose a calendar.", map[string]string{"collection": "required"})
	}
	cv, err := s.writableCollection(ctx, v, collID)
	if err != nil {
		return nil, err
	}
	if err := s.normalize(&ev, f); err != nil {
		return nil, err
	}
	if ev.TermOnly && s.closedDays(ctx, f) == nil {
		return nil, errTermCalendar
	}
	if in.UID == "" {
		withDefaultReminder(&ev, &cv.C)
	}
	href := ""
	if in.UID != "" {
		ev.UID, href = in.UID, hrefOfUID(in.UID)
	} else {
		ev.UID = ical.NewUUID()
		href = ev.UID + ".ics"
	}
	root, err := ical.New(ev, ProdID)
	if err != nil {
		return nil, badFields(err.Error(), map[string]string{fieldOf(err): err.Error()})
	}
	if _, _, _, err := recur.Span(root, f.TZ); err != nil {
		return nil, badFields("The recurrence cannot be expanded.", map[string]string{"rrule": err.Error()})
	}
	res, err := s.store.Put(ctx, cv.C.ID, href, root.Bytes(), calstore.PutOptions{Via: "api", Actor: v.User, IfNoneMatch: "*"})
	if err != nil {
		return nil, err
	}
	out, insts, err := s.answer(ctx, v, res.Object.ID, f)
	if err != nil {
		return nil, err
	}
	return &CreateResult{Object: *out, Instances: insts}, nil
}

// fieldOf names the field an error from ical is about ("start: ..." gives start).
func fieldOf(err error) string {
	if i := strings.Index(err.Error(), ":"); i > 0 && i < 20 {
		return err.Error()[:i]
	}
	return "event"
}

// answer reads an object back for the viewer, with its instances in the next 62 days.
func (s *Service) answer(ctx context.Context, v visibility.Viewer, id string, f facts) (*ObjectJSON, []InstanceJSON, error) {
	return s.answerFrom(ctx, v, id, f, true)
}

// answerFrom is answer; with clip false it keeps the instances before today as well (a copy of a past event is placed from them).
func (s *Service) answerFrom(ctx context.Context, v visibility.Viewer, id string, f facts, clip bool) (*ObjectJSON, []InstanceJSON, error) {
	ov, ok, err := s.openObject(ctx, v, id)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, calstore.ErrNotFound
	}
	root, err := contentline.Parse(ov.Obj.Data)
	if err != nil {
		return nil, nil, err
	}
	oj, err := s.objectJSON(v, ov, root, f.TZ)
	if err != nil {
		return nil, nil, err
	}
	now := Now().In(f.TZ)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, f.TZ)
	insts, err := s.expand(v, f, ov, root, from.AddDate(-1, 0, 0), from.AddDate(0, 0, maxWindowDays), f.TZ, s.closedDays(ctx, f))
	if err != nil {
		return nil, nil, err
	}
	// The next 62 days only; the earlier year was needed to catch an event made in the past.
	kept := insts[:0]
	for _, in := range insts {
		if !clip || !in.end.Before(from) {
			kept = append(kept, in)
		}
	}
	if kept == nil {
		kept = []InstanceJSON{}
	}
	return &oj, kept, nil
}

// normalize applies the defaults and checks the event (calendars.md, Creating an event).
func (s *Service) normalize(ev *ical.Event, f facts) error {
	fields := map[string]string{}
	if ev.Start == nil || ev.Start.IsZero() {
		return badFields("An event needs a start.", map[string]string{"start": "required"})
	}
	st := *ev.Start
	if st.Date == "" && st.DateTime != "" && !strings.HasSuffix(st.DateTime, "Z") && st.TZID == "" {
		st.TZID = f.TZ.String()
	}
	ev.Start = &st
	start, allDay, err := instantOf(st, nil, f.TZ)
	if err != nil {
		return badFields(err.Error(), map[string]string{"start": err.Error()})
	}
	if ev.End == nil || ev.End.IsZero() {
		var end ical.DateTime
		if allDay {
			end = ical.DateTime{Date: start.In(f.TZ).AddDate(0, 0, 1).Format("2006-01-02")}
		} else {
			end = likeStart(start.Add(time.Hour), st, nil, f.TZ)
		}
		ev.End = &end
	} else {
		en := *ev.End
		if en.Date == "" && en.DateTime != "" && !strings.HasSuffix(en.DateTime, "Z") && en.TZID == "" {
			en.TZID = st.TZID
		}
		ev.End = &en
		end, endDay, err := instantOf(en, nil, f.TZ)
		switch {
		case err != nil:
			fields["end"] = err.Error()
		case endDay != allDay:
			fields["end"] = "the end must be a date when the start is"
		case end.Before(start):
			fields["end"] = "the end is before the start"
		}
	}
	for _, id := range ev.For {
		if f.person(id) == nil {
			fields["for"] = "unknown person " + id
		}
	}
	if len(fields) > 0 {
		return badFields("Some fields are wrong.", fields)
	}
	return nil
}

// fromEntry parses a typed line again, with the grammar of shared/when-vectors.json, and applies the person's edits.
func (s *Service) fromEntry(ctx context.Context, v visibility.Viewer, f facts, in *EntryInput) (ical.Event, string, error) {
	var ev ical.Event
	if strings.TrimSpace(in.Text) == "" {
		return ev, "", badFields("Type something first.", map[string]string{"entry.text": "required"})
	}
	now := Now()
	if t, err := time.Parse(time.RFC3339, in.Now); err == nil {
		if d := t.Sub(now); d > -5*time.Minute && d < 5*time.Minute {
			now = t
		}
	}
	wctx := when.Context{TZ: f.TZ, Now: now, Author: v.User, ViewStart: in.View}
	for _, p := range f.People {
		wctx.People = append(wctx.People, when.Person{ID: p.Id, Name: p.GetString("name"), Role: p.GetString("role"), Group: p.GetString("schoolGroup")})
	}
	wctx.Places = s.knownPlaces(ctx, v)
	wctx.Contacts = s.knownContacts(ctx, v)
	r := when.Parse(in.Text, wctx)
	if r.Start == "" {
		return ev, "", badFields("There is no date or time in the entry.", map[string]string{"entry.text": "no date or time found"})
	}
	ev.Summary = r.Title
	tzid := r.TZID
	if tzid == "" {
		tzid = f.TZ.String()
	}
	if r.AllDay {
		ev.Start = &ical.DateTime{Date: r.Start[:10]}
		if r.End != "" {
			ev.End = &ical.DateTime{Date: r.End[:10]}
		}
	} else {
		ev.Start = &ical.DateTime{DateTime: r.Start, TZID: tzid}
		if r.End != "" {
			ev.End = &ical.DateTime{DateTime: r.End, TZID: tzid}
		}
	}
	ev.For = r.For
	for _, g := range r.Guests {
		ev.Attendees = append(ev.Attendees, ical.Person{Email: g.Email, Name: g.Name, Partstat: "needs-action", Role: "req-participant"})
	}
	if r.Repeat != nil {
		ev.RRule = r.Repeat.RRule
		if r.Repeat.Until != "" {
			until := strings.ReplaceAll(r.Repeat.Until, "-", "")
			if !r.AllDay {
				if d, err := time.Parse("2006-01-02", r.Repeat.Until); err == nil {
					loc, _ := time.LoadLocation(tzid)
					if loc == nil {
						loc = f.TZ
					}
					until = recur.Resolve(d.Year(), d.Month(), d.Day(), 23, 59, 59, loc).UTC().Format("20060102T150405Z")
				}
			}
			ev.RRule = withEnd(ev.RRule, 0, until)
		}
		ev.TermOnly = r.Repeat.TermOnly
	}
	if r.Place != nil {
		ev.Location = r.Place.Text
		if r.Place.Ref != nil {
			ev.Place = *r.Place.Ref
		}
	}
	if len(in.Edits) > 0 && string(in.Edits) != "null" {
		if err := json.Unmarshal(in.Edits, &ev); err != nil {
			return ev, "", badFields("The edits are not readable.", map[string]string{"entry.edits": err.Error()})
		}
	}
	cal := r.Calendar
	if cal == "" {
		cal = "personal"
	}
	return ev, cal, nil
}

// knownPlaces are the organisations and homes of the cards the viewer reads, for "at VV Parkland".
func (s *Service) knownPlaces(ctx context.Context, v visibility.Viewer) []when.Place {
	set, _, err := s.books(ctx, v)
	if err != nil {
		return nil
	}
	var out []when.Place
	for id := range set {
		objs, err := s.store.List(ctx, id, true)
		if err != nil {
			continue
		}
		for _, o := range objs {
			if o.Index.Kind != "org" && o.Index.Kind != "group" {
				continue
			}
			root, err := contentline.Parse(o.Data)
			if err != nil {
				continue
			}
			card, err := vcard.Read(root)
			if err != nil {
				continue
			}
			out = append(out, when.Place{Ref: o.UID, Name: cardName(card), Aliases: nil})
		}
	}
	return out
}

// knownContacts are the people of the cards the viewer reads who have an address, for "with Wil".
func (s *Service) knownContacts(ctx context.Context, v visibility.Viewer) []when.Contact {
	set, _, err := s.books(ctx, v)
	if err != nil {
		return nil
	}
	var out []when.Contact
	for id := range set {
		objs, err := s.store.List(ctx, id, true)
		if err != nil {
			continue
		}
		for _, o := range objs {
			if o.Index.Kind == "org" || o.Index.Kind == "group" {
				continue
			}
			root, err := contentline.Parse(o.Data)
			if err != nil {
				continue
			}
			card, err := vcard.Read(root)
			if err != nil || len(card.Emails) == 0 {
				continue
			}
			out = append(out, when.Contact{Name: cardName(card), Email: card.Emails[0].Value})
		}
	}
	return out
}

// withDefaultReminder gives a new web event the calendar's default reminder, unless the event carries reminders of its own (an empty list, as the panel sends it for "None", is a choice and is kept). Invitations stored from mail keep what the organizer sent.
func withDefaultReminder(ev *ical.Event, c *calstore.Collection) {
	if ev.Reminders != nil || ev.Start == nil {
		return
	}
	trigger := c.AlarmTimed
	if ev.Start.Date != "" {
		trigger = c.AlarmDay
	}
	if trigger == "" {
		return
	}
	ev.Reminders = []ical.Reminder{{Trigger: trigger, Related: "start"}}
}

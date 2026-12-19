// @file google_calendar.go
// @description The Calendar API of the fake Google: calendarList (pages, hidden calendars only with showHidden), events.list (full listing, syncToken with paging and 410, iCalUID), events.get, events.insert, events.import, events.patch with If-Match (412) and events.delete (403 forbiddenForNonOrganizer for an event set to refuse); recurring series with a moved and a cancelled instance, written the way Google writes them.
// Used by: google.go.
package fakes

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type gCalendar struct {
	id, summary, color string
	primary, hidden    bool
	events             map[string]map[string]any
	changed            map[string]int // event id -> sequence of its last change
	seq                int
}

type gCalendars struct {
	order  []string
	cals   map[string]*gCalendar
	epoch  int             // sync tokens of an older epoch are gone
	refuse map[string]bool // event ids whose writes answer 403 forbiddenForNonOrganizer
}

func gTZ(local, tz string) map[string]any {
	return map[string]any{"dateTime": local, "timeZone": tz}
}

func newGCalendars() *gCalendars {
	c := &gCalendars{cals: map[string]*gCalendar{}, refuse: map[string]bool{}}
	const ams = "Europe/Amsterdam"
	main := c.add(GoogleAddress, GoogleAddress, "#9fe1e7", true)
	main.put(map[string]any{"id": "pottery", "iCalUID": "pottery@google.com", "summary": "Pottery", "description": "Bring the clay", "location": "Studio Klei",
		"start": gTZ("2026-11-10T10:00:00+01:00", ams), "end": gTZ("2026-11-10T11:30:00+01:00", ams), "colorId": "5",
		"reminders": map[string]any{"useDefault": false, "overrides": []any{map[string]any{"method": "popup", "minutes": 30}}}})
	main.put(map[string]any{"id": "birthday", "iCalUID": "birthday@google.com", "summary": "Oma's birthday", "start": map[string]any{"date": "2026-11-14"}, "end": map[string]any{"date": "2026-11-15"}, "transparency": "transparent"})
	main.put(map[string]any{"id": "meet", "iCalUID": "meet@google.com", "summary": "Parents' evening", "start": gTZ("2026-11-12T19:30:00+01:00", ams), "end": gTZ("2026-11-12T20:00:00+01:00", ams),
		"hangoutLink": "https://meet.google.com/fake-meet-link", "conferenceData": map[string]any{"conferenceId": "fake-meet-link"}, "visibility": "private"})
	main.put(map[string]any{"id": "choir", "iCalUID": "choir@google.com", "summary": "Choir", "start": gTZ("2026-11-12T19:00:00+01:00", ams), "end": gTZ("2026-11-12T20:30:00+01:00", ams),
		"recurrence": []any{"RRULE:FREQ=WEEKLY;BYDAY=TH;COUNT=8"}})
	main.put(map[string]any{"id": "choir_20261119T180000Z", "iCalUID": "choir@google.com", "recurringEventId": "choir", "summary": "Choir (moved)",
		"originalStartTime": gTZ("2026-11-19T19:00:00+01:00", ams), "start": gTZ("2026-11-19T20:00:00+01:00", ams), "end": gTZ("2026-11-19T21:30:00+01:00", ams)})
	main.put(map[string]any{"id": "choir_20261126T180000Z", "iCalUID": "choir@google.com", "recurringEventId": "choir", "status": "cancelled",
		"originalStartTime": gTZ("2026-11-26T19:00:00+01:00", ams)})
	fam := c.add("family.fake@group.calendar.google.com", "Family", "#f83a22", false)
	fam.put(map[string]any{"id": "swim", "iCalUID": "swim@google.com", "summary": "Swimming", "start": gTZ("2026-11-11T16:00:00+01:00", ams), "end": gTZ("2026-11-11T17:00:00+01:00", ams)})
	return c
}

func (c *gCalendars) add(id, summary, color string, primary bool) *gCalendar {
	cal := &gCalendar{id: id, summary: summary, color: color, primary: primary, events: map[string]map[string]any{}, changed: map[string]int{}}
	c.cals[id] = cal
	c.order = append(c.order, id)
	return cal
}

// put stores an event as a new revision.
func (cal *gCalendar) put(ev map[string]any) map[string]any {
	cal.seq++
	id, _ := ev["id"].(string)
	if _, ok := ev["status"]; !ok {
		ev["status"] = "confirmed"
	}
	ev["etag"] = `"` + strconv.Itoa(cal.seq*1000+7) + `"`
	ev["updated"] = "2026-11-01T08:00:00.000Z"
	ev["kind"] = "calendar#event"
	cal.events[id] = ev
	cal.changed[id] = cal.seq
	return ev
}

func (c *gCalendars) find(id string) (*gCalendar, map[string]any) {
	for _, cid := range c.order {
		if ev, ok := c.cals[cid].events[id]; ok {
			return c.cals[cid], ev
		}
	}
	return nil, nil
}

// ChangeEvent edits an event as if it were edited at Google (a shallow merge).
func (g *Google) ChangeEvent(id string, patch map[string]any) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if cal, ev := g.cal.find(id); ev != nil {
		for k, v := range patch {
			ev[k] = v
		}
		cal.put(ev)
	}
}

// AddEvent adds an event to a calendar as if it were made at Google.
func (g *Google) AddEvent(calendar string, ev map[string]any) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cal.cals[calendar].put(ev)
}

// DeleteEvent cancels an event as if it were deleted at Google.
func (g *Google) DeleteEvent(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if cal, ev := g.cal.find(id); ev != nil {
		ev["status"] = "cancelled"
		cal.put(ev)
	}
}

// Event returns a copy of an event as JSON-decoded values, nil when there is none.
func (g *Google) Event(id string) map[string]any {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ev := g.cal.find(id); ev != nil {
		return cloneMap(ev)
	}
	return nil
}

// EventByUID returns the master or single event with an iCalUID, nil when there is none.
func (g *Google) EventByUID(uid string) map[string]any {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, cid := range g.cal.order {
		for _, ev := range g.cal.cals[cid].events {
			if ev["iCalUID"] == uid && ev["recurringEventId"] == nil && ev["status"] != "cancelled" {
				return cloneMap(ev)
			}
		}
	}
	return nil
}

// AddCalendar adds a calendar to the account; a hidden one is listed only with showHidden=true, as at Google.
func (g *Google) AddCalendar(id, summary string, hidden bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cal.add(id, summary, "#7bd148", false).hidden = hidden
}

// RemoveCalendar takes a calendar out of the calendar list (as if it were deleted or unsubscribed at Google).
func (g *Google) RemoveCalendar(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, cid := range g.cal.order {
		if cid == id {
			g.cal.order = append(g.cal.order[:i], g.cal.order[i+1:]...)
			break
		}
	}
}

// RefuseWrites makes every change and delete of an event (and its instances) answer 403 forbiddenForNonOrganizer, as
// Google answers for an event the account was invited to.
func (g *Google) RefuseWrites(eventID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cal.refuse[eventID] = true
}

// ExpireCalendarSyncTokens makes every events sync token issued so far answer 410.
func (g *Google) ExpireCalendarSyncTokens() { g.mu.Lock(); g.cal.epoch++; g.mu.Unlock() }

func cloneMap(m map[string]any) map[string]any {
	b, _ := json.Marshal(m)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

const calPrefix = "/calendar/v3/"

func (g *Google) serveCalendar(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == calPrefix+"users/me/calendarList" {
		items := []any{}
		for _, id := range g.cal.order {
			c := g.cal.cals[id]
			if c.hidden && r.URL.Query().Get("showHidden") != "true" {
				continue // as Google: a calendar the person hid is listed only with showHidden
			}
			entry := map[string]any{"kind": "calendar#calendarListEntry", "id": c.id, "summary": c.summary, "primary": c.primary, "backgroundColor": c.color, "accessRole": "owner"}
			if c.hidden {
				entry["hidden"] = true
			}
			items = append(items, entry)
		}
		page, next := paginate(items, r.URL.Query().Get("pageToken"), g.PageSize)
		out := map[string]any{"kind": "calendar#calendarList", "items": page}
		if next != "" {
			out["nextPageToken"] = next
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	rest, ok := strings.CutPrefix(p, calPrefix+"calendars/")
	calID, tail, found := strings.Cut(rest, "/events")
	cal := g.cal.cals[calID]
	if !ok || !found || cal == nil {
		gError(w, http.StatusNotFound, "NOT_FOUND", "Not Found", "notFound")
		return
	}
	var body map[string]any
	if r.Method == "POST" || r.Method == "PATCH" || r.Method == "PUT" {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		_ = json.Unmarshal(raw, &body)
		g.logWrite(r, body)
	} else if r.Method == "DELETE" {
		g.logWrite(r, nil)
	}
	id := strings.TrimPrefix(tail, "/")
	switch {
	case tail == "" && r.Method == "GET":
		g.listEvents(w, r, cal)
	case tail == "" && r.Method == "POST":
		g.insertEvent(w, cal, body, false)
	case id == "import" && r.Method == "POST":
		g.insertEvent(w, cal, body, true)
	case r.Method == "GET":
		if ev := cal.events[id]; ev != nil {
			writeJSON(w, http.StatusOK, ev)
			return
		}
		gError(w, http.StatusNotFound, "NOT_FOUND", "Not Found", "notFound")
	case (r.Method == "PATCH" || r.Method == "DELETE") && g.cal.refuse[strings.SplitN(id, "_", 2)[0]]:
		gError(w, http.StatusForbidden, "PERMISSION_DENIED", "You need to have writer access to this calendar.", "forbiddenForNonOrganizer")
	case r.Method == "PATCH" || r.Method == "DELETE":
		g.changeEvent(w, r, cal, id, body)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (g *Google) listEvents(w http.ResponseWriter, r *http.Request, cal *gCalendar) {
	q := r.URL.Query()
	var items []map[string]any
	token := q.Get("syncToken")
	since := 0
	if token != "" {
		ep, sq, ok := splitToken(token, "sync")
		if !ok || ep != g.cal.epoch || sq > cal.seq {
			gError(w, http.StatusGone, "GONE", "Sync token is no longer valid, a full sync is required.", "fullSyncRequired")
			return
		}
		since = sq
	}
	ids := make([]string, 0, len(cal.events))
	for id := range cal.events {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ev := cal.events[id]
		cancelled := ev["status"] == "cancelled"
		switch {
		case q.Get("iCalUID") != "":
			if ev["iCalUID"] != q.Get("iCalUID") || (cancelled && q.Get("showDeleted") != "true") {
				continue
			}
		case token != "":
			if cal.changed[id] <= since {
				continue
			}
		case cancelled && ev["recurringEventId"] == nil:
			continue // a full listing has no deleted events, only cancelled instances of a series
		}
		items = append(items, ev)
	}
	page, next := paginate(items, q.Get("pageToken"), g.PageSize)
	out := map[string]any{"kind": "calendar#events", "items": page, "timeZone": "Europe/Amsterdam"}
	if next != "" {
		out["nextPageToken"] = next
	} else {
		out["nextSyncToken"] = "sync-" + strconv.Itoa(g.cal.epoch) + "-" + strconv.Itoa(cal.seq)
	}
	writeJSON(w, http.StatusOK, out)
}

func splitToken(tok, prefix string) (epoch, seq int, ok bool) {
	parts := strings.Split(tok, "-")
	if len(parts) != 3 || parts[0] != prefix {
		return 0, 0, false
	}
	e, err1 := strconv.Atoi(parts[1])
	s, err2 := strconv.Atoi(parts[2])
	return e, s, err1 == nil && err2 == nil
}

// paginate cuts a page of size n starting at the offset a page token names.
func paginate[T any](items []T, token string, n int) ([]T, string) {
	start := 0
	if token != "" {
		start, _ = strconv.Atoi(strings.TrimPrefix(token, "p"))
	}
	start = min(max(start, 0), len(items))
	end := min(start+max(n, 1), len(items))
	if end < len(items) {
		return items[start:end], "p" + strconv.Itoa(end)
	}
	return items[start:end], ""
}

func (g *Google) insertEvent(w http.ResponseWriter, cal *gCalendar, body map[string]any, imp bool) {
	if body == nil {
		gError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Bad Request", "invalid")
		return
	}
	id := g.next("ev")
	body["id"] = id
	if body["iCalUID"] == nil {
		if imp {
			gError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Missing iCalUID", "required")
			return
		}
		body["iCalUID"] = id + "@google.com"
	}
	writeJSON(w, http.StatusOK, cal.put(body))
}

// instance makes the exception event for an instance id of a recurring master ("<master>_<start>"), as Google does when an
// instance is first changed or deleted.
func (cal *gCalendar) instance(id string) map[string]any {
	master, suffix, ok := strings.Cut(id, "_")
	m := cal.events[master]
	if !ok || m == nil || m["recurrence"] == nil {
		return nil
	}
	orig := map[string]any{}
	var start time.Time
	if t, err := time.Parse("20060102T150405Z", suffix); err == nil {
		start = t
		orig["dateTime"], orig["timeZone"] = t.Format(time.RFC3339), "UTC"
	} else if t, err := time.Parse("20060102", suffix); err == nil {
		start = t
		orig["date"] = t.Format("2006-01-02")
	} else {
		return nil
	}
	ev := map[string]any{"id": id, "iCalUID": m["iCalUID"], "recurringEventId": master, "originalStartTime": orig, "summary": m["summary"]}
	ms, me := m["start"].(map[string]any), m["end"].(map[string]any)
	if d, ok := ms["date"].(string); ok {
		t0, _ := time.Parse("2006-01-02", d)
		t1, _ := time.Parse("2006-01-02", me["date"].(string))
		ev["start"], ev["end"] = map[string]any{"date": start.Format("2006-01-02")}, map[string]any{"date": start.Add(t1.Sub(t0)).Format("2006-01-02")}
	} else {
		a, _ := time.Parse(time.RFC3339, ms["dateTime"].(string))
		b, _ := time.Parse(time.RFC3339, me["dateTime"].(string))
		ev["start"], ev["end"] = map[string]any{"dateTime": start.Format(time.RFC3339), "timeZone": "UTC"}, map[string]any{"dateTime": start.Add(b.Sub(a)).Format(time.RFC3339), "timeZone": "UTC"}
	}
	return ev
}

func (g *Google) changeEvent(w http.ResponseWriter, r *http.Request, cal *gCalendar, id string, body map[string]any) {
	ev := cal.events[id]
	if ev == nil {
		if ev = cal.instance(id); ev == nil {
			gError(w, http.StatusNotFound, "NOT_FOUND", "Not Found", "notFound")
			return
		}
	} else if m := r.Header.Get("If-Match"); m != "" && m != ev["etag"] {
		gError(w, http.StatusPreconditionFailed, "FAILED_PRECONDITION", "Precondition Failed", "conditionNotMet")
		return
	}
	if r.Method == "DELETE" {
		if ev["status"] == "cancelled" {
			gError(w, http.StatusGone, "GONE", "Resource has been deleted", "deleted")
			return
		}
		ev["status"] = "cancelled"
		cal.put(ev)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	for k, v := range body {
		ev[k] = v
	}
	writeJSON(w, http.StatusOK, cal.put(ev))
}

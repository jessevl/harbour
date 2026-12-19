// @file microsoft_events.go
// @description The fake Graph's calendar side: the calendar list, calendarView delta (full listing in pages, then deltas with tombstones, 410 for an expired token), events by id, instances of a series (occurrences and exceptions, daily and weekly patterns), and writes with If-Match.
// Used by: microsoft.go (routes).
//
// A write to an occurrence id (`<series>.occ.<date>`) makes an exception, as Graph does; deleting one cancels that
// occurrence. The series master lists cancelled occurrences as `OID.<series>.<date>` in cancelledOccurrences.
package fakes

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const graphBase = "https://graph.microsoft.com/v1.0"

func (m *Microsoft) calendars(w http.ResponseWriter, r *http.Request) {
	all := []any{
		map[string]any{"id": "cal-default", "name": "Calendar", "color": "auto", "isDefaultCalendar": true, "canEdit": true},
		map[string]any{"id": "cal-birthdays", "name": "Birthdays", "color": "lightPink", "isDefaultCalendar": false, "canEdit": false},
	}
	if m.CalendarPage <= 0 {
		writeJSON(w, http.StatusOK, map[string]any{"value": all})
		return
	}
	skip, _ := strconv.Atoi(r.URL.Query().Get("$skip"))
	skip = min(max(skip, 0), len(all))
	end := min(skip+m.CalendarPage, len(all))
	out := map[string]any{"value": all[skip:end]}
	if end < len(all) {
		out["@odata.nextLink"] = graphBase + "/me/calendars?$skip=" + strconv.Itoa(end)
	}
	writeJSON(w, http.StatusOK, out)
}

func str(v any) string { s, _ := v.(string); return s }

func intOf(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

func window(q url.Values) (from, to time.Time, ok bool) {
	parse := func(s string) (time.Time, bool) {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t, true
		}
		return parseGraphTime(s, "UTC")
	}
	from, ok1 := parse(q.Get("startDateTime"))
	to, ok2 := parse(q.Get("endDateTime"))
	return from, to, ok1 && ok2
}

func overlaps(e *msEvent, from, to time.Time) bool {
	if e.Type == "seriesMaster" {
		return e.Start.Before(to)
	}
	return e.Start.Before(to) && (e.End.After(from) || e.End.Equal(e.Start) && !e.Start.Before(from))
}

// calendarDelta pages the calendar view, then hands out a delta link.
func (m *Microsoft) calendarDelta(w http.ResponseWriter, r *http.Request) {
	d, q := m.data, r.URL.Query()
	cal := r.PathValue("id")
	if cal != "cal-default" && cal != "cal-birthdays" {
		graphError(w, http.StatusNotFound, "ErrorItemNotFound", "The specified object was not found in the store.")
		return
	}
	from, to, ok := window(q)
	var items []any
	since, offset, startVer := -1, 0, d.ver
	switch {
	case q.Get("$deltatoken") != "":
		n, err := strconv.Atoi(strings.TrimPrefix(q.Get("$deltatoken"), "d"))
		if err != nil || n < d.floor {
			graphError(w, http.StatusGone, "syncStateNotFound", "The sync state generated is not found. The sync state is either too old or is not valid.")
			return
		}
		since = n
	case !ok:
		graphError(w, http.StatusBadRequest, "BadRequest", "The request must include startDateTime and endDateTime.")
		return
	}
	if sk := q.Get("$skiptoken"); sk != "" {
		parts := strings.SplitN(strings.TrimPrefix(sk, "s"), "_", 2)
		offset, _ = strconv.Atoi(parts[0])
		if len(parts) == 2 {
			startVer, _ = strconv.Atoi(parts[1])
		}
		if q.Get("$deltatoken") == "" {
			since = -1
		}
	}
	if cal == "cal-default" {
		items = d.deltaItems(since, from, to)
	}
	page := 100
	if p := strings.TrimPrefix(r.Header.Get("Prefer"), "odata.maxpagesize="); p != r.Header.Get("Prefer") {
		if n, err := strconv.Atoi(strings.Split(p, ",")[0]); err == nil && n > 0 {
			page = n
		}
	}
	offset = min(offset, len(items))
	end := min(offset+page, len(items))
	out := map[string]any{"@odata.context": graphBase + "/$metadata#Collection(event)", "value": items[offset:end]}
	base := fmt.Sprintf("%s/me/calendars/%s/calendarView/delta", graphBase, cal)
	switch {
	case end < len(items):
		v := url.Values{"startDateTime": {q.Get("startDateTime")}, "endDateTime": {q.Get("endDateTime")}, "$skiptoken": {fmt.Sprintf("s%d_%d", end, startVer)}}
		if q.Get("$deltatoken") != "" {
			v = url.Values{"$deltatoken": {q.Get("$deltatoken")}, "$skiptoken": {fmt.Sprintf("s%d_%d", end, startVer)}}
		}
		out["@odata.nextLink"] = base + "?" + v.Encode()
	default:
		out["@odata.deltaLink"] = base + "?$deltatoken=d" + strconv.Itoa(startVer)
	}
	writeJSON(w, http.StatusOK, out)
}

// deltaItems lists what a delta reports: everything in the window for since < 0, else what changed after since.
func (d *msData) deltaItems(since int, from, to time.Time) []any {
	var items []any
	for _, id := range sortedKeys(d.events) {
		e := d.events[id]
		if since >= 0 && e.Ver <= since {
			continue
		}
		if since < 0 && !overlaps(e, from, to) {
			continue
		}
		if e.Type == "seriesMaster" {
			items = append(items, d.firstOccurrence(e))
			continue
		}
		items = append(items, e.render(d))
	}
	if since >= 0 {
		for _, t := range d.tombs {
			if t.Ver > since && t.Kind == "event" {
				items = append(items, map[string]any{"id": t.ID, "@removed": map[string]any{"reason": "deleted"}})
			}
		}
	}
	return items
}

func (m *Microsoft) getEvent(w http.ResponseWriter, r *http.Request) {
	e := m.find(r.PathValue("id"))
	if e == nil {
		graphError(w, http.StatusNotFound, "ErrorItemNotFound", "The specified object was not found in the store.")
		return
	}
	w.Header().Set("ETag", e.Etag)
	writeJSON(w, http.StatusOK, e.render(m.data))
}

// find returns an event, or the occurrence an `.occ.` id names (not stored).
func (m *Microsoft) find(id string) *msEvent {
	d := m.data
	if e := d.events[id]; e != nil {
		return e
	}
	if i := strings.Index(id, ".occ."); i > 0 {
		if master := d.events[id[:i]]; master != nil && master.Type == "seriesMaster" {
			return d.occurrenceAt(master, id[i+5:])
		}
	}
	return nil
}

func (m *Microsoft) instances(w http.ResponseWriter, r *http.Request) {
	master := m.data.events[r.PathValue("id")]
	from, to, ok := window(r.URL.Query())
	switch {
	case master == nil || master.Type != "seriesMaster":
		graphError(w, http.StatusNotFound, "ErrorItemNotFound", "The specified object was not found in the store.")
		return
	case !ok:
		graphError(w, http.StatusBadRequest, "BadRequest", "The request must include startDateTime and endDateTime.")
		return
	}
	items := []any{}
	for _, e := range m.data.occurrences(master, from, to) {
		items = append(items, e.render(m.data))
	}
	writeJSON(w, http.StatusOK, map[string]any{"value": items})
}

func applyEvent(e *msEvent, b map[string]any) {
	for k, v := range b {
		switch k {
		case "subject":
			e.Subject = str(v)
		case "body":
			if bm, ok := v.(map[string]any); ok {
				e.BodyType, e.Body = str(bm["contentType"]), str(bm["content"])
			}
		case "start", "end":
		case "isAllDay":
			e.AllDay, _ = v.(bool)
		case "location":
			if lm, ok := v.(map[string]any); ok {
				e.Location = str(lm["displayName"])
			}
		case "showAs":
			e.ShowAs = str(v)
		case "sensitivity":
			e.Sensitivity = str(v)
		case "isReminderOn":
			e.Reminder, _ = v.(bool)
		case "reminderMinutesBeforeStart":
			e.Mins = intOf(v)
		case "categories":
			e.Categories = nil
			for _, c := range asList(v) {
				e.Categories = append(e.Categories, str(c))
			}
		case "recurrence":
			e.Recurrence, _ = v.(map[string]any)
		case "attendees":
			e.Attendees = asList(v)
		case "transactionId", "@odata.type":
		default:
			e.Extra[k] = v
		}
	}
	if s, ok := b["start"].(map[string]any); ok {
		if t, ok := parseGraphTime(str(s["dateTime"]), str(s["timeZone"])); ok {
			dur := e.End.Sub(e.Start)
			e.Start, e.TZ = t, str(s["timeZone"])
			e.End = t.Add(dur)
		}
	}
	if s, ok := b["end"].(map[string]any); ok {
		if t, ok := parseGraphTime(str(s["dateTime"]), str(s["timeZone"])); ok {
			e.End = t
		}
	}
	if e.Recurrence != nil && e.Type == "singleInstance" {
		e.Type = "seriesMaster"
	}
}

func (m *Microsoft) createEvent(w http.ResponseWriter, r *http.Request) {
	b, ok := readBody(r)
	if !ok {
		graphError(w, http.StatusBadRequest, "BadRequest", "Invalid JSON.")
		return
	}
	m.logWrite(r, b)
	d := m.data
	d.counter++
	id := fmt.Sprintf("ev-new-%04d", d.counter)
	e := &msEvent{ID: id, ICalUID: "fakems-" + id + "@outlook.com", Calendar: r.PathValue("id"), BodyType: "text", ShowAs: "busy", Sensitivity: "normal",
		Type: "singleInstance", Extra: map[string]any{}, TZ: "UTC"}
	applyEvent(e, b)
	d.put(e)
	writeJSON(w, http.StatusCreated, e.render(d))
}

func (m *Microsoft) patchEvent(w http.ResponseWriter, r *http.Request) {
	b, ok := readBody(r)
	if !ok {
		graphError(w, http.StatusBadRequest, "BadRequest", "Invalid JSON.")
		return
	}
	m.logWrite(r, b)
	e := m.find(r.PathValue("id"))
	if e == nil {
		graphError(w, http.StatusNotFound, "ErrorItemNotFound", "The specified object was not found in the store.")
		return
	}
	if e.Type == "occurrence" { // changing one occurrence makes it an exception
		e.ID, e.Type, e.Etag = e.Series+".exc."+strings.TrimPrefix(e.ID, e.Series+".occ."), "exception", ""
	} else if im := r.Header.Get("If-Match"); im != "" && im != e.Etag {
		graphError(w, http.StatusPreconditionFailed, "ErrorIrresolvableConflict", "The specified object was changed since it was read.")
		return
	}
	applyEvent(e, b)
	m.data.put(e)
	writeJSON(w, http.StatusOK, e.render(m.data))
}

func (m *Microsoft) deleteEvent(w http.ResponseWriter, r *http.Request) {
	m.logWrite(r, nil)
	id := r.PathValue("id")
	d := m.data
	if i := strings.Index(id, ".occ."); i > 0 && d.events[id] == nil { // cancel one occurrence
		master := d.events[id[:i]]
		if master == nil {
			graphError(w, http.StatusNotFound, "ErrorItemNotFound", "The specified object was not found in the store.")
			return
		}
		master.CancelledDates = append(master.CancelledDates, id[i+5:])
		d.put(master)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if e := d.events[id]; e != nil && r.Header.Get("If-Match") != "" && r.Header.Get("If-Match") != e.Etag {
		graphError(w, http.StatusPreconditionFailed, "ErrorIrresolvableConflict", "The specified object was changed since it was read.")
		return
	}
	if !d.removeEvent(id) {
		graphError(w, http.StatusNotFound, "ErrorItemNotFound", "The specified object was not found in the store.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

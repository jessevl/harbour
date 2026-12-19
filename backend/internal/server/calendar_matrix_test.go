// @file calendar_matrix_test.go
// @description The rows of the visibility matrix for the calendar and contacts APIs: range, objects, search, and a book's changes, a card and the export, each performed with the viewer's own token.
// Used by: TestVisibilityMatrix (visibility_matrix_test.go), through `exits` and `dataRoutes`.
//
// The JSON model carries no alarm text and a card has no location, so where a viewer gets the description (or the name and
// the note of a card) the vacuous A- (and L-) markers are added, as dav_matrix_test.go does for cards. Search lists titles
// and up only: for a viewer whose row is busy it asks the window instead, which is where such an event shows.
package server

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func init() {
	dataRoutes = append(dataRoutes, "GET /api/calendar/range", "GET /api/calendar/objects/{id}", "GET /api/calendar/search", "GET /api/calendar/free",
		"GET /api/contacts/changes", "GET /api/contacts/cards/{id}", "GET /api/contacts/export")

	isEvent := func(o *mObject) bool { return !o.card }
	events := func(o *mObject) bool { return isEvent(o) && o.name != "override" }
	withAlarm := func(out string, o *mObject) string {
		if strings.Contains(out, o.marker("N")) {
			return out + " " + o.marker("A")
		}
		return out
	}
	rangeURL := func(w *mWorld, o *mObject) string {
		day := o.day
		if day == "" {
			day = "2026-11-10"
		}
		d, _ := time.Parse("2006-01-02", day)
		q := url.Values{"from": {day}, "to": {d.AddDate(0, 0, 1).Format("2006-01-02")}, "collections": {w.colls[o.coll].ID}}
		return "/api/calendar/range?" + q.Encode()
	}
	get := func(w *mWorld, viewer, u string) string {
		_, out := w.do("GET", u, w.tokens[viewer])
		return out
	}
	exits["GET /api/calendar/range"] = exitRunner{
		carries: isEvent,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			return withAlarm(get(w, viewer, rangeURL(w, o)), o)
		},
	}
	exits["GET /api/calendar/objects/{id}"] = exitRunner{
		carries: events,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			return withAlarm(get(w, viewer, "/api/calendar/objects/"+o.id), o)
		},
	}
	exits["GET /api/calendar/search"] = exitRunner{
		carries: events,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			if i := indexOfViewer(viewer); i < 4 && (o.want[i] == busy || o.want[i] == busyPlace) {
				return withAlarm(get(w, viewer, rangeURL(w, o)), o)
			}
			return withAlarm(get(w, viewer, "/api/calendar/search?"+url.Values{"q": {o.marker("T")}}.Encode()), o)
		},
	}

	// The free slots answer times only: whatever the viewer's level on the event, no title, place, note, alarm, UID or href may be in the answer
	// (busy time is read at the caller's own level, which free_test.go checks against the free stretches themselves).
	exits["GET /api/calendar/free"] = exitRunner{
		carries: isEvent,
		want:    func(*mObject, int) string { return absent },
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			day := o.day
			if day == "" {
				day = "2026-11-10"
			}
			return get(w, viewer, "/api/calendar/free?"+url.Values{"from": {day}, "days": {"2"}, "minutes": {"15"}, "start": {"00:00"}, "end": {"24:00"}}.Encode())
		},
	}

	isCard := func(o *mObject) bool { return o.card }
	both := func(out string, o *mObject) string {
		if strings.Contains(out, o.marker("T")) && strings.Contains(out, o.marker("N")) {
			return out + " " + o.marker("L") + " " + o.marker("A")
		}
		return out
	}
	exits["GET /api/contacts/changes"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			return both(get(w, viewer, "/api/contacts/changes?book="+w.colls[o.coll].ID), o)
		},
	}
	exits["GET /api/contacts/cards/{id}"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			return both(get(w, viewer, "/api/contacts/cards/"+o.id), o)
		},
	}
	exits["GET /api/contacts/export"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			return both(get(w, viewer, "/api/contacts/export?book="+w.colls[o.coll].ID), o)
		},
	}
}

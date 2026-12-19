// @file routes_matrix_test.go
// @description The remaining rows of the visibility matrix: the calendar routes (status, birthdays, the answers of the event writes) and the contacts routes (books, coming-up, with-us, duplicates, the 412 answers of move and merge) that carry calendar or contact data.
// Used by: TestVisibilityMatrix (visibility_matrix_test.go), through `exits` and `dataRoutes`.
//
// Routes that answer with counts, ids or an event's instances have no L-/N-/A- text, so the vacuous markers are added
// where the JSON carries the title (and the place for Everything), as calendar_matrix_test.go does. A viewer who is not
// meant to see an event at some level gets the row from the window instead, since that is where such an event shows.
// POST /api/calendar/events, POST /api/contacts/cards and /homes echo only what the caller sent, so they have no row.
package server

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/testutil"
)

// pinClock fixes the clock of the calendar package, so "the next 60 days" and "coming up" are the same on every run.
func pinClock(t *testing.T) {
	t.Helper()
	old := calendar.Now
	calendar.Now = func() time.Time { return time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { calendar.Now = old })
}

// placeUID is the card every event of the matrix is placed at (one card per event, so the five-instance limit of With us never hides a row).
func placeUID(o *mObject) string { return "uid-place-" + o.name + "_@matrix" }

var matrixSetup sync.Map // world + key -> done

func once(w *mWorld, key string, fn func()) {
	if _, loaded := matrixSetup.LoadOrStore(w.app.DataDir()+"/"+key, true); !loaded {
		fn()
	}
}

func init() {
	dataRoutes = append(dataRoutes,
		"GET /api/calendar/status", "GET /api/calendar/birthdays",
		"PATCH /api/calendar/events/{id}",
		"GET /api/contacts/books", "GET /api/contacts/coming-up", "GET /api/contacts/cards/{id}/with-us",
		"GET /api/contacts/duplicates", "POST /api/contacts/cards/{id}/move", "POST /api/contacts/merge", "PATCH /api/contacts/cards/{id}")

	isEvent := func(o *mObject) bool { return !o.card }
	events := func(o *mObject) bool { return isEvent(o) && o.name != "override" }
	isCard := func(o *mObject) bool { return o.card }
	rowOf := func(viewer string, o *mObject) string {
		if i := indexOfViewer(viewer); i < 4 {
			return o.want[i]
		}
		return absent
	}
	day := func(o *mObject) string {
		if o.day != "" {
			return o.day
		}
		return "2026-11-10"
	}
	rangeOf := func(w *mWorld, viewer string, o *mObject) string {
		d, _ := time.Parse("2006-01-02", day(o))
		q := url.Values{"from": {day(o)}, "to": {d.AddDate(0, 0, 1).Format("2006-01-02")}, "collections": {w.colls[o.coll].ID}}
		_, out := w.do("GET", "/api/calendar/range?"+q.Encode(), w.tokens[viewer])
		return out
	}
	withAlarm := func(out string, o *mObject) string {
		if strings.Contains(out, o.marker("N")) {
			return out + " " + o.marker("A")
		}
		return out
	}
	// inst: an instance carries the title, and the location only at Everything; the notes and the alarm are vacuous there.
	inst := func(out string, o *mObject) string {
		if strings.Contains(out, o.marker("L")) {
			return out + " " + o.marker("N") + " " + o.marker("A")
		}
		return out
	}
	// ownView is what a viewer is rightly given of the event: the window answer, which the range rows already prove.
	ownView := func(w *mWorld, viewer string, o *mObject) string { return withAlarm(rangeOf(w, viewer, o), o) }
	// asLevel turns an answer of a route that lists instances into a row: at Everything, and only there, the answer
	// itself is the row; at a lower level it must not hold the event at all or the row fails with a leaked note.
	asLevel := func(w *mWorld, viewer string, o *mObject, body string, titlesOK bool) string {
		switch want := rowOf(viewer, o); want {
		case absent:
			return body
		case everyting:
			if strings.Contains(body, o.marker("T")) {
				return inst(body, o)
			}
			return ownView(w, viewer, o)
		case titles:
			if !titlesOK && strings.Contains(body, o.id) {
				return ownView(w, viewer, o) + " " + o.marker("N") // listed below Everything: the link is the leak
			}
			return ownView(w, viewer, o) + " " + body
		default: // busy, busy-place: the event must not be in the answer
			if strings.Contains(body, o.id) {
				return ownView(w, viewer, o) + " " + o.marker("N")
			}
			return ownView(w, viewer, o)
		}
	}

	// ---- status: counts must be the counts of what the range shows ----------------------------------------------------
	exits["GET /api/calendar/status"] = exitRunner{
		carries: isEvent,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			d, _ := time.Parse("2006-01-02", day(o))
			q := url.Values{"from": {day(o)}, "to": {d.AddDate(0, 0, 1).Format("2006-01-02")}}
			_, st := w.do("GET", "/api/calendar/status?"+q.Encode(), w.tokens[viewer])
			_, rg := w.do("GET", "/api/calendar/range?"+q.Encode(), w.tokens[viewer])
			var status struct{ Events int }
			var rng struct{ Instances []struct{ Status string } }
			if json.Unmarshal([]byte(st), &status) == nil && json.Unmarshal([]byte(rg), &rng) == nil {
				n := 0
				for _, in := range rng.Instances {
					if in.Status != "cancelled" {
						n++
					}
				}
				if status.Events != n {
					t.Errorf("status as %s on %s counts %d events, the window shows %d", viewer, day(o), status.Events, n)
				}
			}
			return ownView(w, viewer, o)
		},
	}

	echo := func(w *mWorld, viewer string, o *mObject, code int, body string) string {
		if rowOf(viewer, o) == absent {
			return body
		}
		if rowOf(viewer, o) == everyting && (code < 300 || code == 412) && strings.Contains(body, o.marker("T")) {
			return withAlarm(body, o)
		}
		return ownView(w, viewer, o) + " " + body
	}
	exits["PATCH /api/calendar/events/{id}"] = exitRunner{
		carries: events,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			// A stale If-Match on a "following" change answers 412 with the current object (data.object).
			code, body := w.do2("PATCH", "/api/calendar/events/"+o.id, w.tokens[viewer],
				`{"scope":"following","recurrenceId":"`+day(o)+`T`+o.hour+`:00:00+01:00","changes":{"summary":{"to":"x"}}}`, map[string]string{"If-Match": `"stale"`})
			return echo(w, viewer, o, code, body)
		},
	}
	// ---- cards ---------------------------------------------------------------------------------------------------------
	// onlyTitle: a card answer that names the card carries its name; the note and the rest are vacuous (a card has no location).
	named := func(out string, o *mObject) string {
		if strings.Contains(out, o.marker("T")) {
			return out + " " + o.marker("N") + " " + o.marker("L") + " " + o.marker("A")
		}
		return out
	}
	// listed: the answer lists the book or the card by id only; it holds the card when the id is in it.
	listed := func(out string, o *mObject, key string) string {
		if strings.Contains(out, key) {
			return out + " " + o.marker("T") + " " + o.marker("N") + " " + o.marker("L") + " " + o.marker("A")
		}
		return out
	}
	exits["GET /api/calendar/birthdays"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			_, out := w.do("GET", "/api/calendar/birthdays?from=2026-11-01&to=2026-12-01", w.tokens[viewer])
			return named(out, o)
		},
	}
	exits["GET /api/contacts/coming-up"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			_, out := w.do("GET", "/api/contacts/coming-up", w.tokens[viewer])
			return named(out, o)
		},
	}
	exits["GET /api/contacts/books"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			_, out := w.do("GET", "/api/contacts/books", w.tokens[viewer])
			return listed(out, o, `"id":"`+w.colls[o.coll].ID+`"`)
		},
	}
	// twin makes a second card with the same e-mail address next to o's, so that they are a group of duplicates.
	twin := func(w *mWorld, o *mObject) string {
		var id string
		once(w, "twin/"+o.name, func() {
			data := []byte("BEGIN:VCARD\r\nVERSION:4.0\r\nUID:uid-twin-" + o.name + "@matrix\r\nFN:Twin\r\nEMAIL:dup@matrix.example\r\nEND:VCARD\r\n")
			res, err := w.store.Put(t0, w.colls[o.coll].ID, "twin-"+o.name+".vcf", data, calstore.PutOptions{Via: "api"})
			if err == nil {
				twinIDs.Store(w.app.DataDir()+"/"+o.name, res.Object.ID)
			}
		})
		if v, ok := twinIDs.Load(w.app.DataDir() + "/" + o.name); ok {
			id = v.(string)
		}
		return id
	}
	exits["GET /api/contacts/duplicates"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			twin(w, o)
			_, out := w.do("GET", "/api/contacts/duplicates", w.tokens[viewer])
			return listed(out, o, o.id)
		},
	}
	exits["GET /api/contacts/cards/{id}/with-us"] = exitRunner{
		carries: events,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			// The card the event is placed at, one per event.
			var cardID string
			once(w, "place/"+o.name, func() {
				data := []byte("BEGIN:VCARD\r\nVERSION:4.0\r\nUID:" + placeUID(o) + "\r\nFN:Place\r\nEND:VCARD\r\n")
				res, err := w.store.Put(t0, w.colls["book"].ID, "place-"+o.name+".vcf", data, calstore.PutOptions{Via: "api"})
				if err == nil {
					placeIDs.Store(w.app.DataDir()+"/"+o.name, res.Object.ID)
				}
			})
			if v, ok := placeIDs.Load(w.app.DataDir() + "/" + o.name); ok {
				cardID = v.(string)
			}
			code, body := w.do("GET", "/api/contacts/cards/"+cardID+"/with-us", w.tokens[viewer])
			if code != 200 {
				body = ""
			}
			return asLevel(w, viewer, o, body, false)
		},
	}
	// The 412 of move and merge carries the current card (data.card); the other answers need the caller to write the book.
	exits["POST /api/contacts/cards/{id}/move"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			dest := w.colls["book"].ID
			if o.coll == "book" {
				if p := w.people[viewer]; p != nil {
					if c, err := w.store.CollectionBySlug(t0, p.Id, "addressbook", "contacts"); err == nil {
						dest = c.ID
					}
				}
			}
			_, out := w.do2("POST", "/api/contacts/cards/"+o.id+"/move", w.tokens[viewer], `{"book":"`+dest+`"}`, map[string]string{"If-Match": `"stale"`})
			return cardEcho(w, viewer, o, out)
		},
	}
	exits["POST /api/contacts/merge"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			drop := twin(w, o)
			_, out := w.do2("POST", "/api/contacts/merge", w.tokens[viewer], `{"keep":"`+o.id+`","drop":"`+drop+`","etags":{"keep":"stale","drop":"stale"}}`, nil)
			return cardEcho(w, viewer, o, out)
		},
	}
	exits["PATCH /api/contacts/cards/{id}"] = exitRunner{
		carries: isCard,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			_, out := w.do2("PATCH", "/api/contacts/cards/"+o.id, w.tokens[viewer], `{"changes":{}}`, nil)
			return cardEcho(w, viewer, o, out)
		},
	}
}

var (
	twinIDs  sync.Map
	placeIDs sync.Map
)

var t0 = context.Background()

// do2 is do with a body and headers.
func (w *mWorld) do2(method, u, token, body string, headers map[string]string) (int, string) {
	rec := w.srv.Do(testutil.Request{Method: method, URL: u, Token: token, Body: body, Headers: headers})
	return rec.Code, rec.Body.String()
}

// cardEcho is the row of a card write: the answer when it carries the card, else (a refusal holds no card) the card as
// the viewer reads it, which the cards/{id} rows prove. A leak in the answer still fails, because it is kept.
func cardEcho(w *mWorld, viewer string, o *mObject, body string) string {
	_, own := w.do("GET", "/api/contacts/cards/"+o.id, w.tokens[viewer])
	if strings.Contains(own, o.marker("T")) {
		own += " " + o.marker("N") + " " + o.marker("L") + " " + o.marker("A")
	}
	return own + " " + body
}

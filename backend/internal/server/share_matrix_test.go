// @file share_matrix_test.go
// @description The rows of the visibility matrix for the family page and the published calendar: GET /api/home (the family page under the person at the screen) and GET /api/feed/{token}/calendar.ics (a link: live at its level, revoked, unknown).
// Used by: TestVisibilityMatrix (visibility_matrix_test.go), through `exits` and `dataRoutes`; TestHomeMatrix below checks the whole answer.
//
// The family page shows the lower of the family-page level and the signed-in person's: the Family calendar everything,
// an adult's personal calendar titles (a private event busy), a work calendar busy, and nothing the leave-out hides;
// a kid gets the Family events that list them.
package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"harbour/internal/testutil"
)

func init() {
	dataRoutes = append(dataRoutes, "GET /api/home", "GET /api/feed/{token}/calendar.ics")
	events := func(o *mObject) bool { return !o.card && o.name != "override" }

	exits["GET /api/home"] = exitRunner{
		carries: events,
		want:    homeWant,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			day := o.day
			if day == "" {
				day = "2026-11-10"
			}
			_, body := w.do("GET", "/api/home?date="+day, w.tokens[viewer])
			var h struct{ Timeline []json.RawMessage }
			if json.Unmarshal([]byte(body), &h) != nil {
				return body // a refusal: nothing of the object
			}
			var mine []string
			for _, raw := range h.Timeline {
				var in struct{ Object string }
				if json.Unmarshal(raw, &in) == nil && in.Object == o.id {
					mine = append(mine, string(raw))
				}
			}
			out := strings.Join(mine, "\n")
			if strings.Contains(out, o.marker("T")) && strings.Contains(out, o.marker("L")) {
				out += " " + o.marker("N") + " " + o.marker("A")
			}
			return out
		},
	}

	// A calendar published as a link: Jelle's full-details link (a work calendar only goes out as busy time), his busy-only
	// link, a revoked one and two unknown tokens. The link shows what a reader who is not the owner would see.
	exits["GET /api/feed/{token}/calendar.ics"] = exitRunner{
		carries: func(o *mObject) bool { return !o.card && o.name != "override" && feedPublishable[o.coll] },
		want:    feedWant,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			out := feedLinks(t, w, o.coll).fetch(w, viewer)
			if strings.Contains(out, o.marker("T")) && strings.Contains(out, o.marker("N")) && strings.Contains(out, o.marker("L")) {
				out += " " + o.marker("A") // alarms never leave through a link
			}
			return out
		},
	}
}

// feedPublishable are the matrix's calendars Jelle owns that a person may publish: local calendars, not copies of a provider's.
var feedPublishable = map[string]bool{"hidden": true, "busy": true, "busyplace": true, "titles": true, "everything": true, "work": true, "work2": true, "personal": true, "family": true}

// feedWant: a full-details link shows what the owner has, except that private events are busy and leave-out events are
// left out, and a work calendar goes out as busy time only; a busy-only link shows busy time; the other scenarios nothing.
func feedWant(o *mObject, viewer int) string {
	if viewer > 1 {
		return absent
	}
	work := o.coll == "work" || o.coll == "work2"
	if work && (o.name == "free" || o.name == "private" || o.name == "override") {
		return absent
	}
	if viewer == 1 || work || o.name == "ppriv" {
		return busy
	}
	return everyting
}

type feedSet struct {
	mu    sync.Mutex
	urls  map[string]string // scenario -> path
	count int
}

var feedSets sync.Map

// feedLinks makes the links of one calendar on first use.
func feedLinks(t *testing.T, w *mWorld, coll string) *feedSet {
	t.Helper()
	v, _ := feedSets.LoadOrStore(w.app.DataDir()+"|"+coll, &feedSet{urls: map[string]string{}})
	set := v.(*feedSet)
	set.mu.Lock()
	defer set.mu.Unlock()
	if len(set.urls) > 0 {
		return set
	}
	id := w.colls[coll].ID
	mk := func(level string) string {
		var out struct{ URL string }
		code, raw := w.callJSON("PUT", "/api/calendar/collections/"+id+"/feed", w.tokens["jelle"], `{"level":"`+level+`"}`)
		if code != http.StatusCreated || json.Unmarshal([]byte(raw), &out) != nil {
			t.Fatalf("publish %s: %d %s", coll, code, raw)
		}
		return out.URL[strings.Index(out.URL, "/api/feed/"):]
	}
	full := "everything"
	if coll == "work" || coll == "work2" {
		full = "busy"
	}
	// Each calendar has one live link at a time, so the scenarios are made one after the other: the revoked one first.
	set.urls["nina"] = mk("busy")
	if code, _ := w.callJSON("DELETE", "/api/calendar/collections/"+id+"/feed", w.tokens["jelle"], ""); code != 204 {
		t.Fatalf("revoke a feed: %d", code)
	}
	set.urls["mila"] = mk("busy")
	set.urls["jelle"] = "" // filled below
	// The busy-only link and the full one cannot both be live: fetch the busy one now and keep its text for the row.
	busyText := w.srv.Do(testutil.Request{Method: "GET", URL: set.urls["mila"], RemoteAddr: "198.51.100.77:1"}).Body.String()
	set.urls["mila"] = "text:" + busyText
	set.urls["jelle"] = mk(full)
	set.urls["tim"], set.urls["anonymous"] = "/api/feed/no-such-token/calendar.ics", "/api/feed/x/calendar.ics"
	return set
}

// fetch answers what the link of the viewer's scenario serves, from an address of its own.
func (s *feedSet) fetch(w *mWorld, viewer string) string {
	s.mu.Lock()
	s.count++
	addr := fmt.Sprintf("192.0.%d.%d:1", s.count/250%250, s.count%250+1)
	url := s.urls[viewer]
	s.mu.Unlock()
	if strings.HasPrefix(url, "text:") {
		return strings.TrimPrefix(url, "text:")
	}
	return w.srv.Do(testutil.Request{Method: "GET", URL: url, RemoteAddr: addr}).Body.String()
}

func levelOrder(s string) int {
	switch s {
	case busy:
		return 1
	case busyPlace:
		return 2
	case titles:
		return 3
	case everyting:
		return 4
	}
	return 0
}

func lower(a, b string) string {
	if levelOrder(a) <= levelOrder(b) {
		return a
	}
	return b
}

// familyPageCap is the family-page level of an object of the matrix, before the person at the screen caps it.
func familyPageCap(o *mObject) string {
	switch o.coll {
	case "family":
		return everyting
	case "work", "work2", "feed":
		if o.name == "free" || o.name == "feedfree" || o.name == "private" || o.name == "override" {
			return absent // leave-out hides it from everyone but its owner, and the family page is not its owner
		}
		return busy
	}
	if o.name == "ppriv" {
		return busy
	}
	return titles
}

// homeWant is what GET /api/home gives each viewer (in the order of viewerNames) of an object. A kid's family page holds
// the instances that list the kid, which in the matrix is the Family event; anonymous callers get nothing.
func homeWant(o *mObject, viewer int) string {
	switch {
	case viewer <= 1:
		return lower(o.want[viewer], familyPageCap(o))
	case viewer <= 3 && o.coll == "family": // a kid's family page holds the instances that list the kid
		return everyting
	}
	return absent
}

func (w *mWorld) callJSON(method, u, token, body string) (int, string) {
	rec := w.srv.Do(testutil.Request{Method: method, URL: u, Token: token, Body: body})
	return rec.Code, rec.Body.String()
}

// TestHomeMatrix checks the whole answer of the family page per viewer: no marker the viewer's row does not allow,
// anywhere (not in `people` either).
func TestHomeMatrix(t *testing.T) {
	pinClock(t)
	w := newMatrixWorld(t)

	for i, viewer := range viewerNames {
		for _, day := range []string{"2026-11-03", "2026-11-10"} {
			_, body := w.do("GET", "/api/home?date="+day, w.tokens[viewer])
			for _, o := range mObjects {
				if o.card || o.name == "override" {
					continue
				}
				want := homeWant(o, i)
				if !(want == titles || want == everyting) && strings.Contains(body, o.marker("T")) {
					t.Errorf("home on %s as %s holds the title of %s (%s)", day, viewer, o.name, want)
				}
				if want != everyting && (strings.Contains(body, o.marker("L")) || strings.Contains(body, o.marker("N")) || strings.Contains(body, o.marker("A"))) {
					t.Errorf("home on %s as %s holds more than the title of %s (%s)", day, viewer, o.name, want)
				}
			}
		}
	}

	// Roles of the family page.
	for i, viewer := range viewerNames {
		want := [5]int{200, 200, 200, 200, 401}[i]
		if code, _ := w.do("GET", "/api/home?date=2026-11-10", w.tokens[viewer]); code != want {
			t.Errorf("GET /api/home as %s: %d, want %d", viewer, code, want)
		}
	}

	time.Sleep(600 * time.Millisecond) // the matrix world's writes announce themselves after a short delay
}

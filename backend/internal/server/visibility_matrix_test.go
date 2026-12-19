// @file visibility_matrix_test.go
// @description The visibility matrix: every exit that returns calendar or contact data, for Jelle, Mila, Nina, Tim and an anonymous caller, against objects at every level. A marker in the answer that the level does not allow fails the test; an exit with no rows fails it, and so does a data route that never declared itself.
// Used by: make check (go test ./internal/server). DAV, calendar and contacts add their exits as entries of `exits` below, each with a function that performs the request for a viewer.
//
// Jelle owns the calendars. For Mila a rule per calendar sets one level each (hidden to everything); Nina and Tim, the
// kids, get the built-in busy; a kid has no sign-in, so its token is minted: what a stale one would do. Work calendars have leave-out on, so a
// transparent and a private event are absent for everyone but Jelle. Each object carries a marker in its summary
// (T-<case>_), location (L-), notes (N-) and alarm (A-); the answer says what a viewer was given by which markers it holds.
package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"harbour/internal/calstore"
	"harbour/internal/calstore/live"
	"harbour/internal/config"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

// What a viewer is given.
const (
	absent    = "absent"
	busy      = "busy"
	busyPlace = "busy-place"
	titles    = "titles"
	everyting = "everything"
)

var viewerNames = []string{"jelle", "mila", "nina", "tim", "anonymous"}

// mObject is one event (or card) of the matrix and what each viewer gets of it, in the order of viewerNames (the
// anonymous caller always gets nothing).
type mObject struct {
	name     string // the case; also the marker suffix
	coll     string // key in mWorld.colls
	day      string // the day the event is on, for exits that ask for a day
	hour     string // its start hour, so that "the time is present" is checkable
	location string // overrides the L- marker, to make a meeting link
	extra    string // more VEVENT lines
	want     [4]string
	card     bool
	// The exits that carry this object.
	preview, realtime bool

	id, href, uid string
}

func (o *mObject) marker(kind string) string { return kind + "-" + o.name + "_" }
func (o *mObject) markers() []string {
	return []string{o.marker("T"), o.marker("L"), o.marker("N"), o.marker("A")}
}

var mObjects = []*mObject{
	{name: "hidden", coll: "hidden", hour: "06", want: [4]string{everyting, absent, busy, busy}},
	{name: "busy", coll: "busy", hour: "07", want: [4]string{everyting, busy, busy, busy}},
	{name: "busyplace", coll: "busyplace", hour: "08", location: "L-busyplace_ https://zoom.us/j/12345", want: [4]string{everyting, busyPlace, busy, busy}},
	{name: "titles", coll: "titles", hour: "09", want: [4]string{everyting, titles, busy, busy}},
	{name: "everything", coll: "everything", hour: "10", want: [4]string{everyting, everyting, busy, busy}},
	{name: "free", coll: "work", hour: "11", extra: "TRANSP:TRANSPARENT\r\n", want: [4]string{everyting, absent, absent, absent}},
	{name: "private", coll: "work", hour: "12", extra: "CLASS:PRIVATE\r\n", want: [4]string{everyting, absent, absent, absent}},
	{name: "workok", coll: "work", hour: "13", want: [4]string{everyting, everyting, busy, busy}},
	// Jelle's work feed (an ICS connector's read-only collection, Mila at busy-place): the kids see busy.
	{name: "feed", coll: "feed", hour: "19", location: "L-feed_ https://teams.microsoft.com/l/meetup-join/19", want: [4]string{everyting, busyPlace, busy, busy}},
	{name: "feedfree", coll: "feed", hour: "20", extra: "TRANSP:TRANSPARENT\r\n", want: [4]string{everyting, absent, absent, absent}},
	// Mila's Outlook copy (a Graph connector's collection, adults at titles: the meeting link kept in X-HARBOUR-GRAPH is for those who see everything, and nobody else.
	{name: "outlook", coll: "outlook", hour: "21", extra: "X-HARBOUR-GRAPH;X-FIELD=onlineMeeting:{\"joinUrl\":\"https://teams.example/N-outlook_\"}\r\n", want: [4]string{everyting, titles, busy, busy}},
	// Mila's Google calendar and an iCloud one (copies, adults at titles: the meeting link kept in X-HARBOUR-GOOGLE is for those who see everything; a CalDAV copy is plain text and follows the same level.
	{name: "google", coll: "google", hour: "22", extra: "X-HARBOUR-GOOGLE;X-FIELD=conferenceData:{\"entryPoints\":[{\"uri\":\"https://meet.example/N-google_\"}]}\r\n", want: [4]string{everyting, titles, busy, busy}},
	{name: "icloud", coll: "icloud", hour: "23", want: [4]string{everyting, titles, busy, busy}},
	{name: "ppriv", coll: "personal", hour: "14", extra: "CLASS:PRIVATE\r\n", want: [4]string{everyting, busy, busy, busy}},
	{name: "pplain", coll: "personal", hour: "15", want: [4]string{everyting, titles, busy, busy}},
	{name: "family", coll: "family", hour: "16", want: [4]string{everyting, everyting, everyting, everyting}},
	{name: "weekly", coll: "work2", day: "2026-11-03", hour: "17", extra: "RRULE:FREQ=WEEKLY\r\n", want: [4]string{everyting, everyting, busy, busy}},
	// The private override of the weekly series (10 November): the series shows for Mila and the kids, the override does not.
	{name: "override", coll: "work2", hour: "18", want: [4]string{everyting, absent, absent, absent}, realtime: false},
	{name: "card", coll: "book", card: true, want: [4]string{everyting, everyting, everyting, everyting}},
	{name: "mine", coll: "mine", card: true, want: [4]string{absent, everyting, absent, absent}},
}

func (o *mObject) ics() []byte {
	loc := o.location
	if loc == "" {
		loc = o.marker("L")
	}
	vevent := func(extra, rid string) string {
		return "BEGIN:VEVENT\r\nUID:" + o.uid + "\r\nDTSTAMP:20261101T000000Z\r\n" + rid +
			"DTSTART;TZID=Europe/Amsterdam:" + dayCompact(o) + "T" + o.hour + "0000\r\nDTEND;TZID=Europe/Amsterdam:" + dayCompact(o) + "T" + o.hour + "3000\r\n" +
			"SUMMARY:" + o.marker("T") + "\r\nLOCATION:" + loc + "\r\nDESCRIPTION:" + o.marker("N") + "\r\nX-HARBOUR-PLACE:" + placeUID(o) + "\r\n" + extra +
			"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:" + o.marker("A") + "\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nEND:VEVENT\r\n"
	}
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//matrix//EN\r\n" + vevent(o.extra, "") + "END:VCALENDAR\r\n")
}

func dayCompact(o *mObject) string {
	day := o.day
	if day == "" {
		day = "2026-11-10"
	}
	return strings.ReplaceAll(day, "-", "")
}

func (o *mObject) vcard() []byte {
	return []byte("BEGIN:VCARD\r\nVERSION:4.0\r\nUID:" + o.uid + "\r\nFN:" + o.marker("T") + "\r\nNOTE:" + o.marker("N") + "\r\nBDAY:--11-05\r\nEMAIL:dup@matrix.example\r\nEND:VCARD\r\n")
}

// weeklyWithOverride is the weekly series plus the private override of 10 November, whose lines are its own.
func weeklyWithOverride(weekly, override *mObject) []byte {
	master := string(weekly.ics())
	master = strings.TrimSuffix(master, "END:VCALENDAR\r\n")
	ov := "BEGIN:VEVENT\r\nUID:" + weekly.uid + "\r\nDTSTAMP:20261101T000000Z\r\nRECURRENCE-ID;TZID=Europe/Amsterdam:20261110T" + weekly.hour + "0000\r\n" +
		"DTSTART;TZID=Europe/Amsterdam:20261110T" + override.hour + "0000\r\nDTEND;TZID=Europe/Amsterdam:20261110T" + override.hour + "3000\r\n" +
		"SUMMARY:" + override.marker("T") + "\r\nLOCATION:" + override.marker("L") + "\r\nDESCRIPTION:" + override.marker("N") + "\r\nCLASS:PRIVATE\r\n" +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:" + override.marker("A") + "\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nEND:VEVENT\r\n"
	return []byte(master + ov + "END:VCALENDAR\r\n")
}

type mWorld struct {
	srv     *testutil.Server
	app     core.App
	store   *calstore.Store
	people  map[string]*core.Record
	tokens  map[string]string
	colls   map[string]*calstore.Collection
	objects map[string]*mObject
	// messages[viewer][topic] holds what each realtime client received after the objects were written.
	messages map[string]map[string]string
}

func newMatrixWorld(t *testing.T) *mWorld {
	t.Helper()
	srv := newTestServerWith(t, config.Config{}, nil)
	app := srv.App
	testutil.CreateHousehold(t, app)
	w := &mWorld{people: map[string]*core.Record{}, tokens: map[string]string{}, colls: map[string]*calstore.Collection{}, objects: map[string]*mObject{}, messages: map[string]map[string]string{}}
	for name, p := range map[string]testutil.Person{
		"jelle": {Name: "Jelle", Email: "jelle@example.org", Admin: true},
		"mila":  {Name: "Mila", Email: "mila@example.org"},
		"nina":  {Name: "Nina", Email: "nina@example.org", Role: "kid"},
		"tim":   {Name: "Tim", Email: "tim@example.org", Role: "kid"},
	} {
		w.people[name] = testutil.CreatePerson(t, app, p)
		w.tokens[name] = testutil.Token(t, w.people[name])
	}
	w.srv, w.app = srv, app

	// The test writes through its own store and notifier over the same database; the server's handlers read it back.
	w.store = calstore.New(app)
	vis := visibility.New(app, w.store)
	notifier := live.New(app, w.store, vis)
	w.store.SetNotifier(notifier)
	ctx := context.Background()
	if err := w.store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	for _, u := range w.people {
		if err := w.store.EnsurePersonCollections(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	jelle := w.people["jelle"].Id
	mustColl := func(owner, kind, slug string) *calstore.Collection {
		c, err := w.store.CollectionBySlug(ctx, owner, kind, slug)
		if err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
		return c
	}
	w.colls["personal"], w.colls["family"] = mustColl(jelle, "calendar", "personal"), mustColl("", "calendar", "family")
	w.colls["book"], w.colls["mine"] = mustColl("", "addressbook", "family-book"), mustColl(w.people["mila"].Id, "addressbook", "contacts")
	mila := "user:" + w.people["mila"].Id
	for _, c := range []struct {
		key   string
		work  bool
		level visibility.Level
	}{
		{"hidden", false, visibility.Hidden}, {"busy", false, visibility.Busy}, {"busyplace", false, visibility.BusyPlace}, {"titles", false, visibility.Titles},
		{"everything", false, visibility.Everything}, {"work", true, visibility.Everything}, {"work2", true, visibility.Everything},
		{"feed", true, visibility.BusyPlace}, {"outlook", false, visibility.Titles}, {"google", false, visibility.Titles}, {"icloud", false, visibility.Titles},
	} {
		made, err := w.store.CreateCollection(ctx, calstore.Collection{Owner: jelle, Kind: "calendar", Component: "VEVENT", Slug: c.key, Name: c.key, Source: sourceOf(c.key), Work: c.work, LeaveOut: c.work})
		if err != nil {
			t.Fatal(err)
		}
		w.colls[c.key] = made
		level := c.level
		if err := vis.SetRules(ctx, made.ID, []visibility.RuleChange{{Viewer: mila, Level: &level}}, nil); err != nil {
			t.Fatal(err)
		}
	}

	// Realtime clients first, so that every write is heard.
	clients := map[string]subscriptions.Client{}
	for _, name := range viewerNames {
		c := subscriptions.NewDefaultClient()
		if rec := w.people[name]; rec != nil {
			c.Set(apis.RealtimeClientAuthKey, rec)
		}
		for _, coll := range w.colls {
			topic := "calendar/" + coll.ID
			if coll.Kind == "addressbook" {
				topic = "contacts/" + coll.ID
			}
			c.Subscribe(topic)
		}
		app.SubscriptionsBroker().Register(c)
		t.Cleanup(func() { app.SubscriptionsBroker().Unregister(c.Id()) })
		clients[name] = c
	}

	for _, o := range mObjects {
		w.objects[o.name] = o
		o.uid = "uid-" + o.name + "_@matrix"
		o.href = o.name + "_.ics"
	}
	for _, o := range mObjects {
		data := []byte(string(o.ics()))
		switch {
		case o.card:
			o.href, data = o.name+"_.vcf", o.vcard()
		case o.name == "weekly":
			data = weeklyWithOverride(o, w.objects["override"])
		}
		coll := w.colls[o.coll]
		if o.name == "override" {
			continue
		}
		via := "api"
		if coll.Source == "ics" || coll.Source == "graph" || coll.Source == "google" || coll.Source == "icloud" {
			via = "connector" // only a connector writes a feed or a copy of Outlook
		}
		res, err := w.store.Put(ctx, coll.ID, o.href, data, calstore.PutOptions{Via: via})
		if err != nil {
			t.Fatalf("put %s: %v", o.name, err)
		}
		o.id = res.Object.ID
	}
	ov := w.objects["override"]
	ov.id, ov.uid, ov.href = w.objects["weekly"].id, w.objects["weekly"].uid, w.objects["weekly"].href
	for _, o := range mObjects {
		o.preview = !o.card
		o.realtime = o.name != "override"
	}
	notifier.Flush()
	time.Sleep(400 * time.Millisecond) // delivery is fire-and-forget
	for name, c := range clients {
		w.messages[name] = map[string]string{}
	drain:
		for {
			select {
			case m := <-c.Channel():
				w.messages[name][m.Name] += string(m.Data) + "\n"
			default:
				break drain
			}
		}
	}
	return w
}

// exitRunner performs one exit's request for a viewer and returns what the viewer received about the object.
func (w *mWorld) do(method, u, token string) (int, string) {
	rec := w.srv.Do(testutil.Request{Method: method, URL: u, Token: token})
	return rec.Code, rec.Body.String()
}

type exitRunner struct {
	carries func(o *mObject) bool
	run     func(t *testing.T, w *mWorld, viewer string, o *mObject) string
	// ids says the answer holds object ids only (realtime), so a level cannot be read from it: the row asks for the id.
	ids bool
	// want replaces the object's row for this exit when the exit shows less (or other things) than the range does:
	// it gets the viewer's index in viewerNames and answers what that viewer is given.
	want func(o *mObject, viewer int) string
}

var exits = map[string]exitRunner{
	"GET /api/visibility/preview": {
		carries: func(o *mObject) bool { return o.preview },
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			if viewer == "anonymous" {
				_, body := w.do("GET", "/api/visibility/preview?collection="+w.colls[o.coll].ID+"&date=2026-11-10&viewers=role:kid", "")
				return body
			}
			day := o.day
			if day == "" {
				day = "2026-11-10"
			}
			q := url.Values{"collection": {w.colls[o.coll].ID}, "date": {day}, "viewers": {"user:" + w.people[viewer].Id}}
			code, body := w.do("GET", "/api/visibility/preview?"+q.Encode(), w.tokens["jelle"])
			if code != http.StatusOK {
				t.Fatalf("preview as %s: %d %s", viewer, code, body)
			}
			return body
		},
	},
	"REALTIME calendar/{id}": {
		carries: func(o *mObject) bool { return o.realtime && !o.card },
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			return w.messages[viewer]["calendar/"+w.colls[o.coll].ID]
		},
		ids: true,
	},
	"REALTIME contacts/{id}": {
		carries: func(o *mObject) bool { return o.card },
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			return w.messages[viewer]["contacts/"+w.colls[o.coll].ID]
		},
		ids: true,
	},
}

// verdict says what is wrong with an answer, or "" when it matches the row.
func verdict(want string, out string, o *mObject, idsOnly bool) string {
	for _, k := range []string{"T", "L", "N", "A"} {
		if idsOnly && strings.Contains(out, o.marker(k)) {
			return "an id-only message carries " + o.marker(k)
		}
	}
	if idsOnly {
		var changed []string
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			var m struct{ Changed []string }
			if json.Unmarshal([]byte(line), &m) == nil {
				changed = append(changed, m.Changed...)
			}
		}
		has := slices.Contains(changed, o.id)
		switch {
		case want == absent && has:
			return "the object was announced as changed to someone who may not see it"
		case want != absent && !has:
			return "the object was not announced to someone who sees it"
		}
		if strings.Contains(out, o.uid) || strings.Contains(out, o.href) {
			return "a message carries the UID or href"
		}
		return ""
	}
	seen := func(kind string) bool { return strings.Contains(out, o.marker(kind)) }
	hour := "T" + o.hour + ":"
	hasTime := strings.Contains(out, hour) || strings.Contains(out, "T"+o.hour+"0000")
	switch want {
	case absent:
		for _, s := range append(o.markers(), o.uid, o.href, o.id) {
			if o.id == "" && s == "" {
				continue
			}
			if s != "" && strings.Contains(out, s) {
				return "absent, but the answer holds " + s
			}
		}
	case busy, busyPlace:
		if seen("T") || seen("L") || seen("N") || seen("A") {
			return want + ", but a marker leaked"
		}
		if !hasTime {
			return want + ", but the time is missing"
		}
		if !strings.Contains(out, "Busy") {
			return want + ", but the summary is not Busy"
		}
		hasPlace := strings.Contains(out, `"location":"online"`) || strings.Contains(out, "LOCATION:online")
		if want == busyPlace && !hasPlace {
			return "busy-place without the place category"
		}
		// An answer that lists other objects (a day, a search) holds siblings at titles or above, whose coarse place is allowed.
		siblings := false
		for _, o2 := range mObjects {
			if o2 != o && o2.want[1] != busy && o2.want[1] != absent && (strings.Contains(out, o2.uid) || (o2.href != "" && strings.Contains(out, o2.href)) || (o2.id != "" && strings.Contains(out, o2.id))) {
				siblings = true // Mila's row: the coarse place at titles and busy-place is allowed there
			}
		}
		if want == busy && !siblings && (strings.Contains(out, "online") || strings.Contains(out, `"location"`) || strings.Contains(out, "LOCATION")) {
			return "busy with a location"
		}
	case titles:
		if !seen("T") || seen("L") || seen("N") || seen("A") {
			return "titles: want the title and nothing else"
		}
	case everyting:
		if !seen("T") || !seen("L") || !seen("N") || !seen("A") {
			return "everything: a marker is missing"
		}
	}
	return ""
}

func TestVisibilityMatrix(t *testing.T) {
	pinClock(t)
	w := newMatrixWorld(t)

	// The guard: every declared exit has rows, and every data route of the authorization matrix declared itself.
	declared := visibility.Exits()
	for _, e := range declared {
		if _, ok := exits[e]; !ok && !strings.HasPrefix(e, "DAV ") {
			t.Errorf("exit %q has no rows in visibility_matrix_test.go", e)
		}
	}
	for _, e := range declared {
		if strings.HasPrefix(e, "DAV ") {
			if _, ok := exits[e]; !ok {
				t.Errorf("DAV exit %q has no rows: add an entry to `exits` that performs the request with the viewer's device password", e)
			}
		}
	}
	for _, route := range dataRoutes {
		if !slices.Contains(declared, route) {
			t.Errorf("route %q returns calendar or contact data but never called visibility.Exit", route)
		}
	}
	for name := range exits {
		if !slices.Contains(declared, name) {
			t.Errorf("rows for %q, which no code declares as an exit", name)
		}
	}

	for name, ex := range exits {
		for _, o := range mObjects {
			if !ex.carries(o) {
				continue
			}
			for i, viewer := range viewerNames {
				want := absent
				if i < 4 {
					want = o.want[i]
				}
				if ex.want != nil {
					want = ex.want(o, i)
				}
				if strings.HasPrefix(name, "DAV ") && w.people[viewer] != nil && w.people[viewer].GetString("role") == "kid" {
					want = absent // a kid has no device password, so DAV answers a kid's made-up one with 401
				}
				if ex.ids && viewer == "anonymous" {
					want = absent
				}
				out := ex.run(t, w, viewer, o)
				if msg := verdict(want, out, o, ex.ids); msg != "" {
					t.Errorf("%s: %s as %s: %s\n%s", name, o.name, viewer, msg, truncateMatrix(out))
				}
			}
		}
	}
	// The write rows make the server announce changes after a short delay; let that finish before the app closes.
	time.Sleep(600 * time.Millisecond)
}

// dataRoutes lists the routes of the authorization matrix that return calendar or contact data.
var dataRoutes = []string{"GET /api/visibility/preview"}

func truncateMatrix(s string) string {
	if len(s) > 600 {
		return s[:600] + "..."
	}
	return s
}

// The checker has to catch a leak, or the matrix proves nothing.
func TestMatrixCheckerCatchesLeaks(t *testing.T) {
	o := &mObject{name: "x", hour: "09", id: "abc123abc123abc", uid: "uid-x_@matrix", href: "x_.ics"}
	cases := []struct {
		name, want, out string
		ids             bool
		leak            bool
	}{
		{"busy ok", busy, `{"summary":"Busy","start":"2026-11-10T09:00:00+01:00"}`, false, false},
		{"busy leaks the title", busy, `{"summary":"T-x_ Busy","start":"2026-11-10T09:00:00+01:00"}`, false, true},
		{"busy leaks a location", busy, `{"summary":"Busy","location":"office","start":"2026-11-10T09:00:00"}`, false, true},
		{"busy without a time", busy, `{"summary":"Busy"}`, false, true},
		{"busy-place ok", busyPlace, `{"summary":"Busy","location":"online","start":"2026-11-10T09:00:00"}`, false, false},
		{"busy-place without a category", busyPlace, `{"summary":"Busy","start":"2026-11-10T09:00:00"}`, false, true},
		{"titles leaks notes", titles, `{"summary":"T-x_","notes":"N-x_"}`, false, true},
		{"titles ok", titles, `{"summary":"T-x_","location":"out"}`, false, false},
		{"titles leaks the real location", titles, `{"summary":"T-x_ L-x_","location":"online"}`, false, true},
		{"absent leaks a uid", absent, `{"uid":"uid-x_@matrix"}`, false, true},
		{"absent leaks an id", absent, `{"objectId":"abc123abc123abc"}`, false, true},
		{"absent ok", absent, `{"instances":[]}`, false, false},
		{"everything misses the alarm", everyting, "SUMMARY:T-x_ L-x_ N-x_", false, true},
		{"id message leaks a marker", titles, `{"changed":["abc123abc123abc"],"summary":"T-x_"}`, true, true},
		{"id message announces a hidden object", absent, `{"changed":["abc123abc123abc"]}`, true, true},
		{"id message misses a visible object", busy, `{"changed":[]}`, true, true},
		{"id message ok", busy, `{"changed":["abc123abc123abc"],"removed":[]}`, true, false},
		{"id message removing a hidden object is fine", absent, `{"changed":[],"removed":["abc123abc123abc"]}`, true, false},
	}
	for _, tc := range cases {
		if got := verdict(tc.want, tc.out, o, tc.ids) != ""; got != tc.leak {
			t.Errorf("%s: verdict %q, leak expected = %v", tc.name, verdict(tc.want, tc.out, o, tc.ids), tc.leak)
		}
	}
}

// sourceOf is the source of a matrix collection: the feed is an ICS connector's collection, "outlook" a Graph connector's, the rest are local.
func sourceOf(key string) string {
	switch key {
	case "feed":
		return "ics"
	case "outlook":
		return "graph"
	case "google", "icloud":
		return key
	}
	return "local"
}

// TestTitlesKeepsTheCoarsePlace: titles includes busy-place, so Mila's range answer for the titles calendar and for a
// busy-place one carries the coarse place ("out" on a personal calendar, "online" for a meeting link) and never the
// stored location; the family page's "where" reads it (family.md Today).
func TestTitlesKeepsTheCoarsePlace(t *testing.T) {
	pinClock(t)
	w := newMatrixWorld(t)
	for name, want := range map[string]string{"titles": "out", "busyplace": "online", "google": "out"} {
		o := w.objects[name]
		d, _ := time.Parse("2006-01-02", "2026-11-10")
		q := url.Values{"from": {"2026-11-10"}, "to": {d.AddDate(0, 0, 1).Format("2006-01-02")}, "collections": {w.colls[o.coll].ID}}
		_, out := w.do("GET", "/api/calendar/range?"+q.Encode(), w.tokens["mila"])
		if !strings.Contains(out, `"location":"`+want+`"`) {
			t.Errorf("%s as mila: want the coarse place %q in %s", name, want, truncateMatrix(out))
		}
		if strings.Contains(out, o.marker("L")) || strings.Contains(out, o.marker("N")) {
			t.Errorf("%s as mila: the real location or notes leaked", name)
		}
	}
}

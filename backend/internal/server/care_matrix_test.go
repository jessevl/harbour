// @file care_matrix_test.go
// @description The care rows of the visibility matrix (docs/api/care.md "Visibility"): the week, day, plan, sick sheet, asks, the answer link and the `care` and `care/asks` realtime topics, for Jelle, Mila, Nina, Tim and an anonymous caller, against seeded markers (a block label, a pick-up note, an ask's text, a gap, another child's block, a parent's meeting).
// Used by: TestVisibilityMatrix (visibility_matrix_test.go) through `exits`; TestCareMatrix below runs the rows.
//
// The care exits carry no calendar objects, so their `exits` entries carry none (as the family exits without objects do)
// and the rows are checked here. The family page rows are in their own test.
package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"harbour/internal/calendar"
	"harbour/internal/config"
	"harbour/internal/seed"
	"harbour/internal/testutil"
)

func init() {
	none := func(*mObject) bool { return false }
	for _, name := range []string{
		"GET /api/care/week", "GET /api/care/day", "GET /api/care/plan",
		"GET /api/care/sick", "GET /api/care/asks", "GET /api/care/contacts", "REALTIME care", "REALTIME care/asks",
	} {
		exits[name] = exitRunner{carries: none}
	}
}

const (
	markLabel = "MARK-LABEL"
	markNote  = "MARK-NOTE"
	markAsk   = "MARK-ASK"
	markOpa   = "MARK-OPA-ONLY"
)

type careWorld struct {
	srv    *testutil.Server
	ids    map[string]string // jelle, mila, nina, tim, pip, and the cards of oma and opa (contacts)
	tokens map[string]string
}

func (w *careWorld) do(who, method, url, body string) (int, string) {
	rec := w.srv.Do(testutil.Request{Method: method, URL: url, Token: w.tokens[who], Body: body})
	return rec.Code, rec.Body.String()
}

func newCareWorld(t *testing.T) *careWorld {
	t.Helper()
	// The tests ask for fixed days around 2026-11-09; on the real 9 November after 15:00 "now" would skip the day's blocks.
	old := calendar.Now
	calendar.Now = func() time.Time { return time.Date(2026, 11, 9, 7, 42, 0, 0, time.FixedZone("CET", 3600)) }
	t.Cleanup(func() { calendar.Now = old })
	srv := newTestServerWith(t, config.Config{}, nil)
	if err := seed.Ensure(srv.App, testutil.Password); err != nil {
		t.Fatal(err)
	}
	w := &careWorld{srv: srv, ids: map[string]string{}, tokens: map[string]string{"anonymous": ""}}
	recs, err := srv.App.FindAllRecords("users")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		key := strings.ToLower(strings.Fields(r.GetString("name"))[0])
		w.ids[key] = r.Id
		w.tokens[key] = testutil.Token(t, r) // a kid has no sign-in; a minted token is what a stale one would do
	}
	w.ids["oma"], w.ids["opa"] = seed.CardRie, seed.CardHans // contacts of the Family book: no account, no token
	return w
}

// markers writes the markers into the seeded care through the API, as an adult would.
func (w *careWorld) markers(t *testing.T) {
	t.Helper()
	call := func(want int, method, url, body string, out any) {
		t.Helper()
		code, b := w.do("jelle", method, url, body)
		if code != want {
			t.Fatalf("%s %s: %d %s", method, url, code, b)
		}
		if out != nil {
			_ = json.Unmarshal([]byte(b), out)
		}
	}
	var places []struct{ ID, Name string }
	call(200, "GET", "/api/care/places", "", &places)
	var school string
	for _, p := range places {
		if p.Name == "De Rozenhoek" {
			school = p.ID
		}
	}
	call(200, "PATCH", "/api/care/places/"+school, `{"pickupNote":"`+markNote+`"}`, nil)
	// The sports day carries the label marker.
	ov, err := w.srv.App.FindFirstRecordByData("care_overrides", "reason", "event")
	if err != nil {
		t.Fatal(err)
	}
	var block map[string]any
	_ = json.Unmarshal([]byte(ov.GetString("block")), &block)
	block["label"] = markLabel
	ov.Set("block", block)
	if err := w.srv.App.Save(ov); err != nil {
		t.Fatal(err)
	}
	// Two handoff asks carry the ask markers: one to both contacts, one to Opa alone.
	var day struct {
		Handoffs []struct {
			Time, Kind string
			Legs       []string
		}
	}
	call(200, "GET", "/api/care/day?date=2026-11-11", "", &day)
	legs := func(at, kind string) []string {
		for _, h := range day.Handoffs {
			if h.Time == at && h.Kind == kind {
				return h.Legs
			}
		}
		t.Fatalf("no %s at %s", kind, at)
		return nil
	}
	ask := func(to []string, at, kind, text string) {
		b, _ := json.Marshal(to)
		l, _ := json.Marshal(legs(at, kind))
		call(201, "POST", "/api/care/asks", `{"to":`+string(b)+`,"kind":"handoff","legs":`+string(l)+`,"text":"`+text+`"}`, nil)
	}
	ask([]string{w.ids["oma"], w.ids["opa"]}, "16:45", "pick", markAsk)
	ask([]string{w.ids["opa"]}, "08:15", "drop", markOpa)
}

type careRow struct {
	exit    string
	url     func(w *careWorld) string
	status  map[string]int // by viewer; a viewer not named is refused with 403 (401 anonymous)
	must    map[string][]string
	mustNot map[string][]string
}

func TestCareMatrix(t *testing.T) {
	w := newCareWorld(t)
	w.markers(t)
	fixed := func(u string) func(*careWorld) string { return func(*careWorld) string { return u } }
	adults := []string{"jelle", "mila"}
	statusFor := func(ok ...string) map[string]int {
		m := map[string]int{}
		for _, v := range ok {
			m[v] = 200
		}
		return m
	}
	rows := []careRow{
		{exit: "GET /api/care/week", url: fixed("/api/care/week?from=2026-11-09"),
			status:  statusFor("jelle", "mila", "nina", "tim"),
			must:    map[string][]string{"jelle": {markLabel, "@pip"}, "mila": {markLabel}, "nina": {markLabel}},
			mustNot: map[string][]string{"tim": {markLabel, "@nina", "@pip"}, "nina": {"@tim", "@pip"}}},
		{exit: "GET /api/care/day", url: fixed("/api/care/day?date=2026-11-13"),
			status:  statusFor("jelle", "mila", "nina", "tim"),
			must:    map[string][]string{"jelle": {markLabel}, "nina": {markLabel}},
			mustNot: map[string][]string{"tim": {markLabel}}},
		{exit: "GET /api/care/plan", url: fixed("/api/care/plan?date=2026-11-09"), status: statusFor(adults...)},
		{exit: "GET /api/care/sick", url: func(w *careWorld) string { return "/api/care/sick?child=" + w.ids["pip"] + "&date=2026-11-11" }, status: statusFor(adults...),
			mustNot: map[string][]string{"jelle": {"Train to Utrecht", "summary"}}},
		{exit: "GET /api/care/contacts", url: fixed("/api/care/contacts"), status: statusFor("jelle", "mila", "nina", "tim"),
			must:    map[string][]string{"jelle": {"Oma Rie", "Opa Hans", "hans@verbeek.example"}, "nina": {"Oma Rie"}},
			mustNot: map[string][]string{"jelle": {markNote, markLabel}, "nina": {markNote, markAsk}}},
		{exit: "GET /api/care/asks", url: fixed("/api/care/asks"), status: statusFor("jelle", "mila"),
			must: map[string][]string{"jelle": {markAsk, markOpa}}},
	}
	for _, row := range rows {
		for _, viewer := range append(append([]string{}, viewerNamesCare...), "anonymous") {
			code, body := w.do(viewer, "GET", row.url(w), "")
			want, ok := row.status[viewer]
			switch {
			case ok:
			case viewer == "anonymous":
				want = http.StatusUnauthorized
			default:
				want = http.StatusForbidden
			}
			if code != want {
				t.Errorf("%s as %s: %d, want %d: %s", row.exit, viewer, code, want, truncateMatrix(body))
				continue
			}
			for _, s := range row.must[viewer] {
				s = w.expand(s)
				if !strings.Contains(body, s) {
					t.Errorf("%s as %s: %q is missing", row.exit, viewer, s)
				}
			}
			for _, s := range row.mustNot[viewer] {
				s = w.expand(s)
				if strings.Contains(body, s) {
					t.Errorf("%s as %s leaks %q: %s", row.exit, viewer, s, truncateMatrix(body))
				}
			}
			if code != 200 && strings.Contains(body, markLabel+markNote+markAsk) {
				t.Errorf("%s as %s: a refusal carries data", row.exit, viewer)
			}
		}
	}

	// The e-mailed answer: the link shows the ask's text and nothing else.
	token := w.answerToken(t, markAsk)
	code, body := w.do("anonymous", "GET", "/api/care/answers/"+token, "")
	if code != 200 || !strings.Contains(body, markAsk) {
		t.Fatalf("answer page: %d %s", code, body)
	}
	for _, leak := range []string{"proposal", "children", markLabel, markNote, w.ids["nina"], w.ids["pip"]} {
		if strings.Contains(body, leak) {
			t.Errorf("the answer page carries %q: %s", leak, body)
		}
	}
	if code, _ := w.do("anonymous", "GET", "/api/care/answers/not-a-token", ""); code != 404 {
		t.Errorf("a wrong token: %d", code)
	}
}

// viewerNamesCare are the signed-in viewers of the care rows. Oma and Opa are contacts: nothing signs in as them.
var viewerNamesCare = []string{"jelle", "mila", "nina", "tim"}

// answerToken gives the answer link of the ask whose text holds marker, for Opa. The service keeps only the hash of a
// token, so the test adds a link with a known token to that ask, as the sender of an e-mail would have.
func (w *careWorld) answerToken(t *testing.T, marker string) string {
	t.Helper()
	asks, err := w.srv.App.FindAllRecords("care_asks")
	if err != nil {
		t.Fatal(err)
	}
	col, err := w.srv.App.FindCollectionByNameOrId("care_ask_links")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range asks {
		if strings.Contains(a.GetString("text"), marker) {
			sum := sha256.Sum256([]byte("matrix-token"))
			link := core.NewRecord(col)
			link.Set("ask", a.Id)
			link.Set("helper", w.ids["opa"])
			link.Set("tokenHash", hex.EncodeToString(sum[:]))
			link.Set("expiresAt", "2099-01-01")
			if err := w.srv.App.Save(link); err != nil {
				t.Fatal(err)
			}
			return "matrix-token"
		}
	}
	t.Fatal("no ask with the marker")
	return ""
}

// TestCareRealtime checks who hears of a change: `care` goes to adults and to the kids the change names, and
// never carries care data; `care/asks` goes to adults.
func TestCareRealtime(t *testing.T) {
	w := newCareWorld(t)
	clients := map[string]subscriptions.Client{}
	for _, name := range append(append([]string{}, viewerNamesCare...), "anonymous") {
		c := subscriptions.NewDefaultClient()
		if name != "anonymous" {
			rec, err := w.srv.App.FindRecordById("users", w.ids[name])
			if err != nil {
				t.Fatal(err)
			}
			c.Set(apis.RealtimeClientAuthKey, rec)
		}
		c.Subscribe("care")
		c.Subscribe("care/asks")
		w.srv.App.SubscriptionsBroker().Register(c)
		cc := c
		t.Cleanup(func() { w.srv.App.SubscriptionsBroker().Unregister(cc.Id()) })
		clients[name] = c
	}
	drain := func() map[string]map[string]string {
		time.Sleep(500 * time.Millisecond) // delivery is fire-and-forget
		heard := map[string]map[string]string{}
		for name, c := range clients {
			heard[name] = map[string]string{}
			for {
				select {
				case m := <-c.Channel():
					heard[name][m.Name] += string(m.Data) + "\n"
					continue
				default:
				}
				break
			}
		}
		return heard
	}
	noLeaks := func(heard map[string]map[string]string) {
		for name, byTopic := range heard {
			for topic, data := range byTopic {
				for _, leak := range []string{markAsk, markLabel, markNote, "children"} {
					if strings.Contains(data, leak) {
						t.Errorf("%s on %s received care data %q: %s", name, topic, leak, data)
					}
				}
			}
		}
	}

	// A stored pick-up for Nina: Nina and the adults hear of it; Tim does not.
	if code, body := w.do("jelle", "POST", "/api/care/handoffs", `{"date":"2026-11-12","time":"17:00","kind":"pick","children":["`+w.ids["nina"]+`"],"by":"`+w.ids["mila"]+`"}`); code != 201 {
		t.Fatalf("handoff: %d %s", code, body)
	}
	heard := drain()
	for _, name := range []string{"jelle", "mila", "nina"} {
		if heard[name]["care"] == "" {
			t.Errorf("%s did not hear of the change to care", name)
		}
	}
	for _, name := range []string{"tim", "anonymous"} {
		if heard[name]["care"] != "" {
			t.Errorf("%s heard of care: %s", name, heard[name]["care"])
		}
	}
	for name := range clients {
		if heard[name]["care/asks"] != "" {
			t.Errorf("%s heard of asks that do not exist: %s", name, heard[name]["care/asks"])
		}
	}
	noLeaks(heard)

	// An ask to the contacts reaches the adults, not the kids or anonymous.
	w.markers(t)
	heard = drain()
	for _, name := range []string{"jelle", "mila"} {
		if heard[name]["care/asks"] == "" {
			t.Errorf("%s did not hear of the asks", name)
		}
	}
	for _, name := range []string{"nina", "tim", "anonymous"} {
		if heard[name]["care/asks"] != "" {
			t.Errorf("%s heard of an ask: %s", name, heard[name]["care/asks"])
		}
	}
	noLeaks(heard)
	time.Sleep(300 * time.Millisecond)
}

// expand turns "@pip" into Pip's id, so a row can say that a child's id must (not) appear.
func (w *careWorld) expand(s string) string {
	if strings.HasPrefix(s, "@") {
		return w.ids[s[1:]]
	}
	return s
}

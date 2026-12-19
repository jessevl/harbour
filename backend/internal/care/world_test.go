// @file world_test.go
// @description Test fixtures of the care package: a server with the calendar and care routes over the fake household (the seed's care is the seed's base), the clock at Monday 9 November 2026 07:42, a recording notifier and a fake drafts service, and request helpers.
package care_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/care"
	"harbour/internal/care/model"
	"harbour/internal/seed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

// fakeDrafts records the drafts care asks mail for and hands out ids.
type fakeDrafts struct {
	mu     sync.Mutex
	drafts []care.DraftSpec
	owners []string
	none   bool // no mail account: care answers with a mailto link
}

func (f *fakeDrafts) CreateDraft(_ context.Context, owner string, d care.DraftSpec) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.drafts, f.owners = append(f.drafts, d), append(f.owners, owner)
	return "draft" + string(rune('a'+len(f.drafts))), nil
}

func (f *fakeDrafts) HasAccount(context.Context, string) bool { return !f.none }

type world struct {
	t        testing.TB
	srv      *testutil.Server
	svc      *care.Service
	cal      *calendar.Service
	notifier *care.StubNotifier
	drafts   *fakeDrafts
	ids      map[string]string // jelle, mila, nina, tim, pip, oma, opa
	tok      map[string]string
	now      time.Time
}

func newWorld(t testing.TB) *world {
	t.Helper()
	w := &world{t: t, tok: map[string]string{}, ids: map[string]string{}, notifier: &care.StubNotifier{}, drafts: &fakeDrafts{}}
	cet := time.FixedZone("CET", 3600)
	w.now = time.Date(2026, 11, 9, 7, 42, 0, 0, cet)
	w.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		store := calstore.New(app)
		vis := visibility.New(app, store)
		w.cal = calendar.New(app, store, vis)
		w.cal.SetPlanResolver(care.PlanOf)
		w.svc = care.New(app, store, vis, care.Deps{
			Drafts: w.drafts, Notifier: w.notifier, Events: fakeEvents{w},
			PublicURL: func() string { return "https://harbour.example" }, Now: func() time.Time { return w.now },
		})
		care.RegisterHooks(app, w.svc)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			care.RegisterRoutes(se.Router, w.svc)
			calendar.RegisterRoutes(se.Router, w.cal)
			return se.Next()
		})
	})
	old := calendar.Now
	calendar.Now = func() time.Time { return w.now }
	t.Cleanup(func() { calendar.Now = old })
	if err := seed.Ensure(w.srv.App, testutil.Password); err != nil {
		t.Fatalf("seed: %v", err)
	}
	recs, err := w.srv.App.FindAllRecords("users")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		key := strings.ToLower(strings.Fields(r.GetString("name"))[0])
		w.ids[key] = r.Id
		w.tok[key] = testutil.Token(t, r) // a kid has no sign-in; a minted token is what a stale one would do
	}
	// Oma and Opa are cards of the Family book: named by their card UIDs, and nothing signs in as them.
	w.ids["oma"], w.ids["opa"] = seed.CardRie, seed.CardHans
	return w
}

func (w *world) do(who, method, target, body string, headers ...string) (int, []byte, http.Header) {
	w.t.Helper()
	h := map[string]string{}
	for i := 0; i+1 < len(headers); i += 2 {
		h[headers[i]] = headers[i+1]
	}
	rec := w.srv.Do(testutil.Request{Method: method, URL: target, Token: w.tok[who], Body: body, Headers: h})
	return rec.Code, rec.Body.Bytes(), rec.Header()
}

// call decodes the JSON answer into out (when not nil) and returns the status.
func (w *world) call(who, method, target, body string, out any) int {
	w.t.Helper()
	code, b, _ := w.do(who, method, target, body)
	if out != nil && len(b) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			w.t.Fatalf("%s %s: %d, not JSON: %s", method, target, code, b)
		}
	}
	return code
}

// expect calls and fails the test unless the status is want.
func (w *world) expect(want int, who, method, target, body string, out any) {
	w.t.Helper()
	var raw json.RawMessage
	code := w.call(who, method, target, body, &raw)
	if code != want {
		w.t.Fatalf("%s %s as %s: %d, want %d: %s", method, target, who, code, want, string(raw))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			w.t.Fatalf("%s %s: decode: %v: %s", method, target, err, raw)
		}
	}
}

// id names a person or a place by its short name for use in bodies: people by first name, places by the seed's names.
func (w *world) place(name string) string {
	w.t.Helper()
	var places []struct{ ID, Name string }
	w.expect(200, "jelle", "GET", "/api/care/places", "", &places)
	for _, p := range places {
		if p.Name == name {
			return p.ID
		}
	}
	w.t.Fatalf("no place %q", name)
	return ""
}

// rule finds the seed's rule of a child on a weekday and kind.
func (w *world) rule(child string, weekday int, kind string) string {
	w.t.Helper()
	var plan struct {
		Rules []struct {
			ID      string
			Child   string
			Weekday int
			Kind    string
		}
	}
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2026-11-09", "", &plan)
	for _, r := range plan.Rules {
		if r.Child == w.ids[child] && r.Weekday == weekday && r.Kind == kind {
			return r.ID
		}
	}
	w.t.Fatalf("no rule for %s on %d of kind %s", child, weekday, kind)
	return ""
}

func jsonBody(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// obj is a loosely typed JSON object for reading answers.
type obj = map[string]any

// fakeEvents are the adults' events of the vectors' base: Jelle's two meetings and Mila's day at the office on 11 and 20 November.
type fakeEvents struct{ w *world }

// BusyVersion lets the week answer from the stamp; the fake events never change.
func (fakeEvents) BusyVersion(context.Context, *core.Record, model.Date, model.Date) (string, error) {
	return "fake", nil
}

func (f fakeEvents) Busy(_ context.Context, _ *core.Record, from, to model.Date) ([]model.BusyEvent, error) {
	j, m := f.w.ids["jelle"], f.w.ids["mila"]
	all := []model.BusyEvent{
		{Person: j, Date: "2026-11-11", Start: "10:00", End: "11:00", Busy: true, Category: "online"},
		{Person: j, Date: "2026-11-11", Start: "14:00", End: "14:30", Busy: true, Category: "office"},
		{Person: m, Date: "2026-11-11", Start: "09:00", End: "17:30", Busy: true, Category: "office"},
		{Person: j, Date: "2026-11-20", Start: "10:00", End: "11:00", Busy: true, Category: "online"},
		{Person: j, Date: "2026-11-20", Start: "14:00", End: "14:30", Busy: true, Category: "office"},
	}
	var out []model.BusyEvent
	for _, e := range all {
		if e.Date >= from && e.Date <= to {
			out = append(out, e)
		}
	}
	return out, nil
}

// tokenFor gives the token of the answer link Harbour mailed the contact for the ask: the notifier recorded the links
// (the service keeps only their hash).
func (w *world) tokenFor(ask, who string) string {
	w.t.Helper()
	sent := w.notifier.Sent()
	for i := len(sent) - 1; i >= 0; i-- {
		if sent[i].User == w.ids[who] && sent[i].N.Ask == ask && sent[i].N.Links != nil {
			rest := strings.TrimPrefix(sent[i].N.Links.Yes, "https://harbour.example/answer/")
			return strings.SplitN(rest, "?", 2)[0]
		}
	}
	w.t.Fatalf("no answer link for %s on ask %s", who, ask)
	return ""
}

// @file world_test.go
// @description Test fixtures of the calendar package: a server with the calendar routes, the fake household seeded with the seed's week, and request helpers.
package calendar_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/seed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

type world struct {
	t     testing.TB
	srv   *testutil.Server
	store *calstore.Store
	vis   *visibility.Service
	svc   *calendar.Service
	ids   map[string]string // jelle, mila, nina, tim, pip, oma, opa
	names map[string]string // id to name
	tok   map[string]string
}

// newWorld seeds the fake household with the seed's week. The clock stands at Monday 9 November 2026, 07:42.
func newWorld(t testing.TB) *world {
	t.Helper()
	w := &world{t: t, tok: map[string]string{}, ids: map[string]string{}, names: map[string]string{}}
	w.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		w.store = calstore.New(app)
		w.vis = visibility.New(app, w.store)
		w.svc = calendar.New(app, w.store, w.vis)
		calendar.RegisterHooks(app)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			calendar.RegisterRoutes(se.Router, w.svc)
			return se.Next()
		})
	})
	old := calendar.Now
	calendar.Now = func() time.Time { return time.Date(2026, 11, 9, 7, 42, 0, 0, time.FixedZone("CET", 3600)) }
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
		if key == "oma" || key == "opa" {
			key = strings.ToLower(strings.Fields(r.GetString("name"))[0])
		}
		w.ids[key] = r.Id
		w.names[r.Id] = r.GetString("name")
		w.tok[key] = testutil.Token(t, r) // a kid has no sign-in; a minted token is what a stale one would do
	}
	return w
}

func (w *world) do(who, method, url, body string, headers ...string) (int, []byte, http.Header) {
	w.t.Helper()
	h := map[string]string{}
	for i := 0; i+1 < len(headers); i += 2 {
		h[headers[i]] = headers[i+1]
	}
	rec := w.srv.Do(testutil.Request{Method: method, URL: url, Token: w.tok[who], Body: body, Headers: h})
	return rec.Code, rec.Body.Bytes(), rec.Header()
}

// get decodes the JSON answer into out and returns the status.
func (w *world) call(who, method, url, body string, out any, headers ...string) int {
	w.t.Helper()
	code, b, _ := w.do(who, method, url, body, headers...)
	if out != nil && len(b) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			w.t.Fatalf("%s %s: %d, not JSON: %s", method, url, code, b)
		}
	}
	return code
}

func (w *world) collection(owner, slug string) *calstore.Collection {
	w.t.Helper()
	o := ""
	if owner != "" {
		o = w.ids[owner]
	}
	c, err := w.store.CollectionBySlug(context.Background(), o, "calendar", slug)
	if err != nil {
		w.t.Fatalf("collection %s/%s: %v", owner, slug, err)
	}
	return c
}

type rangeAnswer struct {
	TZ        string `json:"tz"`
	Version   string `json:"version"`
	Instances []struct {
		Key, Object, Collection, Summary, Start, End, Level, Hue, Status, Handoff string
		RecurrenceID                                                              *string
		AllDay                                                                    bool
		Lanes, For                                                                []string
	} `json:"instances"`
	Objects []struct {
		ID, ETag  string
		Master    struct{ Summary, UID string }
		Overrides []struct{ RecurrenceID string }
	} `json:"objects"`
	Meals []struct {
		Date, Dish string
		Anyone     bool
		NoCooking  bool
	} `json:"meals"`
	Birthdays []struct {
		Name, ShortName, Date string
		Turns                 *int
	} `json:"birthdays"`
	Status struct {
		Events  int
		Dinners struct{ Days, Planned int }
	} `json:"status"`
}

func (w *world) h3(who string) rangeAnswer {
	w.t.Helper()
	var r rangeAnswer
	if code := w.call(who, "GET", "/api/calendar/range?from=2026-11-09&to=2026-11-16", "", &r); code != 200 {
		w.t.Fatalf("range: %d", code)
	}
	return r
}

func t0() context.Context { return context.Background() }

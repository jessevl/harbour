// @file world_test.go
// @description Test fixtures of the family package: a server with the calendar and family routes (and a test-only route that answers the Today engine, which has no endpoint of its own), the fake household seeded with the seed's week, the clock at Monday 9 November 2026 07:42, and request helpers.
package family_test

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
	"harbour/internal/family"
	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/seed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

// testTodayURL answers the Today engine in these tests.
const testTodayURL = "/test/family/today"

type world struct {
	t     testing.TB
	srv   *testutil.Server
	store *calstore.Store
	cal   *calendar.Service
	fam   *family.Service
	ids   map[string]string // jelle, mila, nina, tim, pip, oma, opa
	tok   map[string]string
}

// newWorld seeds the fake household. Oma Rie and Opa Hans are helpers without a sign-in; Jelle is the admin, Mila an adult.
func newWorld(t testing.TB) *world {
	t.Helper()
	w := &world{t: t, tok: map[string]string{}, ids: map[string]string{}}
	w.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		jobs.New(app, 1) // registered but never started: a queued job stays pending, so a test can see it
		w.store = calstore.New(app)
		vis := visibility.New(app, w.store)
		w.cal = calendar.New(app, w.store, vis)
		w.fam = family.New(app, w.store, vis, w.cal)
		calendar.RegisterHooks(app)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			calendar.RegisterRoutes(se.Router, w.cal)
			family.RegisterRoutes(se.Router, w.fam)
			// The Today engine behind GET /api/home, read as a person: only these tests use it.
			se.Router.GET(testTodayURL, func(e *core.RequestEvent) error {
				p, err := household.Require(e, household.RoleAdult, household.RoleKid)
				if err != nil {
					return err
				}
				out, err := w.fam.Today(e.Request.Context(), p, e.Request.URL.Query().Get("date"))
				if err != nil {
					return e.BadRequestError(err.Error(), nil)
				}
				return e.JSON(http.StatusOK, out)
			})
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
		w.ids[key] = r.Id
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

// call decodes the JSON answer into out (when not nil) and returns the status.
func (w *world) call(who, method, url, body string, out any) int {
	w.t.Helper()
	code, b, _ := w.do(who, method, url, body)
	if out != nil && len(b) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			w.t.Fatalf("%s %s: %d, not JSON: %s", method, url, code, b)
		}
	}
	return code
}

type whereJSON struct {
	Kind, Label string
	Until       *string
}

type todayJSON struct {
	Date, TZ, Version, Headline, DinnerTime string
	People                                  []struct {
		User  string
		Where whereJSON
	}
	Timeline []struct {
		Key, Object, Summary, Start, Level string
		Lanes                              []string
	}
	Dinner *struct {
		ID, Dish, Cook, Verb, Reason string
		Anyone, NoCooking            bool
	}
	Question *struct{ Kind, Text, Date, Thread, Action string }
}

func (w *world) today(who, date string) todayJSON {
	w.t.Helper()
	var out todayJSON
	if code := w.call(who, "GET", testTodayURL+"?date="+date, "", &out); code != 200 {
		w.t.Fatalf("today as %s: %d", who, code)
	}
	return out
}

func (w *world) whereOf(td todayJSON, who string) whereJSON {
	w.t.Helper()
	for _, p := range td.People {
		if p.User == w.ids[who] {
			return p.Where
		}
	}
	w.t.Fatalf("%s is not among the people", who)
	return whereJSON{}
}

// saveMeal writes a dinner through PocketBase's record API, as the app does.
func (w *world) saveMeal(who, method, path, body string) {
	w.t.Helper()
	if code, b, _ := w.do(who, method, path, body); code >= 300 {
		w.t.Fatalf("%s %s: %d %s", method, path, code, b)
	}
}

func (w *world) mealID(date string) string {
	w.t.Helper()
	var list struct{ Items []struct{ ID string } }
	if code := w.call("mila", "GET", "/api/collections/meals/records?filter=(date='"+date+"')", "", &list); code != 200 || len(list.Items) != 1 {
		w.t.Fatalf("meal %s: %d %v", date, code, list)
	}
	return list.Items[0].ID
}

func (w *world) collectionID(owner, slug string) string {
	w.t.Helper()
	o := ""
	if owner != "" {
		o = w.ids[owner]
	}
	c, err := w.store.CollectionBySlug(context.Background(), o, "calendar", slug)
	if err != nil {
		w.t.Fatalf("collection %s/%s: %v", owner, slug, err)
	}
	return c.ID
}

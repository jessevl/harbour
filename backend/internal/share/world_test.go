// @file world_test.go
// @description Test fixtures of the share package: a server with the calendar and share routes, the fake household, the clock at Monday 9 November 2026 07:42, and request helpers.
package share_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/jobs"
	"harbour/internal/seed"
	"harbour/internal/server"
	"harbour/internal/share"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

type world struct {
	t      testing.TB
	srv    *testutil.Server
	store  *calstore.Store
	vis    *visibility.Service
	cal    *calendar.Service
	share  *share.Service
	public string // what the household's public address is
	now    time.Time
	ids    map[string]string
	tok    map[string]string
}

// newWorld seeds the fake household (Jelle the admin, Mila an adult, Nina, Tim and Pip kids).
func newWorld(t testing.TB) *world {
	t.Helper()
	w := &world{t: t, tok: map[string]string{}, ids: map[string]string{}, public: "https://home.example.org", now: time.Date(2026, 11, 9, 7, 42, 0, 0, time.FixedZone("CET", 3600))}
	w.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		jobs.New(app, 1)
		w.store = calstore.New(app)
		w.vis = visibility.New(app, w.store)
		w.cal = calendar.New(app, w.store, w.vis)
		calendar.RegisterHooks(app)
		w.share = share.New(app, w.store, w.vis, w.cal, share.Options{
			PublicURL:  func() string { return w.public },
			PerAddress: server.NewRateLimiter(60, time.Minute),
		})
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			calendar.RegisterRoutes(se.Router, w.cal)
			share.RegisterRoutes(se.Router, w.share)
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
		w.tok[key] = testutil.Token(t, r) // a kid has no sign-in, so a kid's token is minted: what a stale one would do
	}
	return w
}

func (w *world) req(r testutil.Request) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.srv.Do(r)
}

// as calls the API as a person ("" is nobody) and decodes a JSON answer into out when it is not nil.
func (w *world) as(who, method, url, body string, out any) int {
	w.t.Helper()
	rec := w.req(testutil.Request{Method: method, URL: url, Token: w.tok[who], Body: body})
	if out != nil && rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			w.t.Fatalf("%s %s: %d, not JSON: %s", method, url, rec.Code, rec.Body.String())
		}
	}
	return rec.Code
}

func (w *world) calendarID(owner, slug string) string {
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

// @file world_test.go
// @description Test fixtures of the contacts package: a server with the calendar and contacts routes and the job queue, a small household (optionally the seeded one), and request helpers.
package contacts_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/contacts"
	"harbour/internal/jobs"
	"harbour/internal/seed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

type world struct {
	t     testing.TB
	srv   *testutil.Server
	store *calstore.Store
	svc   *contacts.Service
	jobs  *jobs.Manager
	ids   map[string]string
	tok   map[string]string
}

func newWorld(t testing.TB, seeded bool) *world {
	t.Helper()
	w := &world{t: t, ids: map[string]string{}, tok: map[string]string{}}
	w.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		w.store = calstore.New(app)
		vis := visibility.New(app, w.store)
		cal := calendar.New(app, w.store, vis)
		w.svc = contacts.New(app, w.store, vis, cal)
		calendar.RegisterHooks(app)
		w.jobs = jobs.New(app, 2)
		contacts.RegisterJobs(w.jobs, w.svc)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			calendar.RegisterRoutes(se.Router, cal)
			contacts.RegisterRoutes(se.Router, w.svc)
			jobs.RegisterRoutes(se.Router)
			return se.Next()
		})
	})
	old := calendar.Now
	calendar.Now = func() time.Time { return time.Date(2026, 11, 9, 7, 42, 0, 0, time.FixedZone("CET", 3600)) }
	t.Cleanup(func() { calendar.Now = old })
	if seeded {
		if err := seed.Ensure(w.srv.App, testutil.Password); err != nil {
			t.Fatal(err)
		}
	} else {
		testutil.CreateHousehold(t, w.srv.App)
		testutil.CreatePerson(t, w.srv.App, testutil.Person{Name: "Jelle", Email: "jelle@example.org", Admin: true})
		testutil.CreatePerson(t, w.srv.App, testutil.Person{Name: "Mila", Email: "mila@example.org"})
		testutil.CreatePerson(t, w.srv.App, testutil.Person{Name: "Nina", Email: "nina@example.org", Role: "kid", SchoolGroup: "group 5"})
	}
	recs, _ := w.srv.App.FindAllRecords("users")
	for _, r := range recs {
		name := r.GetString("name")
		key := map[string]string{"Jelle": "jelle", "Mila": "mila", "Nina": "nina"}[name]
		if key == "" {
			continue
		}
		w.ids[key] = r.Id
		w.tok[key] = testutil.Token(t, r) // a kid has no sign-in; a minted token is what a stale one would do
	}
	if err := w.jobs.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.jobs.Stop)
	return w
}

func (w *world) do(who, method, url, body string, headers ...string) (int, []byte, http.Header) {
	h := map[string]string{}
	for i := 0; i+1 < len(headers); i += 2 {
		h[headers[i]] = headers[i+1]
	}
	rec := w.srv.Do(testutil.Request{Method: method, URL: url, Token: w.tok[who], Body: body, Headers: h})
	return rec.Code, rec.Body.Bytes(), rec.Header()
}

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

func (w *world) book(owner, slug string) string {
	w.t.Helper()
	o := ""
	if owner != "" {
		o = w.ids[owner]
	}
	c, err := w.store.CollectionBySlug(context.Background(), o, "addressbook", slug)
	if err != nil {
		w.t.Fatalf("book %s: %v", slug, err)
	}
	return c.ID
}

func (w *world) upload(who, book, name, onDup string, data []byte) (int, []byte) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("book", book)
	if onDup != "" {
		_ = mw.WriteField("onDuplicate", onDup)
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	rec := w.srv.Do(testutil.Request{Method: "POST", URL: "/api/contacts/import", Token: w.tok[who], Body: buf.String(), ContentType: mw.FormDataContentType()})
	return rec.Code, rec.Body.Bytes()
}

type card struct {
	ID, Book, Folder, Href, UID, ETag, Version string
	Kind                                       string
	Name                                       struct{ Full, Given, Family string }
	Phones, Emails                             []struct{ Value string }
	Members                                    []struct{ Card, ID, Role string }
	Homes                                      []string
	Notes, Nickname, Org                       string
	Addresses                                  []struct{ Street, Locality string }
}

// @file env_test.go
// @description Shared setup of the Google tests: a temporary app with the household, the registry with the google provider over the fake Google, the job queue, and helpers that walk the consent flow like a browser does (start, the fake's consent page, the return address), call the endpoints and wait with a hard cap.
// Used by: the other *_test.go files of package google_test.
package google_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calstore"
	"harbour/internal/connectors"
	"harbour/internal/connectors/fakes"
	"harbour/internal/connectors/google"
	"harbour/internal/jobs"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

const (
	clientID     = "1234567890-abcdefghijklmnop.apps.googleusercontent.com"
	clientSecret = "GOCSPX-fake-secret-for-tests"
	publicURL    = "https://home.example.org"
)

var ctx = context.Background()

type env struct {
	t      *testing.T
	srv    *testutil.Server
	reg    *connectors.Registry
	prov   *google.Provider
	store  *calstore.Store
	set    *fakes.Set
	g      *fakes.Google
	tok    map[string]string
	people map[string]*core.Record
	public string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, set: fakes.New(), tok: map[string]string{}, people: map[string]*core.Record{}, public: publicURL}
	e.g = e.set.Google
	e.g.ClientID, e.g.ClientSecret = clientID, clientSecret
	e.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		e.store = calstore.New(app)
		vis := visibility.New(app, e.store)
		e.reg = connectors.New(app, e.store, vis, connectors.Options{Transport: e.set.Transport()})
		e.prov = google.New(app, e.reg, google.Options{})
		e.reg.Register(e.prov)
		e.store.RegisterComputed(calstore.RemoteKind, e.reg.Live())
		e.store.RegisterRemote(calstore.RemoteKind, e.reg.Live())
		e.store.SetNotifier(e.reg.WrapNotifier(nopNotifier{}))
		mgr := jobs.New(app, 3)
		mgr.PollInterval = 20 * time.Millisecond
		connectors.RegisterJobs(mgr, e.reg)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			connectors.RegisterRoutes(se.Router, e.reg, func() string { return e.public })
			google.RegisterRoutes(se.Router, e.prov, func() string { return e.public })
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, e.srv.App)
	for name, p := range map[string]testutil.Person{
		"jelle": {Name: "Jelle", Email: "jelle@example.org", Admin: true},
		"mila":  {Name: "Mila", Email: "mila@example.org"},
		"nina":  {Name: "Nina", Email: "nina@example.org", Role: "kid"},
	} {
		e.people[name] = testutil.CreatePerson(t, e.srv.App, p)
		e.tok[name] = testutil.Token(t, e.people[name])
	}
	_ = e.store.EnsureFamilySpace(ctx)
	for _, u := range e.people {
		_ = e.store.EnsurePersonCollections(ctx, u)
	}
	secret := clientSecret
	if err := e.reg.SetApp("google", clientID, &secret, ""); err != nil {
		t.Fatal(err)
	}
	mgr := jobs.Get(e.srv.App)
	if err := mgr.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mgr.Stop)
	return e
}

type nopNotifier struct{}

func (nopNotifier) Changed(string, int64, []string, []string) {}
func (nopNotifier) Rules(string, int64)                       {}

func (e *env) do(method, path, who, body string) *httptest.ResponseRecorder {
	return e.srv.Do(testutil.Request{Method: method, URL: path, Token: e.tok[who], Body: body})
}

func (e *env) json(rec *httptest.ResponseRecorder) map[string]any {
	e.t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.t.Fatalf("not JSON (%d): %s", rec.Code, rec.Body.String())
	}
	return out
}

func (e *env) eventually(d time.Duration, what string, cond func() bool) {
	e.t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatalf("timed out after %s waiting for %s", d, what)
}

func str(v any) string { s, _ := v.(string); return s }

// start begins a consent and returns the flow.
func (e *env) start(who, purpose string) map[string]any {
	e.t.Helper()
	rec := e.do("POST", "/api/connect/google", who, purpose)
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("start = %d %s", rec.Code, rec.Body.String())
	}
	return e.json(rec)
}

// consent plays the browser: the consent page (the fake) and the return address. It returns the status and Location of the return.
func (e *env) consent(flow map[string]any) (int, string) {
	e.t.Helper()
	back, err := e.g.Authorize(str(flow["authorizeUrl"]))
	if err != nil {
		e.t.Fatalf("consent page: %v", err)
	}
	return e.ret(back)
}

func (e *env) ret(back string) (int, string) {
	u, err := url.Parse(back)
	if err != nil {
		e.t.Fatal(err)
	}
	rec := e.srv.Do(testutil.Request{Method: "GET", URL: u.Path + "?" + u.RawQuery})
	return rec.Code, rec.Header().Get("Location")
}

func (e *env) flow(who, id string) map[string]any {
	e.t.Helper()
	rec := e.do("GET", "/api/connect/flows/"+id, who, "")
	if rec.Code != http.StatusOK {
		e.t.Fatalf("flow = %d %s", rec.Code, rec.Body.String())
	}
	return e.json(rec)
}

// signIn runs a whole sign-in and returns the connector's id.
func (e *env) signIn(who, purpose string) string {
	e.t.Helper()
	f := e.start(who, purpose)
	if code, loc := e.consent(f); code != http.StatusSeeOther || !strings.Contains(loc, "flow="+str(f["id"])) {
		e.t.Fatalf("return = %d %s", code, loc)
	}
	done := e.flow(who, str(f["id"]))
	if done["state"] != "done" {
		e.t.Fatalf("flow = %v", done)
	}
	return str(done["connector"])
}

func (e *env) collection(connector, kind string) string {
	e.t.Helper()
	var id string
	e.eventually(10*time.Second, "the "+kind+" collection", func() bool {
		_ = e.srv.App.DB().NewQuery("SELECT id FROM dav_collections WHERE connector = {:c} AND kind = {:k} LIMIT 1").Bind(map[string]any{"c": connector, "k": kind}).Row(&id)
		return id != ""
	})
	return id
}

func (e *env) objects(collection string) int {
	var n int
	_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM dav_objects WHERE collection = {:c} AND deletedAt = ''").Bind(map[string]any{"c": collection}).Row(&n)
	return n
}

func (e *env) sync(connector string) {
	e.t.Helper()
	if _, err := e.reg.Sync(ctx, connector); err != nil {
		e.t.Fatalf("sync: %v", err)
	}
}

func (e *env) href(collection, remoteID string) string {
	e.t.Helper()
	var h string
	if err := e.srv.App.DB().NewQuery("SELECT href FROM connector_items WHERE collection = {:c} AND remoteId = {:r}").Bind(map[string]any{"c": collection, "r": remoteID}).Row(&h); err != nil {
		e.t.Fatalf("no item %s: %v", remoteID, err)
	}
	return h
}

func (e *env) text(collection, href string) string {
	e.t.Helper()
	o, err := e.store.Object(ctx, collection, href)
	if err != nil {
		e.t.Fatal(err)
	}
	return string(o.Data)
}

// edit rewrites a stored object in Harbour (an app write).
func (e *env) edit(collection, href, from, to string) {
	e.t.Helper()
	o, err := e.store.Object(ctx, collection, href)
	if err != nil {
		e.t.Fatal(err)
	}
	if !strings.Contains(string(o.Data), from) {
		e.t.Fatalf("%q is not in\n%s", from, o.Data)
	}
	if _, err := e.store.Put(ctx, collection, href, []byte(strings.Replace(string(o.Data), from, to, 1)), calstore.PutOptions{Via: "api", IfMatch: o.ETag}); err != nil {
		e.t.Fatal(err)
	}
}

// waitFirst waits for the first check of a new connector to finish.
func (e *env) waitFirst(connector string) {
	e.t.Helper()
	e.eventually(10*time.Second, "the first check", func() bool {
		return str(e.json(e.do("GET", "/api/connectors/"+connector, "mila", ""))["state"]) == "ok"
	})
}

const bothParts = `{"calendar":true,"contacts":"keep","returnTo":"/settings/connectors"}`

// quiet waits until Google has seen no new request for 300 ms (the queued check of a new connector has finished), at most 10 s,
// so a test's edits are not overtaken by it.
func (e *env) quiet() {
	e.t.Helper()
	last, since := -1, time.Now()
	e.eventually(10*time.Second, "Google to be quiet", func() bool {
		n := len(e.g.Requests())
		if n != last {
			last, since = n, time.Now()
			return false
		}
		return time.Since(since) > 300*time.Millisecond
	})
}

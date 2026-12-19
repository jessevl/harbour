// @file harness_test.go
// @description Test harness for the DAV server: a temporary PocketBase app with a household, test doubles for visibility and device passwords, an httptest server, and helpers for raw requests and multistatus answers.
// Used by: dav_test.go and the -tags davint conformance suite.
//
// It runs the real visibility and devices services over a temporary PocketBase app, with the computed collections
// (meals, birthdays) replaced by fakes that a test controls.
package dav

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calstore"
	"harbour/internal/dav/davxml"
	"harbour/internal/devices"
	"harbour/internal/household"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

// ---- computed double ----

type fakeComputed struct {
	mu      sync.Mutex
	version string
	objects []calstore.ComputedObject
	lists   int // how many times List ran
}

func (f *fakeComputed) set(version string, objs ...calstore.ComputedObject) {
	f.mu.Lock()
	f.version, f.objects = version, objs
	f.mu.Unlock()
}

func (f *fakeComputed) Version(ctx context.Context, viewer string, c *calstore.Collection) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.version, nil
}

func (f *fakeComputed) List(ctx context.Context, viewer string, c *calstore.Collection) ([]calstore.ComputedObject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists++
	return append([]calstore.ComputedObject(nil), f.objects...), nil
}

// ---- environment ----

type person struct {
	rec      *core.Record
	user     string // sign-in name: the e-mail address
	password string
	device   string
}

type env struct {
	t        testing.TB
	app      *tests.TestApp
	store    *calstore.Store
	vis      *visibility.Service
	devs     *devices.Service
	srv      *Server
	ts       *httptest.Server
	meals    *fakeComputed
	birthday *fakeComputed
	jelle    person
	mila     person
}

func newEnv(t testing.TB, cfg Config) *env {
	t.Helper()
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	e := &env{t: t, app: app, store: calstore.New(app), meals: &fakeComputed{}, birthday: &fakeComputed{}}
	e.vis = visibility.New(app, e.store)
	e.devs = devices.New(app, func() string { return "https://home.test" })
	e.store.RegisterComputed("meals", e.meals)
	e.store.RegisterComputed("birthdays", e.birthday)
	e.meals.set("1")
	e.birthday.set("1")

	mk := func(name, email, role string, admin bool, books string) person {
		rec := testutil.CreatePerson(t, app, testutil.Person{Name: name, Email: email, Role: role, Admin: admin})
		p := person{rec: rec, user: email}
		p.password, p.device = e.newDevice(rec, "android", books)
		return p
	}
	e.jelle = mk("Jelle", "jelle@harbour.test", "adult", true, "all")
	e.mila = mk("Mila", "mila@harbour.test", "adult", false, "all")
	if err := e.store.EnsureFamilySpace(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, p := range []person{e.jelle, e.mila} {
		if err := e.store.EnsurePersonCollections(context.Background(), p.rec); err != nil {
			t.Fatal(err)
		}
	}
	srv, err := New(app, e.store, e.vis, e.devs, cfg)
	if err != nil {
		t.Fatal(err)
	}
	e.srv = srv
	e.ts = httptest.NewServer(srv)
	t.Cleanup(e.ts.Close)
	return e
}

// collection returns the stored collection of an owner and slug.
func (e *env) collection(owner, kind, slug string) *calstore.Collection {
	e.t.Helper()
	c, err := e.store.CollectionBySlug(context.Background(), owner, kind, slug)
	if err != nil {
		e.t.Fatalf("collection %s/%s: %v", owner, slug, err)
	}
	return c
}

// ---- requests ----

type resp struct {
	Status int
	Header http.Header
	Body   []byte
}

func (r *resp) String() string { return string(r.Body) }

type rqOpt struct {
	user    *person
	pass    string // overrides the person's password
	headers map[string]string
	body    string
	noAuth  bool
}

// do sends a raw request as a person. path starts with "/".
func (e *env) do(p *person, method, path string, headers map[string]string, body string) *resp {
	return e.doOpt(method, path, rqOpt{user: p, headers: headers, body: body})
}

func (e *env) doOpt(method, path string, o rqOpt) *resp {
	e.t.Helper()
	req, err := http.NewRequest(method, e.ts.URL+path, strings.NewReader(o.body))
	if err != nil {
		e.t.Fatal(err)
	}
	if !o.noAuth && o.user != nil {
		pw := o.pass
		if pw == "" {
			pw = o.user.password
		}
		req.SetBasicAuth(o.user.user, pw)
	}
	for k, v := range o.headers {
		req.Header.Set(k, v)
	}
	if o.body != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 30 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return &resp{Status: res.StatusCode, Header: res.Header, Body: b}
}

// ---- multistatus ----

type msResponse struct {
	Href    string
	Status  int                          // of the response itself, when it has no propstats
	Props   map[davxml.Name]*davxml.Elem // properties with a 2xx status
	Missing map[davxml.Name]int          // properties with another status
}

type multistatus struct {
	Responses []msResponse
	SyncToken string
}

func (m *multistatus) find(href string) *msResponse {
	for i := range m.Responses {
		if m.Responses[i].Href == href {
			return &m.Responses[i]
		}
	}
	return nil
}

func (m *multistatus) hrefs() []string {
	var out []string
	for _, r := range m.Responses {
		out = append(out, r.Href)
	}
	return out
}

func statusCode(line string) int {
	var code int
	_, _ = fmt.Sscanf(strings.TrimSpace(line), "HTTP/1.1 %d", &code)
	return code
}

func parseMultistatus(t testing.TB, r *resp) *multistatus {
	t.Helper()
	if r.Status != http.StatusMultiStatus {
		t.Fatalf("status %d, want 207: %s", r.Status, r.Body)
	}
	root, err := davxml.ParseBytes(r.Body)
	if err != nil {
		t.Fatalf("parse multistatus: %v\n%s", err, r.Body)
	}
	ms := &multistatus{SyncToken: root.Child(davxml.D("sync-token")).Content()}
	for _, re := range root.Children(davxml.D("response")) {
		out := msResponse{Href: re.Child(davxml.D("href")).Content(), Props: map[davxml.Name]*davxml.Elem{}, Missing: map[davxml.Name]int{}}
		if st := re.Child(davxml.D("status")); st != nil {
			out.Status = statusCode(st.Content())
		}
		for _, ps := range re.Children(davxml.D("propstat")) {
			code := statusCode(ps.Child(davxml.D("status")).Content())
			for _, p := range ps.Child(davxml.D("prop")).Kids {
				if code/100 == 2 {
					out.Props[p.Name] = p
				} else {
					out.Missing[p.Name] = code
				}
			}
		}
		ms.Responses = append(ms.Responses, out)
	}
	return ms
}

// ---- fixtures ----

func event(uid, summary, start, end string, extra ...string) string {
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Test//EN", "BEGIN:VEVENT", "UID:" + uid, "DTSTAMP:20261101T100000Z",
		"DTSTART:" + start, "DTEND:" + end, "SUMMARY:" + summary}
	lines = append(lines, extra...)
	lines = append(lines, "END:VEVENT", "END:VCALENDAR")
	return strings.Join(lines, "\r\n") + "\r\n"
}

// calPath and bookPath are the DAV paths of a person's collection.
func calPath(p person, seg string) string  { return "/dav/calendars/" + p.rec.Id + "/" + seg + "/" }
func bookPath(p person, seg string) string { return "/dav/addressbooks/" + p.rec.Id + "/" + seg + "/" }

func (e *env) put(p *person, path, body string, headers map[string]string) *resp {
	e.t.Helper()
	h := map[string]string{"Content-Type": "text/calendar; charset=utf-8"}
	if strings.HasSuffix(path, ".vcf") {
		h["Content-Type"] = "text/vcard; charset=utf-8"
	}
	for k, v := range headers {
		h[k] = v
	}
	return e.do(p, "PUT", path, h, body)
}

func (e *env) mustPut(p *person, path, body string) *resp {
	e.t.Helper()
	r := e.put(p, path, body, nil)
	if r.Status != http.StatusCreated && r.Status != http.StatusNoContent {
		e.t.Fatalf("PUT %s: %d %s", path, r.Status, r.Body)
	}
	return r
}

func propfindBody(names ...string) string {
	var b strings.Builder
	b.WriteString(`<D:propfind xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:CR="urn:ietf:params:xml:ns:carddav" xmlns:CS="http://calendarserver.org/ns/" xmlns:A="http://apple.com/ns/ical/" xmlns:X="urn:example:x"><D:prop>`)
	for _, n := range names {
		b.WriteString("<" + n + "/>")
	}
	b.WriteString(`</D:prop></D:propfind>`)
	return b.String()
}

const reportNS = `xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:CR="urn:ietf:params:xml:ns:carddav" xmlns:CS="http://calendarserver.org/ns/"`

// newDevice makes a device password for a person with the real service and returns it with the device id.
func (e *env) newDevice(rec *core.Record, platform, books string) (password, id string) {
	e.t.Helper()
	owner := &household.Person{ID: rec.Id, Role: household.Role(rec.GetString("role")), Admin: rec.GetBool("admin"), Email: rec.Email()}
	c, err := e.devs.Create(context.Background(), owner, devices.CreateInput{Name: "Test " + platform, Platform: platform, Books: books})
	if err != nil {
		e.t.Fatalf("create device: %v", err)
	}
	return c.Password, c.Device.ID
}

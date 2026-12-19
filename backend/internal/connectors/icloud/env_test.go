// @file env_test.go
// @description Shared setup of the iCloud and CalDAV tests: a temporary app with the household, the registry with both providers over the fake DAV servers, the job queue, mail dialing the IMAP and SMTP fakes with a password, discover over the fakes' network with a resolver double, and helpers for the endpoints and for waiting with a hard cap.
// Used by: the other *_test.go files of package icloud_test.
package icloud_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calstore"
	"harbour/internal/connectors"
	"harbour/internal/connectors/fakes"
	"harbour/internal/connectors/icloud"
	"harbour/internal/connectors/mailbridge"
	"harbour/internal/discover"
	"harbour/internal/jobs"
	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/imap"
	"harbour/internal/mailsrc/imap/imapfake"
	"harbour/internal/mailsrc/smtp"
	"harbour/internal/mailsrc/smtp/smtpfake"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

const (
	appPassword = "abcd-efgh-ijkl-mnop"
	icloudMail  = "mila@icloud.com"
)

var ctx = context.Background()

// resolver is the DNS double: SRV records for the CalDAV test domain, nothing else.
type resolver struct{ srv map[string]*net.SRV }

func (r resolver) LookupSRV(_ context.Context, service, _, name string) (string, []*net.SRV, error) {
	if s, ok := r.srv[service+"."+name]; ok {
		return "", []*net.SRV{s}, nil
	}
	return "", nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func (resolver) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

type env struct {
	t      *testing.T
	srv    *testutil.Server
	reg    *connectors.Registry
	store  *calstore.Store
	mail   *mail.Service
	set    *fakes.Set
	imap   *imapfake.Fake
	smtp   *smtpfake.Fake
	tok    map[string]string
	people map[string]*core.Record
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, set: fakes.New(), tok: map[string]string{}, people: map[string]*core.Record{}}
	e.imap = imapfake.New(t, icloudMail, appPassword)
	e.smtp = smtpfake.New(t, icloudMail, appPassword)
	hc := &http.Client{Transport: e.set.Transport()}
	disc := discover.New(hc, discover.Options{Resolver: resolver{srv: map[string]*net.SRV{
		"caldavs.srv.example":  {Target: "dav.fake.harbour.test.", Port: 443},
		"carddavs.srv.example": {Target: "dav.fake.harbour.test.", Port: 443},
	}}, URLs: discover.URLs{
		WellKnownCalDAV:  "https://{domain}/.well-known/caldav",
		WellKnownCardDAV: "https://{domain}/.well-known/carddav",
	}})
	e.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		e.store = calstore.New(app)
		vis := visibility.New(app, e.store)
		e.reg = connectors.New(app, e.store, vis, connectors.Options{Transport: e.set.Transport()})
		e.reg.Register(icloud.New("icloud"))
		e.reg.Register(icloud.New("caldav"))
		e.store.RegisterComputed(calstore.RemoteKind, e.reg.Live())
		e.store.RegisterRemote(calstore.RemoteKind, e.reg.Live())
		e.store.SetNotifier(e.reg.WrapNotifier(nopNotifier{}))
		e.mail = mail.New(app, mail.Deps{Discover: disc, Dial: mailsrc.Dialers{
			IMAP: func(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
				return imap.Open(ctx, a, imap.Options{TLSConfig: e.imap.TLSConfig})
			},
			SMTP: func(ctx context.Context, a mailsrc.Account) (mailsrc.Sender, error) {
				return smtp.Open(ctx, a, smtp.Options{TLSConfig: e.smtp.TLSConfig})
			},
		}})
		e.reg.SetMail(mailbridge.New(e.mail))
		mgr := jobs.New(app, 3)
		mgr.PollInterval = 20 * time.Millisecond
		connectors.RegisterJobs(mgr, e.reg)
		routes := icloud.NewRoutes(app, e.reg, icloud.Options{Discover: disc, LAN: true,
			IMAP: &connectors.MailEndpoint{Host: e.imap.Host, Port: e.imap.Port, Security: "none"},
			SMTP: &connectors.MailEndpoint{Host: e.smtp.Host, Port: e.smtp.Port, Security: "none"}})
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			connectors.RegisterRoutes(se.Router, e.reg, func() string { return "https://home.example.org" })
			icloud.RegisterRoutes(se.Router, routes)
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
	mgr := jobs.Get(e.srv.App)
	if err := mgr.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mgr.Stop)
	sup, err := e.mail.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sup.Stop)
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

// eventually polls cond every 20 ms for at most d.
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

// connect signs Mila in to iCloud and returns the connector's id.
func (e *env) connect(body string) string {
	e.t.Helper()
	rec := e.do("POST", "/api/connect/icloud", "mila", body)
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("connect = %d %s", rec.Code, rec.Body.String())
	}
	return str(e.json(rec)["id"])
}

const bothParts = `{"email":"` + icloudMail + `","appPassword":"` + appPassword + `","calendar":true,"contacts":"keep"}`

// collection returns the id of the connector's collection with a remote name.
func (e *env) collection(connector, name string) string {
	e.t.Helper()
	var id string
	e.eventually(10*time.Second, "the collection "+name, func() bool {
		_ = e.srv.App.DB().NewQuery("SELECT id FROM dav_collections WHERE connector = {:c} AND name = {:n} LIMIT 1").Bind(map[string]any{"c": connector, "n": name}).Row(&id)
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

func (e *env) text(collection, href string) string {
	e.t.Helper()
	o, err := e.store.Object(ctx, collection, href)
	if err != nil {
		e.t.Fatal(err)
	}
	return string(o.Data)
}

// hrefOf returns the Harbour href of the object with a remote id suffix (such as "e1.ics").
func (e *env) hrefOf(collection, remoteSuffix string) string {
	e.t.Helper()
	var h string
	if err := e.srv.App.DB().NewQuery("SELECT href FROM connector_items WHERE collection = {:c} AND remoteId LIKE {:r}").Bind(map[string]any{"c": collection, "r": "%" + remoteSuffix}).Row(&h); err != nil {
		e.t.Fatalf("no item %s: %v", remoteSuffix, err)
	}
	return h
}

func testutilRequest(method, url, body string) testutil.Request {
	return testutil.Request{Method: method, URL: url, Body: body}
}

// quiet waits until the fake has seen no new request for 300 ms (the queued check of a new connector has finished), at most 10 s.
func (e *env) quiet(d *fakes.DAV) {
	e.t.Helper()
	last, since := -1, time.Now()
	e.eventually(10*time.Second, "the provider to be quiet", func() bool {
		n := len(d.Requests())
		if n != last {
			last, since = n, time.Now()
			return false
		}
		return time.Since(since) > 300*time.Millisecond
	})
}

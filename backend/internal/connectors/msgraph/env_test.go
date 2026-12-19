// @file env_test.go
// @description Shared setup of the Microsoft tests: a temporary app with the household, the registry with the msgraph provider over the fake Microsoft, the job queue running with a short poll, mail with its supervisor dialing the IMAP and SMTP fakes with XOAUTH2 (tokens the Microsoft fake issued), and helpers for the HTTP endpoints, waiting with a hard cap and a provider connection that signs in through the fake without the registry.
// Used by: the other *_test.go files of package msgraph_test.
package msgraph_test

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
	"harbour/internal/connectors/mailbridge"
	"harbour/internal/connectors/msgraph"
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

const clientID = "0a1b2c3d-4e5f-6789-abcd-ef0123456789"

var ctx = context.Background()

type env struct {
	t      *testing.T
	srv    *testutil.Server
	reg    *connectors.Registry
	prov   *msgraph.Provider
	store  *calstore.Store
	mail   *mail.Service
	set    *fakes.Set
	ms     *fakes.Microsoft
	imap   *imapfake.Fake
	smtp   *smtpfake.Fake
	tok    map[string]string
	people map[string]*core.Record
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, set: fakes.New(), tok: map[string]string{}, people: map[string]*core.Record{}}
	e.ms = e.set.Microsoft
	e.imap = imapfake.New(t, fakes.MSAddress, "never-used")
	e.imap.AcceptTokens(e.ms.ValidOutlookToken)
	e.smtp = smtpfake.New(t, fakes.MSAddress, "never-used")
	e.smtp.Tokens = e.ms.ValidOutlookToken
	e.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		e.store = calstore.New(app)
		vis := visibility.New(app, e.store)
		e.reg = connectors.New(app, e.store, vis, connectors.Options{Transport: e.set.Transport(), Now: msNow})
		e.prov = msgraph.New(app, e.reg, msgraph.Options{
			PollEvery: func(int) time.Duration { return 20 * time.Millisecond },
			IMAP:      &connectors.MailEndpoint{Host: e.imap.Host, Port: e.imap.Port, Security: "none"},
			SMTP:      &connectors.MailEndpoint{Host: e.smtp.Host, Port: e.smtp.Port, Security: "none"},
			LAN:       true,
		})
		e.reg.Register(e.prov)
		e.store.RegisterComputed(calstore.RemoteKind, e.reg.Live())
		e.store.RegisterRemote(calstore.RemoteKind, e.reg.Live())
		e.store.SetNotifier(e.reg.WrapNotifier(nopNotifier{}))
		e.mail = mail.New(app, mail.Deps{Dial: mailsrc.Dialers{
			IMAP: func(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
				return imap.Open(ctx, a, imap.Options{TLSConfig: e.imap.TLSConfig})
			},
			SMTP: func(ctx context.Context, a mailsrc.Account) (mailsrc.Sender, error) {
				return smtp.Open(ctx, a, smtp.Options{TLSConfig: e.smtp.TLSConfig})
			},
		}})
		e.mail.SetTokenSource(e.reg)
		e.reg.SetMail(mailbridge.New(e.mail))
		mgr := jobs.New(app, 3)
		mgr.Now = msNow // one clock with the registry, so a queued check runs when the registry meant it to
		mgr.PollInterval = 20 * time.Millisecond
		connectors.RegisterJobs(mgr, e.reg)
		msgraph.RegisterJobs(mgr, e.prov)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			connectors.RegisterRoutes(se.Router, e.reg, func() string { return "https://home.example.org" })
			msgraph.RegisterRoutes(se.Router, e.prov)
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
	if err := e.reg.SetApp("microsoft", clientID, nil, ""); err != nil {
		t.Fatal(err)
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

// start begins a sign-in and returns the flow's id.
func (e *env) start(who, purpose string) string {
	e.t.Helper()
	rec := e.do("POST", "/api/connect/microsoft", who, purpose)
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("start = %d %s", rec.Code, rec.Body.String())
	}
	return str(e.json(rec)["id"])
}

func (e *env) flow(who, id string) map[string]any {
	e.t.Helper()
	rec := e.do("GET", "/api/connect/flows/"+id, who, "")
	if rec.Code != http.StatusOK {
		e.t.Fatalf("flow = %d %s", rec.Code, rec.Body.String())
	}
	return e.json(rec)
}

func (e *env) waitFlow(who, id, state string) map[string]any {
	e.t.Helper()
	var f map[string]any
	e.eventually(20*time.Second, "the flow to be "+state, func() bool { f = e.flow(who, id); return str(f["state"]) == state })
	return f
}

// signIn runs a whole sign-in and returns the connector's id.
func (e *env) signIn(who, purpose string) string {
	e.t.Helper()
	id := e.start(who, purpose)
	f := e.waitFlow(who, id, "done")
	return str(f["connector"])
}

func str(v any) string { s, _ := v.(string); return s }

// conn signs in to the fake the way the provider does, without the registry: a connection to call the provider on directly.
func (e *env) conn() *connectors.Conn {
	e.t.Helper()
	hc := &http.Client{Transport: e.set.Transport()}
	form := func(path string, v url.Values) map[string]any {
		resp, err := hc.Post("https://login.microsoftonline.com/common/oauth2/v2.0/"+path, "application/x-www-form-urlencoded", strings.NewReader(v.Encode()))
		if err != nil {
			e.t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out
	}
	dc := form("devicecode", url.Values{"client_id": {clientID}, "scope": {"offline_access User.Read"}})
	var tok map[string]any
	for i := 0; i < 10 && str(tok["access_token"]) == ""; i++ {
		tok = form("token", url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "client_id": {clientID}, "device_code": {str(dc["device_code"])}})
	}
	if str(tok["access_token"]) == "" {
		e.t.Fatalf("the fake never approved: %v", tok)
	}
	return &connectors.Conn{ID: "direct", User: e.people["mila"].Id, Provider: "microsoft", Account: fakes.MSAddress, HTTP: hc, Now: msNow,
		Tokens: &connectors.Tokens{Refresh: str(tok["refresh_token"]), Access: map[string]connectors.Access{"graph": {Token: str(tok["access_token"]), Expires: msNow().Add(time.Hour)}}}}
}

// msStart is when this test binary started; msNow runs from the fake's anchor at the real pace, so the connection's
// pull window holds the fake's events (laid out in November 2026) on any date the tests run.
var msStart = time.Now()

func msNow() time.Time { return fakes.MSAnchor().Add(time.Since(msStart)) }

func (e *env) record(table, id string) *core.Record {
	e.t.Helper()
	r, err := e.srv.App.FindRecordById(table, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

type nopNotifier struct{}

func (nopNotifier) Changed(string, int64, []string, []string) {}
func (nopNotifier) Rules(string, int64)                       {}

// collection returns the id of the connector's collection of a kind.
func (e *env) collection(connector, kind string) string {
	e.t.Helper()
	var id string
	e.eventually(10*time.Second, "the connector's "+kind+" collection", func() bool {
		_ = e.srv.App.DB().NewQuery("SELECT id FROM dav_collections WHERE connector = {:c} AND kind = {:k} LIMIT 1").Bind(map[string]any{"c": connector, "k": kind}).Row(&id)
		return id != ""
	})
	return id
}

// objects counts the live objects of a collection.
func (e *env) objects(collection string) int {
	var n int
	_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM dav_objects WHERE collection = {:c} AND deletedAt = ''").Bind(map[string]any{"c": collection}).Row(&n)
	return n
}

func sub(o map[string]any, k string) map[string]any { m, _ := o[k].(map[string]any); return m }

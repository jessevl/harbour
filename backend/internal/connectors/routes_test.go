// @file routes_test.go
// @description Tests of the HTTP endpoints against the provider double: list in full and short form, show, patch, check now (a queued job that collapses), move (202 then 409), disconnect with the revoke answer, history, the admin's apps (GUID and Google shapes, the server address, secrets never returned), flows, the buoy's source list, and 403 for kids and helpers.
// Used by: go test.
package connectors

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calstore"
	"harbour/internal/jobs"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

type renv struct {
	t      *testing.T
	srv    *testutil.Server
	reg    *Registry
	tp     *testProvider
	tok    map[string]string
	people map[string]*core.Record
	public string
}

func newRoutesEnv(t *testing.T, public string) *renv {
	t.Helper()
	r := &renv{t: t, tp: newTestProvider(), tok: map[string]string{}, people: map[string]*core.Record{}, public: public}
	r.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		store := calstore.New(app)
		vis := visibility.New(app, store)
		r.reg = New(app, store, vis, Options{})
		r.reg.Register(r.tp)
		store.RegisterComputed(calstore.RemoteKind, r.reg.Live())
		store.RegisterRemote(calstore.RemoteKind, r.reg.Live())
		jobs.New(app, 1)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			RegisterRoutes(se.Router, r.reg, func() string { return r.public })
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, r.srv.App)
	for name, p := range map[string]testutil.Person{
		"jelle": {Name: "Jelle", Email: "jelle@example.org", Admin: true},
		"mila":  {Name: "Mila", Email: "mila@example.org"},
		"nina":  {Name: "Nina", Email: "nina@example.org", Role: "kid"},
	} {
		r.people[name] = testutil.CreatePerson(t, r.srv.App, p)
		r.tok[name] = testutil.Token(t, r.people[name])
	}
	store := calstore.New(r.srv.App)
	_ = store.EnsureFamilySpace(ctx)
	for _, u := range r.people {
		_ = store.EnsurePersonCollections(ctx, u)
	}
	return r
}

func (r *renv) do(method, url, who, body string) *httptest.ResponseRecorder {
	return r.srv.Do(testutil.Request{Method: method, URL: url, Token: r.tok[who], Body: body})
}

func (r *renv) connect(owner string) *core.Record {
	r.t.Helper()
	rec, _, err := r.reg.Create(ctx, CreateSpec{User: r.people[owner].Id, Provider: "caldav", Account: owner + "@test", Label: "Test", Tokens: Tokens{Password: secret},
		Permissions: Permissions{Calendar: "write", Contacts: "write"}})
	if err != nil {
		r.t.Fatal(err)
	}
	r.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	if _, err := r.reg.Sync(ctx, rec.Id); err != nil {
		r.t.Fatal(err)
	}
	return rec
}

func body(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("not JSON (%d): %s", rec.Code, rec.Body)
	}
	return out
}

func TestConnectorEndpoints(t *testing.T) {
	r := newRoutesEnv(t, "")
	rec := r.connect("jelle")

	// The owner gets the full form, another adult the short one.
	list := r.do("GET", "/api/connectors", "jelle", "")
	var all []map[string]any
	if err := json.Unmarshal(list.Body.Bytes(), &all); err != nil || len(all) != 1 || all[0]["collections"] == nil {
		t.Fatalf("owner list = %d %s", list.Code, list.Body)
	}
	if strings.Contains(list.Body.String(), secret) || strings.Contains(list.Body.String(), `"tokens"`) {
		t.Error("the list leaks tokens")
	}
	all = nil
	_ = json.Unmarshal(r.do("GET", "/api/connectors", "mila", "").Body.Bytes(), &all)
	if len(all) != 1 || all[0]["collections"] != nil || all[0]["state"] != "ok" || all[0]["label"] != "Test" || all[0]["permissions"] == nil {
		t.Errorf("short form = %v", all)
	}
	if got := body(t, r.do("GET", "/api/connectors/"+rec.Id, "mila", "")); got["collections"] != nil || got["id"] != rec.Id {
		t.Errorf("show short = %v", got)
	}
	full := body(t, r.do("GET", "/api/connectors/"+rec.Id, "jelle", ""))
	if full["account"] != "jelle@test" || full["copyMode"] != "copy" || full["familyLevel"] != "titles" {
		t.Errorf("show = %v", full)
	}
	if got := r.do("GET", "/api/connectors/nope", "jelle", ""); got.Code != http.StatusNotFound {
		t.Errorf("unknown = %d", got.Code)
	}

	// Only the owner changes it; an admin may only disconnect.
	if got := r.do("PATCH", "/api/connectors/"+rec.Id, "mila", `{"label":"Mine"}`); got.Code != http.StatusForbidden {
		t.Errorf("another adult patching = %d", got.Code)
	}
	if got := r.do("PATCH", "/api/connectors/"+rec.Id, "jelle", `{"label":"Work mail","newEventsTo":"account","familyLevel":"busy"}`); got.Code != http.StatusOK {
		t.Fatalf("patch = %d %s", got.Code, got.Body)
	} else if b := body(t, got); b["label"] != "Work mail" || b["newEventsTo"] != "account" || b["familyLevel"] != "busy" {
		t.Errorf("patched = %v", b)
	}
	if got := r.do("PATCH", "/api/connectors/"+rec.Id, "jelle", `{"familyLevel":"nope"}`); got.Code != http.StatusBadRequest {
		t.Errorf("bad level = %d", got.Code)
	}

	// Check now queues a job and collapses into one already queued.
	for i := 0; i < 2; i++ {
		if got := r.do("POST", "/api/connectors/"+rec.Id+"/sync", "jelle", ""); got.Code != http.StatusAccepted {
			t.Fatalf("sync = %d %s", got.Code, got.Body)
		}
	}
	var n int
	_ = r.srv.App.DB().NewQuery("SELECT COUNT(*) FROM jobs WHERE type = 'connector-sync' AND target = {:c} AND state = 'pending'").Bind(map[string]any{"c": rec.Id}).Row(&n)
	if n != 1 {
		t.Errorf("%d pending checks, want 1", n)
	}
	if got := r.do("POST", "/api/connectors/"+rec.Id+"/sync", "mila", ""); got.Code != http.StatusForbidden {
		t.Errorf("sync by another adult = %d", got.Code)
	}

	// History.
	h := r.do("GET", "/api/connectors/"+rec.Id+"/history", "jelle", "")
	var hist []map[string]any
	if err := json.Unmarshal(h.Body.Bytes(), &hist); err != nil || len(hist) == 0 || hist[0]["result"] == nil {
		t.Errorf("history = %d %s", h.Code, h.Body)
	}
	if got := r.do("GET", "/api/connectors/"+rec.Id+"/history", "mila", ""); got.Code != http.StatusForbidden {
		t.Errorf("another adult's history = %d", got.Code)
	}

	// Move: 202 with a job, then 409 while it is queued.
	mv := r.do("POST", "/api/connectors/"+rec.Id+"/move", "jelle", `{"calendar":true}`)
	if mv.Code != http.StatusAccepted || body(t, mv)["job"] == "" {
		t.Fatalf("move = %d %s", mv.Code, mv.Body)
	}
	if got := r.do("POST", "/api/connectors/"+rec.Id+"/move", "jelle", `{"contacts":true}`); got.Code != http.StatusConflict {
		t.Errorf("second move = %d, want 409", got.Code)
	}
	if got := r.do("GET", "/api/connectors/"+rec.Id, "jelle", ""); body(t, got)["moving"] == nil {
		t.Error("moving is not shown")
	}
	if got := r.do("POST", "/api/connectors/"+rec.Id+"/move", "jelle", `{}`); got.Code == http.StatusAccepted {
		t.Error("a move of nothing was accepted")
	}
}

func TestDisconnectEndpoint(t *testing.T) {
	r := newRoutesEnv(t, "")
	rec := r.connect("mila")
	if got := r.do("DELETE", "/api/connectors/"+rec.Id, "nina", `{"keep":false}`); got.Code != http.StatusForbidden {
		t.Errorf("kid = %d", got.Code)
	}
	// An admin may disconnect another person's connector.
	got := r.do("DELETE", "/api/connectors/"+rec.Id, "jelle", `{"keep":true}`)
	if got.Code != http.StatusOK {
		t.Fatalf("disconnect = %d %s", got.Code, got.Body)
	}
	data, _ := body(t, got)["data"].(map[string]any)
	if data["revoke"] != "forget-only" {
		t.Errorf("data = %v", data)
	}
	if got := r.do("GET", "/api/connectors/"+rec.Id, "mila", ""); got.Code != http.StatusNotFound {
		t.Errorf("after disconnect = %d", got.Code)
	}
}

func TestAppsEndpoints(t *testing.T) {
	r := newRoutesEnv(t, "")
	get := body(t, r.do("GET", "/api/connectors/apps", "mila", ""))
	if get["returnUrl"] != "" || get["microsoft"].(map[string]any)["set"] != false {
		t.Errorf("empty apps = %v", get)
	}
	if got := r.do("PUT", "/api/connectors/apps", "mila", `{"microsoft":{"clientId":"0a1b2c3d-4e5f-6789-abcd-ef0123456789"}}`); got.Code != http.StatusForbidden {
		t.Errorf("a non-admin = %d", got.Code)
	}
	if got := r.do("PUT", "/api/connectors/apps", "jelle", `{"microsoft":{"clientId":"not-a-guid"}}`); got.Code != http.StatusBadRequest {
		t.Errorf("bad guid = %d", got.Code)
	}
	if got := r.do("PUT", "/api/connectors/apps", "jelle", `{"google":{"clientId":"1234.example.com"}}`); got.Code != http.StatusBadRequest {
		t.Errorf("bad google id = %d", got.Code)
	}
	// Google needs the server's address first.
	if got := r.do("PUT", "/api/connectors/apps", "jelle", `{"google":{"clientId":"1234.apps.googleusercontent.com","clientSecret":"GOCSPX-secret"}}`); got.Code != http.StatusConflict {
		t.Errorf("google without an address = %d", got.Code)
	}
	if got := r.do("PUT", "/api/connectors/apps", "jelle", `{"microsoft":{"clientId":"0a1b2c3d-4e5f-6789-abcd-ef0123456789"}}`); got.Code != http.StatusOK {
		t.Fatalf("microsoft = %d %s", got.Code, got.Body)
	}
	r.public = "https://home.example.org/"
	put := r.do("PUT", "/api/connectors/apps", "jelle", `{"google":{"clientId":"1234.apps.googleusercontent.com","clientSecret":"GOCSPX-secret"}}`)
	if put.Code != http.StatusOK {
		t.Fatalf("google = %d %s", put.Code, put.Body)
	}
	b := body(t, put)
	if b["returnUrl"] != "https://home.example.org/api/connect/google/return" || b["google"].(map[string]any)["set"] != true || b["microsoft"].(map[string]any)["set"] != true {
		t.Errorf("apps = %v", b)
	}
	if strings.Contains(put.Body.String(), "GOCSPX") {
		t.Error("the Google secret was returned")
	}
	var stored string
	_ = r.srv.App.DB().NewQuery("SELECT clientSecret FROM connector_apps WHERE provider = 'google'").Row(&stored)
	if stored == "" || strings.Contains(stored, "GOCSPX") {
		t.Errorf("stored secret = %q, want sealed", stored)
	}
	if s, err := r.reg.ClientSecret("google"); err != nil || s != "GOCSPX-secret" {
		t.Errorf("ClientSecret = %q, %v", s, err)
	}
	// A client ID alone keeps the stored secret; null removes the provider.
	r.do("PUT", "/api/connectors/apps", "jelle", `{"google":{"clientId":"5678.apps.googleusercontent.com"}}`)
	if s, _ := r.reg.ClientSecret("google"); s != "GOCSPX-secret" {
		t.Error("changing the client ID dropped the secret")
	}
	if got := body(t, r.do("PUT", "/api/connectors/apps", "jelle", `{"microsoft":null}`)); got["microsoft"].(map[string]any)["set"] != false {
		t.Errorf("after null = %v", got)
	}
}

func TestSourcesStatusAndFlows(t *testing.T) {
	r := newRoutesEnv(t, "")
	rec := r.connect("mila")
	// Mila's mail account follows her connector.
	col, _ := r.srv.App.FindCollectionByNameOrId("mail_accounts")
	acc := core.NewRecord(col)
	acc.Set("owner", r.people["mila"].Id)
	acc.Set("address", "mila@outlook.test")
	acc.Set("protocol", "imap")
	acc.Set("auth", "xoauth2")
	acc.Set("connector", rec.Id)
	acc.Set("state", "reconnect")
	if err := r.srv.App.Save(acc); err != nil {
		t.Fatal(err)
	}
	r.tp.revoked = true
	_, _ = r.reg.Sync(ctx, rec.Id)

	var out struct {
		Sources []Source `json:"sources"`
	}
	if err := json.Unmarshal(r.do("GET", "/api/sources/status", "mila", "").Body.Bytes(), &out); err != nil || len(out.Sources) != 2 {
		t.Fatalf("sources = %+v, %v", out, err)
	}
	conn, mail := out.Sources[0], out.Sources[1]
	if conn.Kind != "connector" || conn.State != "revoked" || conn.Words != "Test needs you to sign in again" || conn.Action == nil || *conn.Action != "reconnect" {
		t.Errorf("connector source = %+v", conn)
	}
	if mail.Kind != "mail" || mail.State != "reconnect" || mail.Words != "mila@outlook.test needs you to sign in again" {
		t.Errorf("mail source = %+v", mail)
	}
	// Somebody else's list is theirs: Jelle has none, a kid has none, a guest of the buoy gets an empty list not a 403.
	for _, who := range []string{"jelle", "nina"} {
		got := r.do("GET", "/api/sources/status", who, "")
		if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"sources":[]`) {
			t.Errorf("%s: %d %s", who, got.Code, got.Body)
		}
	}
	if got := r.srv.Do(testutil.Request{Method: "GET", URL: "/api/sources/status"}); got.Code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d", got.Code)
	}

	// A flow is its starter's alone.
	fc, _ := r.srv.App.FindCollectionByNameOrId("connect_flows")
	f := core.NewRecord(fc)
	f.Set("user", r.people["mila"].Id)
	f.Set("provider", "microsoft")
	f.Set("state", "pending")
	f.Set("userCode", "HK4P-7QM2")
	f.Set("verificationUri", "https://microsoft.com/devicelogin")
	if err := r.srv.App.Save(f); err != nil {
		t.Fatal(err)
	}
	if got := body(t, r.do("GET", "/api/connect/flows/"+f.Id, "mila", "")); got["userCode"] != "HK4P-7QM2" || got["state"] != "pending" || got["connector"] != nil {
		t.Errorf("flow = %v", got)
	}
	if got := r.do("GET", "/api/connect/flows/"+f.Id, "jelle", ""); got.Code != http.StatusNotFound {
		t.Errorf("another person's flow = %d", got.Code)
	}
	if got := r.do("DELETE", "/api/connect/flows/"+f.Id, "mila", ""); got.Code != http.StatusNoContent {
		t.Errorf("stop = %d", got.Code)
	}
	if got := body(t, r.do("GET", "/api/connect/flows/"+f.Id, "mila", "")); got["state"] != "failed" {
		t.Errorf("stopped flow = %v", got)
	}
}

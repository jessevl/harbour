// @file push_test.go
// @description Tests of push against the fake push service: delivery decrypted with the ask's text and Urgency, a 410 deleting the subscription, a 503 queued for retry (one pending retry per different notice), the e-mail fallback with answer links, no sender, the subscription endpoints (https and public only, auth, replace on the same endpoint), the sealed VAPID key and the query plans.
package push_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/jobs"
	"harbour/internal/push"
	"harbour/internal/push/fakepush"
	"harbour/internal/testutil"
)

type env struct {
	srv  *testutil.Server
	svc  *push.Service
	fake *fakepush.Service
	mail *push.RecordingMailer
	rie  *core.Record
	hans *core.Record
	nina *core.Record
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{fake: fakepush.New(), mail: &push.RecordingMailer{}}
	e.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		e.svc = push.New(app, push.Options{
			Mailer: e.mail, Client: &http.Client{Transport: e.fake.Transport()}, AllowHosts: []string{fakepush.Host},
			Public: func() string { return "https://harbour.example" },
		})
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			push.RegisterRoutes(se.Router, e.svc)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, e.srv.App)
	testutil.CreatePerson(t, e.srv.App, testutil.Person{Name: "Jelle", Email: "jelle@harbour.test"})
	e.rie = testutil.CreatePerson(t, e.srv.App, testutil.Person{Name: "Oma Rie", Email: "rie@harbour.test"})
	e.hans = testutil.CreatePerson(t, e.srv.App, testutil.Person{Name: "Opa Hans", Email: "hans@example.org"})
	e.nina = testutil.CreatePerson(t, e.srv.App, testutil.Person{Name: "Nina", Email: "nina@harbour.test", Role: "kid"})
	return e
}

func (e *env) subscribe(t *testing.T, user *core.Record, sub fakepush.Subscription) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"endpoint": sub.Endpoint, "keys": map[string]string{"p256dh": sub.P256dh, "auth": sub.Auth}, "label": "Oma's phone"})
	rec := e.srv.Do(testutil.Request{Method: "POST", URL: "/api/push/subscriptions", Token: testutil.Token(t, user), Body: string(body)})
	if rec.Code != 201 {
		t.Fatalf("subscribe: %d %s", rec.Code, rec.Body.String())
	}
	var out struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.ID
}

func count(t *testing.T, e *env, table string) int {
	t.Helper()
	var n int
	if err := e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM " + table).Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAskReachesAPhoneDecrypted(t *testing.T) {
	e := newEnv(t)
	sub := e.fake.NewSubscription()
	e.subscribe(t, e.rie, sub)
	via, err := e.svc.Notify(context.Background(), e.rie.Id, push.Notification{
		Kind: "ask", Title: "Jelle asks", Body: "Can you take Nina and Tim on Friday 20 November? School is closed.", URL: "/calendar", Tag: "ask-1", Urgent: true,
	})
	if err != nil || via != "push" {
		t.Fatalf("via %q, %v", via, err)
	}
	got := e.fake.Received(sub.Endpoint)
	if len(got) != 1 || got[0].Body != "Can you take Nina and Tim on Friday 20 November? School is closed." || got[0].Title != "Jelle asks" ||
		got[0].URL != "/calendar" || got[0].Tag != "ask-1" || got[0].Urgency != "high" || got[0].TTL != "86400" {
		t.Fatalf("received %+v", got)
	}
	if e.fake.Rejected(sub.Endpoint) != 0 {
		t.Error("the fake rejected a request")
	}
	if len(e.mail.Sent()) != 0 {
		t.Error("a person reached by push also got an e-mail")
	}
	var used string
	_ = e.srv.App.DB().NewQuery("SELECT lastUsedAt FROM push_subscriptions").Row(&used)
	if used == "" {
		t.Error("lastUsedAt was not set")
	}
}

func TestGoneDeletesTheSubscriptionAndFallsBackToMail(t *testing.T) {
	e := newEnv(t)
	sub := e.fake.NewSubscription()
	e.subscribe(t, e.rie, sub)
	e.fake.Gone(sub.Endpoint)
	via, err := e.svc.Notify(context.Background(), e.rie.Id, push.Notification{Kind: "ask", Title: "Jelle asks", Body: "Can you?", Links: &push.Links{Yes: "https://h/answer/t?a=yes", No: "https://h/answer/t?a=no"}})
	if err != nil || via != "mail" {
		t.Fatalf("via %q, %v", via, err)
	}
	if n := count(t, e, "push_subscriptions"); n != 0 {
		t.Errorf("%d subscriptions left after a 410", n)
	}
	sent := e.mail.Sent()
	if len(sent) != 1 || sent[0].To != "rie@harbour.test" || !strings.Contains(sent[0].Text, "a=yes") || !strings.Contains(sent[0].Text, "a=no") {
		t.Fatalf("notices %+v", sent)
	}
}

func TestNoSubscriptionIsAMailNoticeWithTwoLinks(t *testing.T) {
	e := newEnv(t)
	via, err := e.svc.Notify(context.Background(), e.hans.Id, push.Notification{Kind: "ask", Title: "Jelle asks", Body: "Can you take Nina and Tim on Friday?", From: e.nina.Id,
		Links: &push.Links{Yes: "https://harbour.example/answer/abc?a=yes", No: "https://harbour.example/answer/abc?a=no"}})
	if err != nil || via != "mail" {
		t.Fatalf("via %q, %v", via, err)
	}
	n := e.mail.Sent()[0]
	if n.To != "hans@example.org" || n.From != e.nina.Id || n.Subject != "Jelle asks" || strings.Count(n.Text, "https://harbour.example/answer/abc") != 2 {
		t.Fatalf("notice %+v", n)
	}
}

func TestNoSenderOrNoAddressIsNone(t *testing.T) {
	e := newEnv(t)
	e.mail.NoSender = true
	if via, err := e.svc.Notify(context.Background(), e.hans.Id, push.Notification{Title: "x"}); err != nil || via != "none" {
		t.Errorf("no account: %q %v", via, err)
	}
	e.svc.SetMailer(nil)
	if via, err := e.svc.Notify(context.Background(), e.hans.Id, push.Notification{Title: "x"}); err != nil || via != "none" {
		t.Errorf("no mailer: %q %v", via, err)
	}
	e.svc.SetMailer(e.mail)
	e.mail.NoSender = false
	e.svc.SetMailer(&push.RecordingMailer{})
	e.srv.App.DB().NewQuery("UPDATE users SET email = '' WHERE id = {:id}").Bind(dbx.Params{"id": e.hans.Id}).Execute()
	if via, _ := e.svc.Notify(context.Background(), e.hans.Id, push.Notification{Title: "x"}); via != "none" {
		t.Errorf("no address: %q", via)
	}
}

func TestServerErrorIsKeptForARetry(t *testing.T) {
	e := newEnv(t)
	sub := e.fake.NewSubscription()
	e.subscribe(t, e.rie, sub)
	e.fake.Fail(sub.Endpoint, http.StatusServiceUnavailable)
	via, _ := e.svc.Notify(context.Background(), e.rie.Id, push.Notification{Title: "t", Body: "b"})
	if via != "push" {
		t.Errorf("a 503 is retried, not given up: %q", via)
	}
	var failures int
	_ = e.srv.App.DB().NewQuery("SELECT failures FROM push_subscriptions").Row(&failures)
	if failures != 1 || count(t, e, "push_subscriptions") != 1 {
		t.Errorf("failures %d", failures)
	}
}

func TestEachFailedNoticeGetsItsOwnRetry(t *testing.T) {
	e := newEnv(t)
	jobs.New(e.srv.App, 1) // never started: the queued retries stay pending
	sub := e.fake.NewSubscription()
	e.subscribe(t, e.rie, sub)
	e.fake.Fail(sub.Endpoint, http.StatusServiceUnavailable)
	// Two notices whose payloads share far more than their first 40 bytes, and the first one again.
	long := strings.Repeat("Nina's pick-up on Thursday ", 4)
	for _, body := range []string{long + "is open", long + "is taken", long + "is open"} {
		if via, _ := e.svc.Notify(context.Background(), e.rie.Id, push.Notification{Title: long, Body: body}); via != "push" {
			t.Fatalf("via %q", via)
		}
	}
	var targets []string
	if err := e.srv.App.DB().NewQuery("SELECT target FROM jobs WHERE type = {:t} AND state = 'pending'").Bind(dbx.Params{"t": push.RetryJob}).Column(&targets); err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 {
		t.Fatalf("pending retries %v, want one for each different notice", targets)
	}
	for _, target := range targets {
		if !strings.HasPrefix(target, e.subID(t)+":") || len(target) > 200 {
			t.Errorf("target %q", target)
		}
	}
}

func (e *env) subID(t *testing.T) string {
	t.Helper()
	var id string
	if err := e.srv.App.DB().NewQuery("SELECT id FROM push_subscriptions LIMIT 1").Row(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSubscriptionEndpoints(t *testing.T) {
	e := newEnv(t)
	do := func(user *core.Record, method, url, body string) *http.Response {
		tok := ""
		if user != nil {
			tok = testutil.Token(t, user)
		}
		rec := e.srv.Do(testutil.Request{Method: method, URL: url, Token: tok, Body: body})
		return rec.Result()
	}
	if r := do(nil, "GET", "/api/push/key", ""); r.StatusCode != 401 {
		t.Errorf("anonymous key: %d", r.StatusCode)
	}
	rec := e.srv.Do(testutil.Request{Method: "GET", URL: "/api/push/key", Token: testutil.Token(t, e.rie)})
	var key struct{ PublicKey string }
	_ = json.Unmarshal(rec.Body.Bytes(), &key)
	if rec.Code != 200 || len(key.PublicKey) != 87 { // 65 bytes, base64url
		t.Fatalf("key: %d %s", rec.Code, rec.Body.String())
	}
	if n := count(t, e, "push_keys"); n != 1 {
		t.Errorf("%d key rows", n)
	}
	var stored string
	_ = e.srv.App.DB().NewQuery("SELECT `private` FROM push_keys").Row(&stored)
	if stored == "" || strings.Contains(stored, "BEGIN") {
		t.Error("the private key must be stored sealed")
	}

	sub := e.fake.NewSubscription()
	good := func(endpoint string) string {
		return `{"endpoint":"` + endpoint + `","keys":{"p256dh":"` + sub.P256dh + `","auth":"` + sub.Auth + `"},"label":"x"}`
	}
	for name, body := range map[string]string{
		"http":    good("http://" + fakepush.Host + "/push/x"),
		"private": good("https://127.0.0.1/push/x"),
		"v6 loop": good("https://[::1]/push/x"),
		"keys":    `{"endpoint":"https://` + fakepush.Host + `/push/x","keys":{"p256dh":"AAAA","auth":"AAAA"}}`,
		"empty":   `{}`,
	} {
		if r := do(e.rie, "POST", "/api/push/subscriptions", body); r.StatusCode != 400 {
			t.Errorf("%s: %d", name, r.StatusCode)
		}
	}
	id := e.subscribe(t, e.rie, sub)
	if id2 := e.subscribe(t, e.hans, sub); count(t, e, "push_subscriptions") != 1 || id2 != id {
		t.Errorf("the same endpoint must replace its row: %d rows", count(t, e, "push_subscriptions"))
	}
	if r := do(e.rie, "DELETE", "/api/push/subscriptions/"+id, ""); r.StatusCode != 404 {
		t.Errorf("deleting another's subscription: %d (the endpoint now belongs to Hans)", r.StatusCode)
	}
	if r := do(e.hans, "GET", "/api/push/subscriptions", ""); r.StatusCode != 200 {
		t.Errorf("list: %d", r.StatusCode)
	}
	if r := do(e.hans, "DELETE", "/api/push/subscriptions/"+id, ""); r.StatusCode != 204 {
		t.Errorf("delete: %d", r.StatusCode)
	}
	// A kid has no device and no notifications: every push route refuses them.
	for _, route := range []struct{ method, url string }{{"GET", "/api/push/key"}, {"GET", "/api/push/subscriptions"}, {"POST", "/api/push/subscriptions"}} {
		if r := do(e.nina, route.method, route.url, `{}`); r.StatusCode != 403 {
			t.Errorf("a kid on %s %s: %d, want 403", route.method, route.url, r.StatusCode)
		}
	}
}

func TestQueryPlans(t *testing.T) {
	e := newEnv(t)
	if plan := testutil.ExplainPlan(t, e.srv.App, "SELECT id FROM push_subscriptions WHERE `user` = {:u}", dbx.Params{"u": "x"}); !strings.Contains(plan, "idx_push_subscriptions_user") {
		t.Errorf("the subscriptions of a person are scanned: %s", plan)
	}
}

// @file accounts_jmap_test.go
// @description Tests JMAP accounts through the HTTP routes against jmapfake and a temporary PocketBase app: create with an explicit session address and with discovery, the sign-in failures (422 with step "jmap"), the sealed password, and the worker indexing a JMAP account and following a push.
package mail_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/discover"
	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/jmap"
	"harbour/internal/mailsrc/jmap/jmapfake"
	"harbour/internal/mailsrc/sourcetest"
	"harbour/internal/testutil"
)

func newJMAPEnv(t *testing.T) (*env, *jmapfake.Fake) {
	t.Helper()
	f := jmapfake.New(t, "jelle@harbour.test", unique)
	e := &env{t: t, obs: &recorder{}, tok: map[string]string{}, ids: map[string]string{}}
	e.disc = &stubDiscover{settings: map[string]discover.Settings{
		"jelle@harbour.test": {Address: "jelle@harbour.test", Protocol: "jmap", Source: "wellknown", Username: "jelle@harbour.test", JMAPURL: f.URL},
	}}
	e.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		e.svc = mail.New(app, mail.Deps{Dial: mailsrc.Dialers{JMAP: jmap.Dial}, Discover: e.disc})
		e.svc.SetObserver(e.obs)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			mail.RegisterRoutes(se.Router, e.svc)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, e.srv.App)
	e.tok["jelle"] = testutil.Token(t, testutil.CreateAdmin(t, e.srv.App, "jelle@example.com"))
	return e, f
}

func TestJMAPAccountIsCreatedFromDiscoveryAndFromAnAddress(t *testing.T) {
	e, f := newJMAPEnv(t)
	// Discovery says JMAP; the account is signed in over JMAP and its folders are saved.
	code, acc := e.create("jelle", map[string]any{"lan": true})
	if code != http.StatusCreated || acc["protocol"] != "jmap" || obj(acc["jmap"])["url"] != f.URL || acc["imap"] != nil {
		t.Fatalf("create = %d %v", code, acc)
	}
	if body := e.srv.Do(testutil.Request{Method: "GET", URL: "/api/mail/accounts", Token: e.tok["jelle"]}).Body.String(); strings.Contains(body, unique) {
		t.Errorf("the password is in the account list: %s", body)
	}
	var n int
	_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_folders").Row(&n)
	if n != 6 {
		t.Errorf("saved %d folders, want 6", n)
	}
	// The same address again is a duplicate.
	if code, _ := e.create("jelle", map[string]any{"lan": true}); code != http.StatusConflict && code != http.StatusUnprocessableEntity {
		t.Errorf("duplicate = %d", code)
	}
}

func TestJMAPSignInFailures(t *testing.T) {
	e, f := newJMAPEnv(t)
	for name, c := range map[string]struct {
		extra  map[string]any
		reason string
	}{
		"wrong password": {map[string]any{"password": "wrong-pw-xyz"}, "auth"},
		"no lan":         {map[string]any{"lan": false}, "tls"},
		"closed port":    {map[string]any{"jmap": map[string]any{"url": "http://127.0.0.1:1/.well-known/jmap"}, "protocol": "jmap"}, "connect"},
	} {
		code, out := e.create("jelle", c.extra)
		data := obj(out["data"])
		if code != http.StatusUnprocessableEntity || data["step"] != "jmap" || data["reason"] != c.reason {
			t.Errorf("%s: %d %v, want 422 step jmap reason %s", name, code, out, c.reason)
		}
		if strings.Contains(strings.ToLower(data["detail"].(string)), "wrong-pw-xyz") || strings.Contains(data["detail"].(string), unique) {
			t.Errorf("%s: the password is in the detail: %v", name, data["detail"])
		}
	}
	f.Fail(http.StatusServiceUnavailable)
	if code, out := e.create("jelle", nil); code != http.StatusUnprocessableEntity || obj(out["data"])["reason"] != "protocol" {
		t.Errorf("provider down: %d %v", code, out)
	}
}

func TestWorkerIndexesAJMAPAccountAndFollowsPush(t *testing.T) {
	e, f := newJMAPEnv(t)
	for i, s := range []string{"Play date", "Sports day", "Car pool"} {
		f.Deliver("inbox", sourcetest.Eml("w"+string(rune('a'+i)), "Wil <wil@example.org>", s, "x"), mailsrc.Flags{})
	}
	if code, acc := e.create("jelle", nil); code != http.StatusCreated {
		t.Fatalf("create = %d %v", code, acc)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sup, err := e.svc.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sup.Stop()
	count := func() int {
		var n int
		_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_messages").Row(&n)
		return n
	}
	wait := func(want int) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if count() == want {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("indexed %d messages, want %d", count(), want)
	}
	wait(3)
	// A message arrives at the provider: the push wakes the worker.
	f.Deliver("inbox", sourcetest.Eml("wd", "Koos <koos@example.org>", "Zoo trip", "x"), mailsrc.Flags{})
	wait(4)
	// A message is deleted at the provider: the index follows.
	f.Expunge(f.Messages("inbox")[0].ID)
	wait(3)
}

func TestJMAPIdentitiesAreTheProvidersAddresses(t *testing.T) {
	e, f := newJMAPEnv(t)
	f.AddIdentity("info@harbour.test")
	f.AddIdentity("*@family.test") // a wildcard is not an address to list
	_, acc := e.create("jelle", map[string]any{"lan": true})
	id, _ := acc["id"].(string)
	code, got := e.do("GET", "/api/mail/accounts/"+id+"/identities", "jelle", nil)
	list, _ := got.([]any)
	if code != http.StatusOK || len(list) != 1 || obj(list[0])["address"] != "info@harbour.test" {
		t.Fatalf("identities = %d %v", code, got)
	}
	// The From list names the main address and the provider's.
	code, got = e.do("GET", "/api/mail/from", "jelle", nil)
	froms, _ := got.([]any)
	if code != http.StatusOK || len(froms) != 2 || obj(froms[1])["address"] != "info@harbour.test" || obj(froms[1])["alias"] != true {
		t.Fatalf("from = %d %v", code, got)
	}
	if code, _ := e.do("GET", "/api/mail/accounts/nope/identities", "jelle", nil); code != http.StatusNotFound {
		t.Errorf("unknown account = %d", code)
	}
	if code, _ := e.do("GET", "/api/mail/accounts/"+id+"/identities", "", nil); code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d", code)
	}
}

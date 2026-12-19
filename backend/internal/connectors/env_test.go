// @file env_test.go
// @description Shared helpers of the framework tests: a temporary app with a household, a registry over the provider double with a fake clock, and builders for events and cards.
// Used by: the other tests of this package.
package connectors

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calstore"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type env struct {
	t        *testing.T
	app      *tests.TestApp
	store    *calstore.Store
	vis      *visibility.Service
	reg      *Registry
	tp       *testProvider
	clock    *clock
	jelle    *core.Record
	mila     *core.Record
	progress []int
}

var ctx = context.Background()

func newEnv(t *testing.T) *env {
	t.Helper()
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	e := &env{t: t, app: app, tp: newTestProvider(), clock: &clock{t: time.Date(2026, 11, 9, 9, 0, 0, 0, time.UTC)}}
	e.jelle = testutil.CreateAdmin(t, app, "jelle@example.com")
	e.mila = testutil.CreateAdult(t, app, "mila@example.com")
	e.store = calstore.New(app)
	e.vis = visibility.New(app, e.store)
	if err := e.store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*core.Record{e.jelle, e.mila} {
		if err := e.store.EnsurePersonCollections(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	e.reg = New(app, e.store, e.vis, Options{Now: e.clock.Now, OnProgress: func(_ string, done, _ int) { e.progress = append(e.progress, done) }})
	e.reg.Register(e.tp)
	e.store.RegisterComputed(calstore.RemoteKind, e.reg.Live())
	e.store.RegisterRemote(calstore.RemoteKind, e.reg.Live())
	return e
}

const secret = "app-pass-SECRET-4711"

// connect makes a connector of the double and runs its first check.
func (e *env) connect(mode string, cal, contacts string) *core.Record {
	e.t.Helper()
	rec, _, err := e.reg.Create(ctx, CreateSpec{User: e.jelle.Id, Provider: "caldav", Account: "jelle@test", Label: "Test", Tokens: Tokens{Password: secret},
		Permissions: Permissions{Calendar: cal, Contacts: contacts}, CopyMode: mode})
	if err != nil {
		e.t.Fatal(err)
	}
	return rec
}

func (e *env) sync(id string) (Stats, error) {
	e.t.Helper()
	e.clock.Advance(time.Minute)
	return e.reg.Sync(ctx, id)
}

func (e *env) mustSync(id string) Stats {
	e.t.Helper()
	st, err := e.sync(id)
	if err != nil {
		e.t.Fatalf("sync: %v", err)
	}
	return st
}

// coll finds the collection of the connector by remote id.
func (e *env) coll(connector, remote string) *calstore.Collection {
	e.t.Helper()
	cs, err := e.reg.collections(connector)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, c := range cs {
		if c.Remote == remote {
			out, err := e.store.Collection(ctx, c.ID)
			if err != nil {
				e.t.Fatal(err)
			}
			return out
		}
	}
	e.t.Fatalf("no collection %s of %s", remote, connector)
	return nil
}

func (e *env) record(id string) *core.Record {
	e.t.Helper()
	rec, err := e.reg.load(id)
	if err != nil {
		e.t.Fatal(err)
	}
	return rec
}

func evt(uid, summary string) []byte {
	return []byte(strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//test//EN", "BEGIN:VEVENT", "UID:" + uid, "DTSTAMP:20261101T080000Z",
		"DTSTART:20261117T100000Z", "DTEND:20261117T110000Z", "SUMMARY:" + summary, "END:VEVENT", "END:VCALENDAR", ""}, "\r\n"))
}

func card(uid, name string) []byte {
	return []byte(strings.Join([]string{"BEGIN:VCARD", "VERSION:4.0", "UID:" + uid, "FN:" + name, "EMAIL:" + strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@example.com", "END:VCARD", ""}, "\r\n"))
}

func (e *env) text(collection, href string) string {
	e.t.Helper()
	o, err := e.store.Object(ctx, collection, href)
	if err != nil {
		e.t.Fatalf("object %s: %v", href, err)
	}
	return string(o.Data)
}

func uidOf(i int) string { return fmt.Sprintf("uid-%03d@test", i) }

func viewerOf(rec *core.Record) visibility.Viewer { return visibility.ViewerOf(rec) }

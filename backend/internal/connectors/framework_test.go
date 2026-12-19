// @file framework_test.go
// @description Copy-mode tests against the provider double: the first pull and the listing of collections, a push, a conflict (the provider wins and the history says so), a 412 on push, an expired cursor, the carry-over of X-HARBOUR-FOR across a remote change, deletions both ways, read permission, and states and words after failures.
// Used by: go test.
package connectors

import (
	"errors"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/props"
)

func TestFirstSyncListsCollectionsAndPullsBothKinds(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	e.tp.set("cal1", "r2", evt("u2@test", "Piano"))
	e.tp.set("book1", "c1", card("c1@test", "Anna Bakker"))
	rec := e.connect("copy", "write", "write")
	st := e.mustSync(rec.Id)
	if st.Added != 3 {
		t.Fatalf("added = %d, want 3", st.Added)
	}
	v, err := e.reg.Full(ctx, e.record(rec.Id))
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Collections) != 3 {
		t.Fatalf("collections = %+v", v.Collections)
	}
	selected := 0
	for _, c := range v.Collections {
		if c.Selected {
			selected++
		}
		if c.RemoteName == "Birthdays" && c.Selected {
			t.Error("a new remote calendar must be listed unselected")
		}
	}
	if selected != 2 || v.State != "ok" || v.StateWords != "" {
		t.Errorf("selected = %d, state = %s %q", selected, v.State, v.StateWords)
	}
	cal := e.coll(rec.Id, "cal1")
	if cal.Owner != e.jelle.Id || cal.Source != "caldav" || cal.Connector != rec.Id {
		t.Errorf("collection = %+v", cal)
	}
	if o, err := e.store.ObjectByUID(ctx, cal.ID, "u1@test"); err != nil || o.Href != "r1.ics" {
		t.Errorf("href = %v, %v", o, err)
	}
	// An unchanged second check writes nothing.
	before := e.coll(rec.Id, "cal1").Modseq
	if st := e.mustSync(rec.Id); st.Any() {
		t.Errorf("second check changed %+v", st)
	}
	if e.coll(rec.Id, "cal1").Modseq != before {
		t.Error("the modseq moved on an unchanged check")
	}
}

func TestPushCreateUpdateDelete(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")

	if _, err := e.store.Put(ctx, cal.ID, "mine.ics", evt("mine@test", "Birthday party"), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
		t.Fatal(err)
	}
	e.mustSync(rec.Id)
	w := e.tp.writeLog()
	if len(w) != 1 || w[0].Kind != "create" {
		t.Fatalf("writes = %+v", w)
	}
	e.mustSync(rec.Id)
	if len(e.tp.writeLog()) != 1 {
		t.Error("a second check pushed again")
	}

	if _, err := e.store.Put(ctx, cal.ID, "mine.ics", evt("mine@test", "Birthday party at six"), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	e.mustSync(rec.Id)
	w = e.tp.writeLog()
	if len(w) != 2 || w[1].Kind != "update" || w[1].RemoteID != w[0].RemoteID {
		t.Fatalf("writes = %+v", w)
	}
	if got := string(e.tp.get("cal1", w[0].RemoteID).data); !strings.Contains(got, "at six") {
		t.Error("the update did not reach the provider")
	}

	if err := e.store.Delete(ctx, cal.ID, "mine.ics", ""); err != nil {
		t.Fatal(err)
	}
	e.mustSync(rec.Id)
	w = e.tp.writeLog()
	if len(w) != 3 || w[2].Kind != "delete" {
		t.Fatalf("writes = %+v", w)
	}
	if !e.tp.get("cal1", w[0].RemoteID).deleted {
		t.Error("the provider still has the object")
	}
}

func TestRemoteEditAndDeleteArrive(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist moved"))
	if st := e.mustSync(rec.Id); st.Changed != 1 {
		t.Fatalf("stats = %+v", st)
	}
	if !strings.Contains(e.text(cal.ID, "r1.ics"), "Dentist moved") {
		t.Error("the remote edit did not arrive")
	}
	e.tp.remove("cal1", "r1")
	if st := e.mustSync(rec.Id); st.Removed != 1 {
		t.Fatalf("stats = %+v", st)
	}
	if _, err := e.store.Object(ctx, cal.ID, "r1.ics"); !errors.Is(err, calstore.ErrNotFound) {
		t.Errorf("the object is still there: %v", err)
	}
}

func TestConflictProviderWins(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")

	// Changed here, and at the provider before the next check.
	if _, err := e.store.Put(ctx, cal.ID, "r1.ics", evt("u1@test", "Dentist (my edit)"), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist (their edit)"))
	st := e.mustSync(rec.Id)
	if got := e.text(cal.ID, "r1.ics"); !strings.Contains(got, "their edit") || strings.Contains(got, "my edit") {
		t.Errorf("provider did not win:\n%s", got)
	}
	if !strings.Contains(st.Note, "Test's version kept") {
		t.Errorf("note = %q", st.Note)
	}
	h, err := e.reg.History(rec.Id)
	if err != nil || len(h) == 0 || !strings.Contains(h[0].Note, "Changed at Test and here") {
		t.Errorf("history = %+v, %v", h, err)
	}
	// The losing edit is not pushed afterwards.
	if len(e.tp.writeLog()) != 0 {
		t.Errorf("writes = %+v", e.tp.writeLog())
	}
}

func TestPushPrecondition412IsNotRetried(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	if _, err := e.store.Put(ctx, cal.ID, "r1.ics", evt("u1@test", "Dentist at nine"), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	e.tp.fail412 = true
	st := e.mustSync(rec.Id)
	if !strings.Contains(st.Note, "changed while Harbour was sending") {
		t.Errorf("note = %q", st.Note)
	}
	if len(e.tp.writeLog()) != 0 {
		t.Fatal("a refused push was written")
	}
	// Not retried: the next check sends nothing, even though the object is still different here.
	e.mustSync(rec.Id)
	if len(e.tp.writeLog()) != 0 {
		t.Error("the refused push was retried")
	}
	if rec := e.record(rec.Id); rec.GetString("state") != "ok" {
		t.Errorf("state = %s", rec.GetString("state"))
	}
}

func TestExpiredCursorListsInFull(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	full := e.tp.fullPulls
	e.tp.set("cal1", "r2", evt("u2@test", "Piano"))
	e.tp.remove("cal1", "r1")
	e.tp.expireCursor = true
	e.mustSync(rec.Id)
	if e.tp.fullPulls <= full {
		t.Error("no full listing after the cursor expired")
	}
	cal := e.coll(rec.Id, "cal1")
	if _, err := e.store.Object(ctx, cal.ID, "r2.ics"); err != nil {
		t.Errorf("the new object is missing: %v", err)
	}
	if _, err := e.store.Object(ctx, cal.ID, "r1.ics"); !errors.Is(err, calstore.ErrNotFound) {
		t.Errorf("the object gone at the provider is still here: %v", err)
	}
}

func TestHarbourPropertiesCarryOverARemoteChange(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	mine := strings.Replace(e.text(cal.ID, "r1.ics"), "SUMMARY:Dentist", "SUMMARY:Dentist\r\n"+props.PropFor+":"+e.mila.Id, 1)
	if _, err := e.store.Put(ctx, cal.ID, "r1.ics", []byte(mine), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	e.mustSync(rec.Id) // pushed; the provider keeps only what it knows
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist moved"))
	e.mustSync(rec.Id)
	got := e.text(cal.ID, "r1.ics")
	if !strings.Contains(got, "Dentist moved") || !strings.Contains(got, props.PropFor+":"+e.mila.Id) {
		t.Errorf("X-HARBOUR-FOR did not survive:\n%s", got)
	}
}

func TestReadPermissionPullsOnly(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "read", "none")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	if _, err := e.store.Put(ctx, cal.ID, "mine.ics", evt("mine@test", "Mine"), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	e.mustSync(rec.Id)
	if len(e.tp.writeLog()) != 0 {
		t.Errorf("a read-only connector wrote: %+v", e.tp.writeLog())
	}
	if e.vis.CanWrite(ctx, viewerOf(e.jelle), cal) {
		t.Error("visibility lets the owner write a read-only connected calendar")
	}
	for _, c := range []string{"book1"} {
		if _, err := e.reg.collections(rec.Id); err != nil {
			t.Fatal(err)
		}
		cs, _ := e.reg.collections(rec.Id)
		for _, x := range cs {
			if x.Remote == c {
				t.Error("contacts none still made a book")
			}
		}
	}
}

func TestStatesAndWords(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)

	e.tp.down = true
	for i := 1; i <= 2; i++ {
		if _, err := e.sync(rec.Id); !errors.Is(err, ErrUnreachable) {
			t.Fatalf("sync %d: %v", i, err)
		}
		if got := e.record(rec.Id).GetString("state"); got != "ok" {
			t.Fatalf("state after %d failures = %s, want ok", i, got)
		}
	}
	if _, err := e.sync(rec.Id); !errors.Is(err, ErrUnreachable) {
		t.Fatal(err)
	}
	r := e.record(rec.Id)
	if r.GetString("state") != "failing" || r.GetString("stateWords") != "Test not reachable" {
		t.Errorf("after three failures: %s %q", r.GetString("state"), r.GetString("stateWords"))
	}
	e.tp.down = false
	e.mustSync(rec.Id)
	r = e.record(rec.Id)
	if r.GetString("state") != "ok" || r.GetString("stateWords") != "" || r.GetInt("failCount") != 0 {
		t.Errorf("after recovery: %s %q %d", r.GetString("state"), r.GetString("stateWords"), r.GetInt("failCount"))
	}

	e.tp.revoked = true
	if _, err := e.sync(rec.Id); !errors.Is(err, ErrRevoked) {
		t.Fatal(err)
	}
	r = e.record(rec.Id)
	if r.GetString("state") != "revoked" || r.GetString("stateWords") != "Test needs you to sign in again" {
		t.Errorf("after a revoke: %s %q", r.GetString("state"), r.GetString("stateWords"))
	}
	// A revoked connector stops until it is reconnected.
	e.tp.revoked = false
	if _, err := e.sync(rec.Id); !errors.Is(err, ErrRevoked) {
		t.Errorf("a revoked connector checked: %v", err)
	}
	srcs, err := e.reg.Sources(ctx, e.jelle)
	if err != nil || len(srcs) != 1 || srcs[0].Action == nil || *srcs[0].Action != "reconnect" || srcs[0].Words == "" {
		t.Errorf("sources = %+v, %v", srcs, err)
	}
	// Signing in again to the same account reuses the connector and sets it right.
	again, reused, err := e.reg.Create(ctx, CreateSpec{User: e.jelle.Id, Provider: "caldav", Account: "jelle@test", Tokens: Tokens{Password: "new"}})
	if err != nil || !reused || again.Id != rec.Id {
		t.Fatalf("reconnect = %v, %v, %v", again, reused, err)
	}
	if got := e.record(rec.Id); got.GetString("state") != "ok" {
		t.Errorf("state after reconnect = %s", got.GetString("state"))
	}
	e.mustSync(rec.Id)
}

func TestFailingAfterHalfAnHour(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	e.tp.down = true
	_, _ = e.sync(rec.Id)
	e.clock.Advance(31 * time.Minute)
	_, _ = e.sync(rec.Id)
	if got := e.record(rec.Id).GetString("state"); got != "failing" {
		t.Errorf("state = %s, want failing after 31 minutes", got)
	}
}

func TestRegistryAccessTokenForRevoked(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	e.tp.revoked = true
	_, _ = e.sync(rec.Id)
	if _, err := e.reg.AccessToken(ctx, rec.Id, "outlook"); !errors.Is(err, ErrRevoked) {
		t.Errorf("AccessToken = %v", err)
	}
}

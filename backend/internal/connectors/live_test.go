// @file live_test.go
// @description Live-only mode tests: the collection is computed and served from memory with no stored objects, a write goes to the provider before the mirror, a provider that is down makes the collection empty and unreachable and a write a 503 (ErrRemoteUnavailable), and switching between copy and live.
// Used by: go test.
package connectors

import (
	"errors"
	"strings"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/jobs"
)

func (e *env) storedObjects(collection string) int {
	e.t.Helper()
	var n int
	if err := e.app.DB().NewQuery("SELECT COUNT(*) FROM dav_objects WHERE collection = {:c}").Bind(map[string]any{"c": collection}).Row(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) liveList(c *calstore.Collection) []calstore.ComputedObject {
	e.t.Helper()
	p, ok := e.store.ComputedFor(c.Computed)
	if !ok {
		e.t.Fatal("no computed provider")
	}
	list, err := p.List(ctx, e.jelle.Id, c)
	if err != nil {
		e.t.Fatal(err)
	}
	return list
}

func TestLiveModeServesFromMemory(t *testing.T) {
	e := newEnv(t)
	for i := 1; i <= 3; i++ {
		e.tp.set("cal1", uidOf(i), evt(uidOf(i), "Event "+uidOf(i)))
	}
	rec := e.connect("live", "write", "none")
	e.mustSync(rec.Id)
	c := e.coll(rec.Id, "cal1")
	if c.Source != "computed" || c.Computed != "connector" || c.Connector != rec.Id {
		t.Fatalf("collection = %+v", c)
	}
	if c.ReadOnly() {
		t.Error("a live collection with a remote must not be read-only")
	}
	if n := e.storedObjects(c.ID); n != 0 {
		t.Fatalf("%d objects stored for a live-only collection", n)
	}
	if got := len(e.liveList(c)); got != 3 {
		t.Fatalf("mirror holds %d, want 3", got)
	}
	v1, _ := e.reg.Live().Version(ctx, "", c)
	e.mustSync(rec.Id)
	if v2, _ := e.reg.Live().Version(ctx, "", c); v1 != v2 {
		t.Error("the version moved on an unchanged check")
	}
	view, err := e.reg.Full(ctx, e.record(rec.Id))
	if err != nil || !view.Collections[0].Reachable || view.Collections[0].Count != 3 {
		t.Errorf("view = %+v, %v", view.Collections, err)
	}

	// A write goes to the provider, then the mirror.
	res, err := e.store.Put(ctx, c.ID, "new.ics", evt("new@test", "Added here"), calstore.PutOptions{Via: "api", IfNoneMatch: "*"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || res.Object.ETag == "" {
		t.Errorf("result = %+v", res)
	}
	w := e.tp.writeLog()
	if len(w) != 1 || w[0].Kind != "create" {
		t.Fatalf("writes = %+v", w)
	}
	if got := len(e.liveList(c)); got != 4 {
		t.Errorf("mirror holds %d after the write", got)
	}
	if _, err := e.store.Put(ctx, c.ID, "new.ics", evt("new@test", "Added here"), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); !errors.Is(err, calstore.ErrPrecondition) {
		t.Errorf("If-None-Match on an existing object = %v", err)
	}
	if _, err := e.store.Put(ctx, c.ID, "new.ics", evt("new@test", "Edited"), calstore.PutOptions{Via: "api", IfMatch: res.Object.ETag}); err != nil {
		t.Fatal(err)
	}
	if w := e.tp.writeLog(); len(w) != 2 || w[1].Kind != "update" {
		t.Fatalf("writes = %+v", w)
	}
	if err := e.store.Delete(ctx, c.ID, "new.ics", ""); err != nil {
		t.Fatal(err)
	}
	if w := e.tp.writeLog(); len(w) != 3 || w[2].Kind != "delete" {
		t.Fatalf("writes = %+v", w)
	}
	if n := e.storedObjects(c.ID); n != 0 {
		t.Errorf("%d objects stored after live writes", n)
	}
}

func TestLiveModeProviderDown(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("live", "write", "none")
	e.mustSync(rec.Id)
	c := e.coll(rec.Id, "cal1")

	e.tp.down = true
	if _, err := e.sync(rec.Id); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("sync = %v", err)
	}
	if e.reg.Live().Reachable(c.ID) {
		t.Error("the collection still says reachable")
	}
	if got := len(e.liveList(c)); got != 0 {
		t.Errorf("an unreachable collection lists %d objects", got)
	}
	view, _ := e.reg.Full(ctx, e.record(rec.Id))
	if view.Collections[0].Reachable {
		t.Error("the view says reachable")
	}
	_, err := e.store.Put(ctx, c.ID, "new.ics", evt("new@test", "Nope"), calstore.PutOptions{Via: "api"})
	if !errors.Is(err, calstore.ErrRemoteUnavailable) {
		t.Fatalf("write while down = %v, want ErrRemoteUnavailable", err)
	}
	if len(e.tp.writeLog()) != 0 {
		t.Error("a write reached a provider that was down")
	}
	e.tp.down = false
	e.mustSync(rec.Id)
	if !e.reg.Live().Reachable(c.ID) || len(e.liveList(c)) != 1 {
		t.Error("the collection did not come back")
	}
}

func TestLiveWriteWithoutPermission(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("live", "read", "none")
	e.mustSync(rec.Id)
	c := e.coll(rec.Id, "cal1")
	if _, err := e.store.Put(ctx, c.ID, "new.ics", evt("new@test", "Nope"), calstore.PutOptions{Via: "api"}); !errors.Is(err, calstore.ErrReadOnly) {
		t.Errorf("write to a read-only live collection = %v", err)
	}
}

func TestSwitchCopyToLiveAndBack(t *testing.T) {
	e := newEnv(t)
	for i := 1; i <= 2; i++ {
		e.tp.set("cal1", uidOf(i), evt(uidOf(i), "Event"))
	}
	rec := e.connect("copy", "write", "none")
	e.mustSync(rec.Id)
	c := e.coll(rec.Id, "cal1")
	if e.storedObjects(c.ID) != 2 {
		t.Fatal("no stored copy")
	}
	mode := func(m string) {
		t.Helper()
		if err := e.reg.Patch(ctx, rec.Id, PatchInput{CopyMode: &m}); err != nil {
			t.Fatal(err)
		}
		if err := e.reg.runMode(ctx, jobs.Job{Target: rec.Id, Payload: `{"mode":"` + m + `"}`}); err != nil {
			t.Fatal(err)
		}
	}
	mode("live")
	c = e.coll(rec.Id, "cal1")
	if c.Source != "computed" || e.storedObjects(c.ID) != 0 || len(e.liveList(c)) != 2 {
		t.Errorf("live: source %s, stored %d, mirror %d", c.Source, e.storedObjects(c.ID), len(e.liveList(c)))
	}
	mode("copy")
	c = e.coll(rec.Id, "cal1")
	if c.Source != "caldav" || c.Computed != "" || e.storedObjects(c.ID) != 2 {
		t.Errorf("copy: source %s computed %q stored %d", c.Source, c.Computed, e.storedObjects(c.ID))
	}
	if o, err := e.store.ObjectByUID(ctx, c.ID, uidOf(1)); err != nil || !strings.Contains(string(o.Data), "Event") {
		t.Error("the copy is not stored again")
	}
}

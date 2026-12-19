// @file move_test.go
// @description Move into Harbour tests: 300 contacts copied into Only mine with progress reports and not one write to the provider, permissions set to none afterwards, a calendar moved with its visibility rules, a connector with nothing left removed, and a rerun after a failure that skips what is already there.
// Used by: go test.
package connectors

import (
	"context"
	"errors"
	"testing"

	"harbour/internal/jobs"
	"harbour/internal/visibility"
)

func TestMoveTriesNothingAtTheProvider(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 300; i++ {
		e.tp.set("book1", uidOf(i), card(uidOf(i), "Person "+uidOf(i)))
	}
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	if n := e.storedObjects(e.coll(rec.Id, "book1").ID); n != 300 {
		t.Fatalf("pulled %d contacts, want 300", n)
	}
	var seenMoving []int
	e.reg.opts.OnProgress = func(id string, done, total int) {
		e.progress = append(e.progress, done)
		if m := e.reg.movingOf(id); m != nil && m.Done == done && m.Total == total {
			seenMoving = append(seenMoving, done)
		}
	}
	book, _ := e.store.CollectionBySlug(ctx, e.jelle.Id, "addressbook", "contacts")
	before := e.storedObjects(book.ID)

	if err := e.reg.runMove(ctx, jobs.Job{ID: "job1", Target: rec.Id, Payload: `{"contacts":true}`}); err != nil {
		t.Fatal(err)
	}
	if got := e.storedObjects(book.ID) - before; got != 300 {
		t.Errorf("Only mine gained %d cards, want 300", got)
	}
	if w := e.tp.writeLog(); len(w) != 0 {
		t.Fatalf("the provider received %d writes", len(w))
	}
	if e.tp.revokes != 0 {
		t.Error("a move revoked the grant")
	}
	if len(e.progress) < 12 || e.progress[len(e.progress)-1] != 300 {
		t.Errorf("progress = %v", e.progress)
	}
	for i := 0; i+1 < len(e.progress); i++ {
		if e.progress[i] > e.progress[i+1] {
			t.Fatalf("progress went back: %v", e.progress)
		}
	}
	if len(seenMoving) < 12 {
		t.Errorf("the connector's moving field followed %d reports", len(seenMoving))
	}
	cur := e.record(rec.Id)
	if p := permissionsOf(cur); p.Contacts != "none" || p.Calendar != "write" {
		t.Errorf("permissions = %+v", p)
	}
	cs, _ := e.reg.collections(rec.Id)
	for _, c := range cs {
		if c.Kind == "addressbook" {
			t.Error("the connected book is still there")
		}
	}
	if e.reg.movingOf(rec.Id) != nil {
		t.Error("moving is still set")
	}
	// The cards are plain cards of the owner now: not filed.
	o, err := e.store.ObjectByUID(ctx, book.ID, uidOf(7))
	if err != nil || o.Folder != "" {
		t.Errorf("card = %+v, %v", o, err)
	}
}

func TestMoveEverythingRemovesTheConnectorAndCopiesRules(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	e.tp.set("book1", "c1", card("c1@test", "Anna"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	src := e.coll(rec.Id, "cal1")
	kidBusy := visibility.Busy
	if err := e.vis.SetRules(ctx, src.ID, []visibility.RuleChange{{Viewer: "role:kid", Level: &kidBusy}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.reg.runMove(ctx, jobs.Job{ID: "job2", Target: rec.Id, Payload: `{"calendar":true,"contacts":true}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.reg.load(rec.Id); !errors.Is(err, ErrNoConnector) {
		t.Errorf("the connector with nothing left is still there: %v", err)
	}
	var target string
	if err := e.app.DB().NewQuery("SELECT id FROM dav_collections WHERE remote = {:m}").Bind(map[string]any{"m": "moved:" + src.ID}).Row(&target); err != nil {
		t.Fatalf("no moved calendar: %v", err)
	}
	moved, _ := e.store.Collection(ctx, target)
	if moved.Source != "local" || moved.Connector != "" || moved.Name != src.Name || moved.Owner != e.jelle.Id {
		t.Errorf("moved = %+v", moved)
	}
	rules, _ := e.vis.Rules(ctx, target)
	if len(rules) != 1 || rules[0].Viewer != "role:kid" || rules[0].Level != visibility.Busy {
		t.Errorf("rules = %+v", rules)
	}
	if len(e.tp.writeLog()) != 0 {
		t.Error("the provider was written to")
	}
}

func TestMoveRerunSkipsWhatIsThere(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 60; i++ {
		e.tp.set("cal1", uidOf(i), evt(uidOf(i), "Event"))
	}
	rec := e.connect("copy", "write", "none")
	e.mustSync(rec.Id)
	src := e.coll(rec.Id, "cal1")

	cut, cancel := context.WithCancel(ctx)
	e.reg.opts.OnProgress = func(_ string, done, _ int) {
		if done >= 25 {
			cancel()
		}
	}
	if err := e.reg.runMove(cut, jobs.Job{ID: "job3", Target: rec.Id, Payload: `{"calendar":true}`}); err == nil {
		t.Fatal("the cancelled move reported success")
	}
	if _, err := e.reg.load(rec.Id); err != nil {
		t.Fatal("a failed move removed the connector")
	}
	if p := permissionsOf(e.record(rec.Id)); p.Calendar != "write" {
		t.Errorf("a failed move changed the permissions: %+v", p)
	}
	if e.reg.movingOf(rec.Id) != nil {
		t.Error("moving is still set after a failure")
	}
	var target string
	if err := e.app.DB().NewQuery("SELECT id FROM dav_collections WHERE remote = {:m}").Bind(map[string]any{"m": "moved:" + src.ID}).Row(&target); err != nil {
		t.Fatal(err)
	}
	half := e.storedObjects(target)
	if half < 20 || half >= 60 {
		t.Fatalf("%d objects copied before the failure", half)
	}

	e.reg.opts.OnProgress = nil
	if err := e.reg.runMove(ctx, jobs.Job{ID: "job4", Target: rec.Id, Payload: `{"calendar":true}`}); err != nil {
		t.Fatal(err)
	}
	if got := e.storedObjects(target); got != 60 {
		t.Errorf("target holds %d objects after the rerun, want 60", got)
	}
}

func TestStartMoveRefusesASecondMove(t *testing.T) {
	e := newEnv(t)
	m := jobs.New(e.app, 1) // a queue that is never started: the job stays pending
	_ = m
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	if _, err := e.reg.StartMove(ctx, e.record(rec.Id), false, false); err == nil {
		t.Error("a move of nothing was accepted")
	}
	id, err := e.reg.StartMove(ctx, e.record(rec.Id), true, false)
	if err != nil || id == "" {
		t.Fatalf("StartMove = %q, %v", id, err)
	}
	if _, err := e.reg.StartMove(ctx, e.record(rec.Id), true, true); !errors.Is(err, ErrMoveRunning) {
		t.Errorf("second move = %v, want ErrMoveRunning", err)
	}
}

// @file recover_test.go
// @description Tests of the sync that recovers by itself: a listing that leaves out a connected calendar (empty, shrunk) keeps its copy and marks it gone; a push the provider refuses is set aside; one collection's failure does not stop the others; a panic or a database error does not end the polling; a delete the provider has not taken survives the tombstone purge; a long history note is capped.
// Used by: go test.
package connectors

import (
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/jobs"
)

// listAgain makes the next check read the provider's list (it does on the first run and every sixth).
func (e *env) listAgain(id string) {
	e.reg.mu.Lock()
	e.reg.runs[id] = 0
	e.reg.mu.Unlock()
}

func (e *env) history(id string) []HistoryEntry {
	e.t.Helper()
	h, err := e.reg.History(id)
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

func (e *env) collView(id, remote string) CollectionView {
	e.t.Helper()
	want := "remote:" + remote
	cs, err := e.reg.collections(id)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, c := range cs {
		if c.Remote == remote {
			want = c.ID
		}
	}
	v, err := e.reg.Full(ctx, e.record(id))
	if err != nil {
		e.t.Fatal(err)
	}
	for _, c := range v.Collections {
		if c.ID == want {
			return c
		}
	}
	e.t.Fatalf("no collection view for %s in %+v", remote, v.Collections)
	return CollectionView{}
}

func TestEmptyListingKeepsTheCopyAndMarksItGone(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	// An edit in Harbour that a check has not pushed yet, and Harbour's own line on it.
	if _, err := e.store.Put(ctx, cal.ID, "mine.ics", evt("mine@test", "Party"), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
		t.Fatal(err)
	}

	e.tp.mu.Lock()
	e.tp.listOn, e.tp.listed = true, nil // the provider answers with an empty list
	e.tp.mu.Unlock()
	e.listAgain(rec.Id)
	pulls := e.tp.pulls
	if _, err := e.sync(rec.Id); err != nil {
		t.Fatalf("a check with an empty list failed: %v", err)
	}
	if e.storedObjects(cal.ID) != 2 {
		t.Fatalf("the copy holds %d objects, want 2 (nothing dropped)", e.storedObjects(cal.ID))
	}
	if e.tp.pulls != pulls {
		t.Error("a gone collection was pulled")
	}
	if len(e.tp.writeLog()) != 0 {
		t.Error("a gone collection was pushed to")
	}
	cv := e.collView(rec.Id, "cal1")
	if !cv.Gone || cv.Reachable || !cv.Selected || cv.Count != 2 {
		t.Errorf("view = %+v, want gone, unreachable, selected, 2", cv)
	}
	if h := e.history(rec.Id); !strings.Contains(h[0].Note, `no longer lists "Calendar"`) {
		t.Errorf("history note = %q", h[0].Note)
	}
	// Still gone on the next check: no second note, still nothing dropped. A gone collection makes every check list again.
	e.mustSync(rec.Id)
	if h := e.history(rec.Id); strings.Contains(h[0].Note, "no longer lists") {
		t.Errorf("the note repeats: %q", h[0].Note)
	}
	if e.storedObjects(cal.ID) != 2 {
		t.Error("a repeated absence dropped the copy")
	}

	// Listed again: it syncs again, and the edit made meanwhile goes out.
	e.tp.mu.Lock()
	e.tp.listOn = false
	e.tp.mu.Unlock()
	e.mustSync(rec.Id)
	if cv := e.collView(rec.Id, "cal1"); cv.Gone || !cv.Reachable {
		t.Errorf("view after it came back = %+v", cv)
	}
	if h := e.history(rec.Id); !strings.Contains(h[0].Note, `lists "Calendar" again`) {
		t.Errorf("history note = %q", h[0].Note)
	}
	if w := e.tp.writeLog(); len(w) != 1 || w[0].Kind != "create" {
		t.Errorf("writes after it came back = %+v", w)
	}
}

func TestShrunkListingKeepsTheMissingCalendarUntilItIsRemoved(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	e.tp.set("cal2", "b1", evt("b1@test", "Birthday"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	if err := e.reg.Patch(ctx, rec.Id, PatchInput{Collections: []struct {
		ID       string `json:"id"`
		Selected bool   `json:"selected"`
	}{{ID: "remote:cal2", Selected: true}}}); err != nil {
		t.Fatal(err)
	}
	e.mustSync(rec.Id)
	bd := e.coll(rec.Id, "cal2")

	e.tp.mu.Lock()
	e.tp.listOn = true
	e.tp.listed = []Remote{{ID: "cal1", Kind: "calendar", Name: "Calendar", Primary: true}, {ID: "book1", Kind: "addressbook", Name: "Contacts", Primary: true}}
	e.tp.mu.Unlock()
	e.listAgain(rec.Id)
	e.tp.set("cal1", "r2", evt("u2@test", "Piano"))
	e.mustSync(rec.Id)
	if e.storedObjects(bd.ID) != 1 {
		t.Fatal("the missing calendar lost its copy")
	}
	if e.storedObjects(e.coll(rec.Id, "cal1").ID) != 2 {
		t.Error("the calendars still listed did not sync")
	}
	if cv := e.collView(rec.Id, "cal2"); !cv.Gone {
		t.Errorf("view = %+v", cv)
	}
	// It cannot be selected again while gone once removed, and removing it is what deletes the copy.
	if err := e.reg.Patch(ctx, rec.Id, PatchInput{Collections: []struct {
		ID       string `json:"id"`
		Selected bool   `json:"selected"`
	}{{ID: bd.ID, Selected: false}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Collection(ctx, bd.ID); err == nil {
		t.Error("removing a gone calendar kept it")
	}
	if err := e.reg.Patch(ctx, rec.Id, PatchInput{Collections: []struct {
		ID       string `json:"id"`
		Selected bool   `json:"selected"`
	}{{ID: "remote:cal2", Selected: true}}}); err == nil {
		t.Error("a calendar the provider no longer lists was selected again")
	}
	// The next listing forgets it.
	e.listAgain(rec.Id)
	e.mustSync(rec.Id)
	for _, k := range knownOf(e.record(rec.Id)) {
		if k.ID == "cal2" {
			t.Errorf("the removed calendar is still known: %+v", k)
		}
	}
}

func TestRefusedPushIsSetAsideAndTheRestGoesOut(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	e.tp.mu.Lock()
	e.tp.refuse = "Invited"
	e.tp.mu.Unlock()
	for _, x := range []struct{ href, uid, title string }{{"a.ics", "a@test", "Invited dinner"}, {"b.ics", "b@test", "Dentist"}} {
		if _, err := e.store.Put(ctx, cal.ID, x.href, evt(x.uid, x.title), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
			t.Fatal(err)
		}
	}
	st, err := e.sync(rec.Id)
	if err != nil {
		t.Fatalf("a refused object failed the check: %v", err)
	}
	if st.Added != 1 {
		t.Errorf("added = %d, want 1", st.Added)
	}
	w := e.tp.writeLog()
	if len(w) != 2 || w[0].Kind != "refused-create" || w[1].Kind != "create" {
		t.Fatalf("writes = %+v", w)
	}
	h := e.history(rec.Id)
	if h[0].Result == "failed" || !strings.Contains(h[0].Note, "refused the new a.ics in Calendar (403 forbiddenForNonOrganizer)") {
		t.Errorf("history = %+v", h[0])
	}
	if strings.Contains(h[0].Note, "Invited dinner") {
		t.Error("the history carries the event's text")
	}
	if v, _ := e.reg.Full(ctx, e.record(rec.Id)); v.State != "ok" {
		t.Errorf("state = %s", v.State)
	}
	// The push mark moved past it: the next check does not send it again.
	e.mustSync(rec.Id)
	if len(e.tp.writeLog()) != 2 {
		t.Errorf("the refused object was sent again: %+v", e.tp.writeLog())
	}
	if e.storedObjects(cal.ID) != 2 {
		t.Error("the refused object left Harbour")
	}
	// A later change in Harbour sends it again.
	e.tp.mu.Lock()
	e.tp.refuse = ""
	e.tp.mu.Unlock()
	if _, err := e.store.Put(ctx, cal.ID, "a.ics", evt("a@test", "Invited dinner at eight"), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	e.mustSync(rec.Id)
	if w := e.tp.writeLog(); len(w) != 3 || w[2].Kind != "create" {
		t.Errorf("writes after the change = %+v", w)
	}
}

func TestOneFailingCollectionDoesNotStopTheOthers(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	e.tp.set("book1", "c1", card("c1@test", "Anna Bakker"))
	rec := e.connect("copy", "write", "write")
	e.tp.mu.Lock()
	e.tp.pullErr = map[string]error{"cal1": &RefusedError{Status: 400, Reason: "badRequest"}}
	e.tp.mu.Unlock()
	if _, err := e.sync(rec.Id); err == nil {
		t.Fatal("the check did not report the failed collection")
	}
	if n := e.storedObjects(e.coll(rec.Id, "book1").ID); n != 1 {
		t.Errorf("the address book after the failing calendar holds %d cards, want 1", n)
	}
	if h := e.history(rec.Id); h[0].Error != "refused" {
		t.Errorf("history error = %q", h[0].Error)
	}
}

// pendingCheck returns the runAfter of the pending check of a connector, or "".
func (e *env) pendingCheck(id string) string {
	var at string
	_ = e.app.DB().NewQuery("SELECT runAfter FROM jobs WHERE type = {:t} AND target = {:id} AND state = 'pending'").
		Bind(map[string]any{"t": JobSync, "id": id}).Row(&at)
	return at
}

func TestPanicInACheckIsRecoveredAndPollingGoesOn(t *testing.T) {
	e := newEnv(t)
	jobs.New(e.app, 1) // a queue that is never started: the next check stays pending
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	if _, err := e.app.DB().NewQuery("DELETE FROM jobs").Execute(); err != nil {
		t.Fatal(err)
	}
	e.tp.mu.Lock()
	e.tp.panicPull = true
	e.tp.mu.Unlock()
	if _, err := e.sync(rec.Id); err == nil || !strings.Contains(err.Error(), "stopped unexpectedly") {
		t.Fatalf("Sync = %v, want the panic as an error", err)
	}
	if e.reg.isRunning(rec.Id) {
		t.Error("the buoy keeps bobbing after a panic")
	}
	if e.pendingCheck(rec.Id) == "" {
		t.Error("no next check after a panic")
	}
	if got := e.record(rec.Id).GetInt("failCount"); got != 1 {
		t.Errorf("failCount = %d, want 1", got)
	}
}

// panicky is a store notifier that panics, so a panic happens while the connector writes a pull into the store.
type panicky struct{}

func (panicky) Changed(string, int64, []string, []string) { panic("notifier blew up") }
func (panicky) Rules(string, int64)                       {}

func TestPanicWhilePullingClearsThePullMark(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	e.store.SetNotifier(panicky{})
	if _, err := e.sync(rec.Id); err == nil {
		t.Fatal("the panic was not reported")
	}
	if e.reg.isPulling(cal.ID) {
		t.Error("the collection stays marked as being pulled, so its writes would never be pushed")
	}
}

func TestLoadErrorQueuesARetry(t *testing.T) {
	e := newEnv(t)
	jobs.New(e.app, 1)
	rec := e.connect("copy", "write", "write")
	if _, err := e.app.DB().NewQuery("DELETE FROM jobs").Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.DB().NewQuery("ALTER TABLE connectors RENAME TO connectors_away").Execute(); err != nil {
		t.Fatal(err)
	}
	err := e.reg.runSync(ctx, jobs.Job{Type: JobSync, Target: rec.Id})
	if _, rerr := e.app.DB().NewQuery("ALTER TABLE connectors_away RENAME TO connectors").Execute(); rerr != nil {
		t.Fatal(rerr)
	}
	if err == nil {
		t.Fatal("a load that failed was not reported")
	}
	at := e.pendingCheck(rec.Id)
	want := e.clock.Now().Add(retryAfterError).UTC().Format("2006-01-02 15:04:05.000Z")
	if at != want {
		t.Errorf("retry at %q, want %q", at, want)
	}
}

func TestADeleteNotYetPushedSurvivesThePurge(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	if err := e.store.Delete(ctx, cal.ID, "r1.ics", ""); err != nil {
		t.Fatal(err)
	}
	// The provider is down for longer than tombstones are kept.
	e.tp.mu.Lock()
	e.tp.down = true
	e.tp.mu.Unlock()
	if _, err := e.sync(rec.Id); err == nil {
		t.Fatal("a check against a provider that is down worked")
	}
	if _, err := e.app.DB().NewQuery("UPDATE dav_objects SET deletedAt = '2020-01-01 00:00:00.000Z' WHERE deletedAt != ''").Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.PurgeTombstones(ctx, 90*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	e.tp.mu.Lock()
	e.tp.down = false
	e.tp.mu.Unlock()
	e.mustSync(rec.Id)
	if o := e.tp.get("cal1", "r1"); o == nil || !o.deleted {
		t.Error("the delete never reached the provider")
	}
	e.mustSync(rec.Id)
	if n := e.reg.countLive(cal.ID); n != 0 {
		t.Errorf("the next pull brought the event back: %d live", n)
	}
}

func TestHistoryNoteIsCapped(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	e.reg.logCheck(rec.Id, Stats{Note: strings.Repeat("Google refused a change to é.ics; ", 200)}, nil)
	h := e.history(rec.Id)
	if n := len(h[0].Note); n > maxNote+20 || !strings.HasSuffix(h[0].Note, "; and more") {
		t.Errorf("note of %d bytes ends %q", n, h[0].Note[len(h[0].Note)-20:])
	}
}

// A push that fails without a status because the mapping cannot make the provider's format is set aside like a refusal.
func TestUnmappablePushIsSetAsideAndTheRestGoesOut(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	e.tp.mu.Lock()
	e.tp.unmappable = "Odd"
	e.tp.mu.Unlock()
	for _, x := range []struct{ href, uid, title string }{{"a.ics", "a@test", "Odd one"}, {"b.ics", "b@test", "Dentist"}} {
		if _, err := e.store.Put(ctx, cal.ID, x.href, evt(x.uid, x.title), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
			t.Fatal(err)
		}
	}
	st, err := e.sync(rec.Id)
	if err != nil {
		t.Fatalf("an unmappable object failed the check: %v", err)
	}
	if st.Added != 1 {
		t.Errorf("added = %d, want 1", st.Added)
	}
	h := e.history(rec.Id)
	if h[0].Result == "failed" || !strings.Contains(h[0].Note, "could not turn a.ics in Calendar into its format") || strings.Contains(h[0].Note, "Odd one") {
		t.Errorf("history = %+v", h[0])
	}
	e.mustSync(rec.Id)
	if w := e.tp.writeLog(); len(w) != 1 {
		t.Errorf("writes = %+v", w)
	}
}

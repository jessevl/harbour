// @file fallback_test.go
// @description Tests the sync cursors of the DAV provider: an incremental sync-collection, an expired token that lists in full, a server without sync-collection (a ctag that saves the listing, no ctag at all), the discovery through the p42 hosts, a push that meets a changed object (412), and live-only mode over DAV.
// Used by: go test.
package icloud_test

import (
	"strings"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/connectors/fakes"
)

func count(reqs []string, method, contains string) int {
	n := 0
	for _, r := range reqs {
		if strings.HasPrefix(r, method+" ") && strings.Contains(r, contains) {
			n++
		}
	}
	return n
}

func TestICloudDiscoversThroughThePNNHost(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	e.collection(id, "Home")
	reqs := e.set.ICloud.Requests()
	if count(reqs, "PROPFIND", "p42-caldav.icloud.com/12345678/calendars/") == 0 || count(reqs, "PROPFIND", "p42-contacts.icloud.com/12345678/carddavhome/") == 0 {
		t.Errorf("the home sets were not followed to the p42 hosts: %v", reqs)
	}
}

func TestICloudIncrementalAndExpiredSyncToken(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	home := e.collection(id, "Home")
	e.eventually(10*1e9, "the events", func() bool { return e.objects(home) == 2 })
	fk := e.set.ICloud
	p := fk.Path("Home")
	e.quiet(fk)
	before := count(fk.Requests(), "REPORT", "/home/")
	fk.Set(p, "e3.ics", fakes.DAVEvent("fake-e3@dav", "Swimming", "20261114T090000Z"))
	e.sync(id)
	if e.objects(home) != 3 {
		t.Fatalf("objects = %d after an incremental change", e.objects(home))
	}
	// One sync-collection and one multiget of the one changed object.
	if got := count(fk.Requests(), "REPORT", "/home/") - before; got != 2 {
		t.Errorf("an incremental check made %d REPORTs, want 2", got)
	}
	// An expired token lists in full and the change after it is still found.
	fk.ExpireSyncTokens()
	fk.Set(p, "e4.ics", fakes.DAVEvent("fake-e4@dav", "Football", "20261115T090000Z"))
	fk.Remove(p, "e2.ics")
	e.sync(id)
	if e.objects(home) != 3 {
		t.Errorf("objects = %d after a full resync, want 3 (e1, e3, e4)", e.objects(home))
	}
}

func TestICloudServerWithoutSyncCollectionUsesCTagThenETags(t *testing.T) {
	e := newEnv(t)
	fk := e.set.ICloud
	fk.NoSyncCollection(true)
	id := e.connect(bothParts)
	home := e.collection(id, "Home")
	e.eventually(10*1e9, "the events", func() bool { return e.objects(home) == 2 })
	p := fk.Path("Home")

	e.quiet(fk)
	// Unchanged ctag: no listing, no multiget.
	before := fk.Requests()
	e.sync(id)
	after := fk.Requests()[len(before):]
	if count(after, "REPORT", "/home/") != 0 {
		t.Errorf("an unchanged collection was read again: %v", after)
	}
	// A change shows through the listing of ETags and a multiget of the one object.
	fk.Set(p, "e1.ics", fakes.DAVEvent("fake-e1@dav", "Dentist at 11", "20261110T110000Z"))
	fk.Remove(p, "e2.ics")
	e.sync(id)
	if got := e.text(home, e.hrefOf(home, "e1.ics")); !strings.Contains(got, "Dentist at 11") || e.objects(home) != 1 {
		t.Errorf("the change was not found: %d objects\n%s", e.objects(home), got)
	}

	// Without a ctag either, every check lists the ETags and still finds changes.
	fk.NoCTag(true)
	e.sync(id)
	fk.Set(p, "e5.ics", fakes.DAVEvent("fake-e5@dav", "Choir", "20261116T170000Z"))
	e.sync(id)
	if e.objects(home) != 2 {
		t.Errorf("objects = %d, want 2 with no ctag", e.objects(home))
	}
}

func TestICloudPushMeetsAChangedObject(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	home := e.collection(id, "Home")
	e.eventually(10*1e9, "the events", func() bool { return e.objects(home) == 2 })
	fk := e.set.ICloud
	p := fk.Path("Home")
	href := e.hrefOf(home, "e1.ics")
	obj, _ := e.store.Object(ctx, home, href)
	// Harbour edits, and the object changes at Apple in the same moment the push would be sent: change the stored version first.
	if _, err := e.store.Put(ctx, home, href, []byte(strings.Replace(string(obj.Data), "Dentist", "Dentist A", 1)), calstore.PutOptions{Via: "api", IfMatch: obj.ETag}); err != nil {
		t.Fatal(err)
	}
	fk.Set(p, "e1.ics", fakes.DAVEvent("fake-e1@dav", "Dentist B", "20261110T100000Z"))
	e.sync(id)
	got, _ := fk.Object(p, "e1.ics")
	if !strings.Contains(string(got), "Dentist B") {
		t.Errorf("a push overwrote the provider's newer version: %s", got)
	}
	for _, w := range fk.Writes() {
		if w.Method == "PUT" && w.IfMatch == "" {
			t.Errorf("an update without If-Match: %+v", w)
		}
	}
}

func TestICloudPutWithoutETagAsksForIt(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	home := e.collection(id, "Home")
	e.eventually(10*1e9, "the events", func() bool { return e.objects(home) == 2 })
	fk := e.set.ICloud
	fk.NoPutETag(true)
	href := e.hrefOf(home, "e1.ics")
	obj, _ := e.store.Object(ctx, home, href)
	if _, err := e.store.Put(ctx, home, href, []byte(strings.Replace(string(obj.Data), "Dentist", "Dentist C", 1)), calstore.PutOptions{Via: "api", IfMatch: obj.ETag}); err != nil {
		t.Fatal(err)
	}
	e.sync(id)
	e.sync(id) // the echo is recognised by the ETag it asked for: no second write, no conflict line
	if n := len(fk.Writes()); n != 1 {
		t.Errorf("writes = %d, want 1", n)
	}
}

func TestICloudLiveModeServesFromMemoryAndWritesThrough(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	e.collection(id, "Home")
	if rec := e.do("PATCH", "/api/connectors/"+id, "mila", `{"copyMode":"live"}`); rec.Code != 200 {
		t.Fatalf("live = %d %s", rec.Code, rec.Body.String())
	}
	home := e.collection(id, "Home")
	var c *calstore.Collection
	e.eventually(20*1e9, "live mode", func() bool {
		cc, err := e.store.Collection(ctx, home)
		c = cc
		return err == nil && cc.Computed == "connector" && e.objects(home) == 0
	})
	live, ok := e.store.ComputedFor(c.Computed)
	if !ok {
		t.Fatal("no live provider")
	}
	e.eventually(20*1e9, "the mirror", func() bool {
		list, err := live.List(ctx, e.people["mila"].Id, c)
		return err == nil && len(list) == 2
	})
	nu := string(fakes.DAVEvent("live-new@harbour", "Live write", "20261121T100000Z"))
	if _, err := e.store.Put(ctx, home, "live.ics", []byte(nu), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
		t.Fatalf("live write: %v", err)
	}
	found := false
	for _, n := range e.set.ICloud.Names(e.set.ICloud.Path("Home")) {
		if o, _ := e.set.ICloud.Object(e.set.ICloud.Path("Home"), n); strings.Contains(string(o), "live-new@harbour") {
			found = true
		}
	}
	if !found {
		t.Error("the live write did not reach the provider")
	}
	e.set.ICloud.Down(true)
	if _, err := e.store.Put(ctx, home, "live2.ics", []byte(strings.Replace(nu, "live-new", "live-two", 1)), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err == nil {
		t.Error("a live write succeeded with the provider down")
	}
}

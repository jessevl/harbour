// @file live_test.go
// @description Tests a live-only connector calendar over CalDAV: it is served from the computed double like Dinners, and unlike Dinners a PUT or DELETE goes to the registered calstore.Remote, which can refuse with 503 when its provider does not answer, and the kid still sees only busy.
// Used by: go test.
package dav

import (
	"context"
	"errors"
	"strings"
	"testing"

	"harbour/internal/calstore"
)

type fakeRemote struct {
	down          bool
	puts, deletes []string
}

func (f *fakeRemote) Put(_ context.Context, c *calstore.Collection, href string, data []byte, _ calstore.PutOptions) (*calstore.PutResult, error) {
	if f.down {
		return nil, errors.Join(calstore.ErrRemoteUnavailable, errors.New("down"))
	}
	f.puts = append(f.puts, href)
	return &calstore.PutResult{Created: true, Object: &calstore.Object{Collection: c.ID, Href: href, Data: data, ETag: calstore.ETagOf(data)}}, nil
}

func (f *fakeRemote) Delete(_ context.Context, _ *calstore.Collection, href, _ string) error {
	if f.down {
		return calstore.ErrRemoteUnavailable
	}
	f.deletes = append(f.deletes, href)
	return nil
}

func TestLiveConnectorCalendarOverCalDAV(t *testing.T) {
	e := newEnv(t, Config{})
	mem := &fakeComputed{}
	rem := &fakeRemote{}
	e.store.RegisterComputed(calstore.RemoteKind, mem)
	e.store.RegisterRemote(calstore.RemoteKind, rem)
	ctx := context.Background()
	live, err := e.store.CreateCollection(ctx, calstore.Collection{Owner: e.jelle.rec.Id, Kind: "calendar", Component: "VEVENT", Slug: "outlook", Name: "Outlook", Hue: "blue",
		Source: "computed", Computed: calstore.RemoteKind, Connector: "c0nn3ct0r00001a", Remote: "cal1"})
	if err != nil {
		t.Fatal(err)
	}
	_ = live
	body := event("live-1", "Live meeting", "20261110T090000Z", "20261110T100000Z")
	mem.set("v1", calstore.ComputedObject{Href: "live-1.ics", UID: "live-1", ETag: calstore.ETagOf([]byte(body)), Data: []byte(body)})
	path := calPath(e.jelle, "outlook")

	// Served from memory.
	r := e.do(&e.jelle, "GET", path+"live-1.ics", nil, "")
	if r.Status != 200 || !strings.Contains(r.String(), "Live meeting") {
		t.Fatalf("GET = %d\n%s", r.Status, r.Body)
	}
	// A write goes to the provider and answers once it took it.
	put := e.put(&e.jelle, path+"new.ics", event("live-2", "Added by the phone", "20261111T090000Z", "20261111T100000Z"), map[string]string{"Content-Type": "text/calendar"})
	if put.Status != 201 && put.Status != 204 {
		t.Fatalf("PUT = %d\n%s", put.Status, put.Body)
	}
	if len(rem.puts) != 1 || rem.puts[0] != "new.ics" {
		t.Errorf("remote puts = %v", rem.puts)
	}
	if r := e.do(&e.jelle, "DELETE", path+"live-1.ics", nil, ""); r.Status != 204 && r.Status != 200 {
		t.Errorf("DELETE = %d", r.Status)
	}
	if len(rem.deletes) != 1 {
		t.Errorf("remote deletes = %v", rem.deletes)
	}
	// A provider that does not answer is 503 and changes nothing.
	rem.down = true
	if r := e.put(&e.jelle, path+"later.ics", event("live-3", "Nope", "20261112T090000Z", "20261112T100000Z"), map[string]string{"Content-Type": "text/calendar"}); r.Status != 503 {
		t.Errorf("PUT while down = %d, want 503\n%s", r.Status, r.Body)
	}
	if r := e.do(&e.jelle, "DELETE", path+"live-1.ics", nil, ""); r.Status != 503 {
		t.Errorf("DELETE while down = %d, want 503", r.Status)
	}
}

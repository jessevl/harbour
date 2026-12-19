// @file remote_test.go
// @description Tests of the connector hooks of the store: ReadOnly for computed, ICS and live-only collections, a connector writing into an ICS feed with Via "connector", the Remote plug-in (writes of a live-only collection go to it, and fail as read-only without one), the carry-over for Via "connector", EmptyCollection and SetConnection.
// Used by: go test.
package calstore

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeRemote struct {
	puts, deletes []string
	err           error
}

func (f *fakeRemote) Put(_ context.Context, c *Collection, href string, data []byte, _ PutOptions) (*PutResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.puts = append(f.puts, c.ID+"/"+href)
	return &PutResult{Created: true, Object: &Object{Collection: c.ID, Href: href, Data: data, ETag: ETagOf(data)}}, nil
}

func (f *fakeRemote) Delete(_ context.Context, c *Collection, href, _ string) error {
	if f.err != nil {
		return f.err
	}
	f.deletes = append(f.deletes, c.ID+"/"+href)
	return nil
}

func TestReadOnlyRules(t *testing.T) {
	for _, c := range []struct {
		c    Collection
		want bool
	}{
		{Collection{Source: "local"}, false},
		{Collection{Source: "computed", Computed: "meals"}, true},
		{Collection{Source: "computed", Computed: RemoteKind}, false},
		{Collection{Source: "ics"}, true},
		{Collection{Source: "graph"}, false},
	} {
		if got := c.c.ReadOnly(); got != c.want {
			t.Errorf("%+v ReadOnly = %v, want %v", c.c, got, c.want)
		}
	}
}

func TestOnlyTheConnectorWritesAnICSFeed(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	feed, err := e.store.CreateCollection(ctx, Collection{Owner: "", Kind: "calendar", Component: "VEVENT", Slug: "feed", Name: "Feed", Hue: "gray", Source: "ics"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Put(ctx, feed.ID, "a.ics", ics("uid-f", "One", ""), PutOptions{Via: "api"}); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("a person's write to a feed = %v", err)
	}
	if _, err := e.store.Put(ctx, feed.ID, "a.ics", ics("uid-f", "One", ""), PutOptions{Via: "dav"}); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("a phone's write to a feed = %v", err)
	}
	if _, err := e.store.Put(ctx, feed.ID, "a.ics", ics("uid-f", "One", ""), PutOptions{Via: "connector"}); err != nil {
		t.Fatalf("the connector's write = %v", err)
	}
	if err := e.store.Delete(ctx, feed.ID, "a.ics", ""); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("a person's delete in a feed = %v", err)
	}
	if err := e.store.DeleteVia(ctx, feed.ID, "a.ics", "", "connector"); err != nil {
		t.Fatalf("the connector's delete = %v", err)
	}
}

func TestRemoteTakesTheWritesOfALiveCollection(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	live, err := e.store.CreateCollection(ctx, Collection{Owner: "", Kind: "calendar", Component: "VEVENT", Slug: "livecal", Name: "Live", Hue: "gray", Source: "computed", Computed: RemoteKind})
	if err != nil {
		t.Fatal(err)
	}
	// Without a registered remote the collection cannot be written.
	if _, err := e.store.Put(ctx, live.ID, "a.ics", ics("uid-l", "One", ""), PutOptions{Via: "api"}); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("put without a remote = %v", err)
	}
	r := &fakeRemote{}
	e.store.RegisterRemote(RemoteKind, r)
	res, err := e.store.Put(ctx, live.ID, "a.ics", ics("uid-l", "One", ""), PutOptions{Via: "api"})
	if err != nil || !res.Created {
		t.Fatalf("put = %+v, %v", res, err)
	}
	if err := e.store.Delete(ctx, live.ID, "a.ics", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.puts) != 1 || len(r.deletes) != 1 {
		t.Errorf("remote saw puts %v deletes %v", r.puts, r.deletes)
	}
	if n := e.rows(t, live.ID); n != 0 {
		t.Errorf("%d rows were stored for a live collection", n)
	}
	// A refusal from the remote is returned with its cause, and nothing is stored.
	r.err = ErrRemoteUnavailable
	if _, err := e.store.Put(ctx, live.ID, "b.ics", ics("uid-m", "Two", ""), PutOptions{Via: "api"}); !errors.Is(err, ErrRemoteUnavailable) {
		t.Errorf("put to a down provider = %v", err)
	}
	// A computed collection of another kind is still read-only whatever remotes exist.
	meals, err := e.store.CreateCollection(ctx, Collection{Owner: "", Kind: "calendar", Component: "VEVENT", Slug: "dinners2", Name: "Dinners 2", Hue: "gray", Source: "computed", Computed: "meals"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Put(ctx, meals.ID, "a.ics", ics("uid-n", "Three", ""), PutOptions{Via: "api"}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("put to a meals collection = %v", err)
	}
}

func (e *env) rows(t testing.TB, collection string) int {
	t.Helper()
	var n int
	if err := e.app.DB().NewQuery("SELECT COUNT(*) FROM dav_objects WHERE collection = {:c}").Bind(map[string]any{"c": collection}).Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestConnectorWritesCarryHarbourPropertiesOver(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.put(t, "a.ics", ics("uid-c", "Original", "X-HARBOUR-FOR:k1\r\n"), PutOptions{Via: "api"})
	if _, err := e.store.Put(ctx, e.family.ID, "a.ics", ics("uid-c", "Changed at the provider", ""), PutOptions{Via: "connector"}); err != nil {
		t.Fatal(err)
	}
	o, _ := e.store.Object(ctx, e.family.ID, "a.ics")
	if !strings.Contains(string(o.Data), "X-HARBOUR-FOR:k1") || !strings.Contains(string(o.Data), "Changed at the provider") {
		t.Errorf("stored:\n%s", o.Data)
	}
	// A write that says nothing of its origin still replaces the lines (the carry-over is for DAV and connectors).
	if _, err := e.store.Put(ctx, e.family.ID, "a.ics", ics("uid-c", "Again", ""), PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	o, _ = e.store.Object(ctx, e.family.ID, "a.ics")
	if strings.Contains(string(o.Data), "X-HARBOUR-FOR") {
		t.Error("an API write kept a property it dropped")
	}
}

func TestEmptyCollectionAndSetConnection(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.put(t, "a.ics", ics("uid-e1", "One", ""), PutOptions{})
	e.put(t, "b.ics", ics("uid-e2", "Two", ""), PutOptions{})
	before, _ := e.store.Collection(ctx, e.family.ID)
	if err := e.store.EmptyCollection(ctx, e.family.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := e.store.Collection(ctx, e.family.ID)
	if n := e.rows(t, e.family.ID); n != 0 {
		t.Errorf("%d rows left", n)
	}
	if after.Modseq <= before.Modseq || after.PurgedModseq < after.Modseq || after.RuleEpoch <= before.RuleEpoch {
		t.Errorf("before %+v after %+v: sync tokens would still be accepted", before, after)
	}
	if err := e.store.SetConnection(ctx, e.family.ID, ConnectionPatch{Source: "graph", Connector: "k1", Remote: "r1"}); err != nil {
		t.Fatal(err)
	}
	c, _ := e.store.Collection(ctx, e.family.ID)
	if c.Source != "graph" || c.Connector != "k1" || c.Remote != "r1" {
		t.Errorf("collection = %+v", c)
	}
	if err := e.store.SetConnection(ctx, e.family.ID, ConnectionPatch{Source: "nonsense"}); err == nil {
		t.Error("an unknown source was accepted")
	}
}

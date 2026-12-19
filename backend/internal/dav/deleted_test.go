// @file deleted_test.go
// @description A phone's DELETE of an event is a person's delete: Recently deleted keeps its text with who deleted it and "dav"; a refused DELETE keeps nothing; a restore puts it back at the same href, where the phone's GET finds it.
// Used by: go test.
package dav

import (
	"context"
	"testing"
	"time"

	"harbour/internal/calstore"
)

func TestAPhonesDeleteIsKept(t *testing.T) {
	e := newEnv(t, Config{})
	ctx := context.Background()
	path := calPath(e.jelle, "personal") + "dentist.ics"
	body := event("u-dentist", "Dentist", "20261110T090000Z", "20261110T100000Z")
	e.mustPut(&e.jelle, path, body)
	if r := e.do(&e.jelle, "DELETE", path, map[string]string{"If-Match": `"stale"`}, ""); r.Status != 412 {
		t.Fatalf("stale delete: %d", r.Status)
	}
	personal := e.collection(e.jelle.rec.Id, "calendar", "personal")
	if kept, _ := e.store.DeletedIn(ctx, []string{personal.ID}, time.Time{}, 0); len(kept) != 0 {
		t.Fatalf("a refused delete kept a copy: %d", len(kept))
	}
	if r := e.do(&e.jelle, "DELETE", path, nil, ""); r.Status != 204 {
		t.Fatalf("delete: %d", r.Status)
	}
	kept, err := e.store.DeletedIn(ctx, []string{personal.ID}, time.Time{}, 0)
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept: %v %v", kept, err)
	}
	d := kept[0]
	if d.Href != "dentist.ics" || d.UID != "u-dentist" || d.DeletedBy != e.jelle.rec.Id || d.Via != "dav" || string(d.Data) != body {
		t.Errorf("copy = %+v", d)
	}
	if _, err := e.store.Restore(ctx, d.ID, nil, calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	if g := e.do(&e.jelle, "GET", path, nil, ""); g.Status != 200 || g.String() != body {
		t.Errorf("after restore: %d\n%s", g.Status, g.Body)
	}
}

// @file source_test.go
// @description The `sourceMessage` index column follows the text on every write: a create with X-HARBOUR-SOURCE (in
// either form of the Message-ID) fills it, a write without the property empties it, a delete empties it, and BySource
// finds only live events of the messages asked for.
package calstore

import (
	"context"
	"testing"
)

func TestSourceMessageFollowsEveryWrite(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	col := func(href string) string {
		t.Helper()
		o, err := e.store.Object(ctx, e.family.ID, href)
		if err != nil {
			t.Fatal(err)
		}
		return o.Index.SourceMessage
	}
	res := e.put(t, "a.ics", ics("uid-a", "Swimming", "X-HARBOUR-SOURCE:<abc@school.example>\r\n"), PutOptions{Via: "api"})
	if got := col("a.ics"); got != "abc@school.example" {
		t.Fatalf("after create: sourceMessage = %q", got)
	}
	e.put(t, "b.ics", ics("uid-b", "Trip", "X-HARBOUR-SOURCE:def@school.example\r\n"), PutOptions{Via: "dav"})
	if got := col("b.ics"); got != "def@school.example" {
		t.Fatalf("bare form: sourceMessage = %q", got)
	}
	e.put(t, "c.ics", ics("uid-c", "Other", ""), PutOptions{})

	found, err := e.store.BySource(ctx, []string{"abc@school.example", "def@school.example", "nope@x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("BySource found %d, want 2", len(found))
	}
	if none, err := e.store.BySource(ctx, nil); err != nil || len(none) != 0 {
		t.Fatalf("BySource(nil) = %v, %v", none, err)
	}

	// A later write without the property (a client that drops it) empties the column.
	e.put(t, "a.ics", ics("uid-a", "Swimming", "LOCATION:Pool\r\n"), PutOptions{IfMatch: res.Object.ETag})
	if got := col("a.ics"); got != "" {
		t.Fatalf("after a write without the property: sourceMessage = %q", got)
	}
	// A delete empties it, and BySource no longer finds the event.
	if err := e.store.Delete(ctx, e.family.ID, "b.ics", ""); err != nil {
		t.Fatal(err)
	}
	var left string
	if err := e.app.DB().NewQuery("SELECT sourceMessage FROM dav_objects WHERE href = 'b.ics'").Row(&left); err != nil {
		t.Fatal(err)
	}
	if left != "" {
		t.Fatalf("after delete: sourceMessage = %q", left)
	}
	if found, _ := e.store.BySource(ctx, []string{"abc@school.example", "def@school.example"}); len(found) != 0 {
		t.Fatalf("BySource after the writes found %d, want 0", len(found))
	}
}

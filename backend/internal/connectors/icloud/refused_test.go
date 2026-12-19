// @file refused_test.go
// @description Against the fake DAV server: a change the server refuses with 403 (a calendar shared read-only) is set aside with a line in the history, the other changes go out, and the next check does not send it again.
// Used by: go test.
package icloud_test

import (
	"strings"
	"testing"

	"harbour/internal/calstore"
)

func TestICloudRefusedWriteIsSetAside(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	home := e.collection(id, "Home")
	e.eventually(10*1e9, "the events", func() bool { return e.objects(home) == 2 })
	fk := e.set.ICloud
	e.quiet(fk)
	fk.RefuseWrites(fk.Path("Home"), "e1.ics")
	for _, name := range []string{"e1.ics", "e2.ics"} {
		href := e.hrefOf(home, name)
		obj, err := e.store.Object(ctx, home, href)
		if err != nil {
			t.Fatal(err)
		}
		edited := strings.Replace(string(obj.Data), "END:VEVENT", "X-HARBOUR-FOR:person-1\r\nEND:VEVENT", 1)
		if _, err := e.store.Put(ctx, home, href, []byte(edited), calstore.PutOptions{Via: "api", IfMatch: obj.ETag}); err != nil {
			t.Fatal(err)
		}
	}
	e.sync(id)
	if got, _ := fk.Object(fk.Path("Home"), "e2.ics"); !strings.Contains(string(got), "X-HARBOUR-FOR:person-1") {
		t.Error("the change after the refused one did not reach the server")
	}
	if got, _ := fk.Object(fk.Path("Home"), "e1.ics"); strings.Contains(string(got), "X-HARBOUR-FOR") {
		t.Error("the refused change reached the server")
	}
	h, err := e.reg.History(id)
	if err != nil {
		t.Fatal(err)
	}
	if h[0].Result == "failed" || !strings.Contains(h[0].Note, "refused a change to") || !strings.Contains(h[0].Note, "(403)") {
		t.Errorf("history = %+v", h[0])
	}
	writes := len(fk.Writes())
	e.sync(id)
	if n := len(fk.Writes()); n != writes {
		t.Errorf("the next check wrote %d more times", n-writes)
	}
}

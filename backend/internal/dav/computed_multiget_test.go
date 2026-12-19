// @file computed_multiget_test.go
// @description A multiget on a computed collection builds the collection once, not once per href, and answers the same objects, 404s included, as before.
// Used by: go test.
package dav

import (
	"fmt"
	"strings"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/dav/davxml"
)

func TestComputedMultigetBuildsTheListOnce(t *testing.T) {
	e := newEnv(t, Config{})
	const n = 60
	var objs []calstore.ComputedObject
	base := calPath(e.jelle, "meals")
	var hrefs strings.Builder
	for i := 0; i < n; i++ {
		uid := fmt.Sprintf("meal-%02d", i)
		data := event(uid, "Dinner "+uid, "20261110T170000Z", "20261110T180000Z")
		objs = append(objs, calstore.ComputedObject{Href: uid + ".ics", UID: uid, ETag: calstore.ETagOf([]byte(data)), Data: []byte(data)})
		fmt.Fprintf(&hrefs, "<D:href>%s%s.ics</D:href>", base, uid)
	}
	e.meals.set("v1", objs...)
	hrefs.WriteString("<D:href>" + base + "ghost.ics</D:href>")

	before := e.meals.lists
	mg := `<C:calendar-multiget ` + reportNS + `><D:prop><D:getetag/><C:calendar-data/></D:prop>` + hrefs.String() + `</C:calendar-multiget>`
	m := parseMultistatus(t, e.do(&e.jelle, "REPORT", base, nil, mg))
	if len(m.Responses) != n+1 {
		t.Fatalf("%d responses, want %d", len(m.Responses), n+1)
	}
	for i := 0; i < n; i++ {
		r := m.find(fmt.Sprintf("%smeal-%02d.ics", base, i))
		if r == nil || (r.Status != 0 && r.Status != 200) || r.Props[davxml.C("calendar-data")] == nil {
			t.Fatalf("meal %d: %+v", i, r)
		}
	}
	if r := m.find(base + "ghost.ics"); r == nil || r.Status != 404 {
		t.Errorf("ghost: %+v", r)
	}
	if got := e.meals.lists - before; got != 1 {
		t.Errorf("the provider listed %d times for %d hrefs, want once", got, n+1)
	}
}

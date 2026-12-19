// @file dav_test.go
// @description The core round trips of the DAV server, run by `go test ./...` so `make check` covers DAV without the davint tag: discovery, sign-in, PUT/GET/DELETE, PROPFIND, the reports and sync tokens.
// Used by: go test.
//
// The full conformance suite (go-webdav clients, every precondition, paging, redaction, limits) is in the files with the
// davint tag and runs in `make dav-test`.
package dav

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"harbour/internal/dav/davxml"
)

func TestDiscoveryAndSignIn(t *testing.T) {
	e := newEnv(t, Config{})
	for _, p := range []string{"/.well-known/caldav", "/.well-known/carddav"} {
		for _, m := range []string{"GET", "PROPFIND"} {
			r := e.doOpt(m, p, rqOpt{noAuth: true})
			if r.Status != http.StatusMovedPermanently || r.Header.Get("Location") != "/dav/" {
				t.Fatalf("%s %s: %d %q", m, p, r.Status, r.Header.Get("Location"))
			}
		}
	}
	r := e.doOpt("PROPFIND", "/dav/", rqOpt{noAuth: true})
	if r.Status != 401 || r.Header.Get("WWW-Authenticate") != `Basic realm="Harbour", charset="UTF-8"` {
		t.Fatalf("anonymous: %d %q", r.Status, r.Header.Get("WWW-Authenticate"))
	}
	r = e.doOpt("PROPFIND", "/dav/", rqOpt{user: &e.jelle, pass: "wrong"})
	if r.Status != 401 {
		t.Fatalf("wrong password: %d", r.Status)
	}
	// "/" answers as /dav/ for PROPFIND.
	r = e.do(&e.jelle, "PROPFIND", "/", map[string]string{"Depth": "0"}, propfindBody("D:current-user-principal"))
	ms := parseMultistatus(t, r)
	got := ms.Responses[0].Props[davxml.D("current-user-principal")].Child(davxml.D("href")).Content()
	if got != "/dav/principals/"+e.jelle.rec.Id+"/" {
		t.Fatalf("principal %q", got)
	}
	// Principal, then both homes.
	r = e.do(&e.jelle, "PROPFIND", got, map[string]string{"Depth": "0"}, propfindBody("C:calendar-home-set", "CR:addressbook-home-set", "D:displayname"))
	ms = parseMultistatus(t, r)
	p := ms.Responses[0].Props
	if p[davxml.C("calendar-home-set")].Child(davxml.D("href")).Content() != "/dav/calendars/"+e.jelle.rec.Id+"/" ||
		p[davxml.CR("addressbook-home-set")].Child(davxml.D("href")).Content() != "/dav/addressbooks/"+e.jelle.rec.Id+"/" ||
		p[davxml.D("displayname")].Content() != "Jelle" {
		t.Fatalf("principal props %v", ms.Responses[0])
	}
}

func TestHomeListsVisibleCollections(t *testing.T) {
	e := newEnv(t, Config{})
	r := e.do(&e.jelle, "PROPFIND", "/dav/calendars/"+e.jelle.rec.Id+"/", map[string]string{"Depth": "1"}, propfindBody("D:resourcetype", "D:displayname"))
	ms := parseMultistatus(t, r)
	want := map[string]bool{"personal": false, "family": false, "meals": false, "birthdays": false}
	for _, h := range ms.hrefs() {
		for k := range want {
			if h == calPath(e.jelle, k) {
				want[k] = true
			}
		}
	}
	for k, ok := range want {
		if !ok {
			t.Fatalf("collection %s missing from %v", k, ms.hrefs())
		}
	}
	// Harbour serves events only: no task list is in the home, and a calendar advertises VEVENT alone.
	for _, h := range ms.hrefs() {
		if strings.HasSuffix(h, "/groceries/") || strings.HasSuffix(h, "/chores/") {
			t.Errorf("a task list is served: %s", h)
		}
	}
	r = e.do(&e.jelle, "PROPFIND", calPath(e.jelle, "family"), map[string]string{"Depth": "0"}, propfindBody("C:supported-calendar-component-set"))
	if b := r.String(); !strings.Contains(b, `name="VEVENT"`) || strings.Contains(b, "VTODO") {
		t.Errorf("component set: %s", b)
	}
	// Another person's home is a 404.
	r = e.do(&e.jelle, "PROPFIND", "/dav/calendars/"+e.mila.rec.Id+"/", map[string]string{"Depth": "0"}, "")
	if r.Status != 404 {
		t.Fatalf("other home: %d", r.Status)
	}
}

func TestPutGetDeleteRoundTrip(t *testing.T) {
	e := newEnv(t, Config{})
	path := calPath(e.jelle, "personal") + "dentist.ics"
	body := event("u-dentist", "Dentist", "20261110T090000Z", "20261110T100000Z")

	r := e.put(&e.jelle, path, body, map[string]string{"If-None-Match": "*"})
	if r.Status != 201 || r.Header.Get("ETag") == "" {
		t.Fatalf("create: %d etag=%q %s", r.Status, r.Header.Get("ETag"), r.Body)
	}
	etag := r.Header.Get("ETag")
	if r := e.put(&e.jelle, path, body, map[string]string{"If-None-Match": "*"}); r.Status != 412 {
		t.Fatalf("second create: %d", r.Status)
	}
	g := e.do(&e.jelle, "GET", path, nil, "")
	if g.Status != 200 || g.String() != body || g.Header.Get("ETag") != etag {
		t.Fatalf("get: %d etag=%q\n%s", g.Status, g.Header.Get("ETag"), g.Body)
	}
	// An unchanged PUT writes nothing and answers 204 with the same ETag.
	r = e.put(&e.jelle, path, body, nil)
	if r.Status != 204 || r.Header.Get("ETag") != etag {
		t.Fatalf("unchanged: %d %q", r.Status, r.Header.Get("ETag"))
	}
	// A changed PUT with a stale If-Match fails; with the current one it succeeds and the ETag moves.
	changed := strings.Replace(body, "Dentist", "Dentist (moved)", 1)
	if r := e.put(&e.jelle, path, changed, map[string]string{"If-Match": `"nope"`}); r.Status != 412 {
		t.Fatalf("stale If-Match: %d", r.Status)
	}
	r = e.put(&e.jelle, path, changed, map[string]string{"If-Match": etag})
	if r.Status != 204 || r.Header.Get("ETag") == "" || r.Header.Get("ETag") == etag {
		t.Fatalf("update: %d %q", r.Status, r.Header.Get("ETag"))
	}
	if r := e.do(&e.jelle, "DELETE", path, map[string]string{"If-Match": etag}, ""); r.Status != 412 {
		t.Fatalf("delete with stale If-Match: %d", r.Status)
	}
	if r := e.do(&e.jelle, "DELETE", path, nil, ""); r.Status != 204 {
		t.Fatalf("delete: %d", r.Status)
	}
	if r := e.do(&e.jelle, "GET", path, nil, ""); r.Status != 404 {
		t.Fatalf("get after delete: %d", r.Status)
	}
	if r := e.do(&e.jelle, "DELETE", path, nil, ""); r.Status != 404 {
		t.Fatalf("second delete: %d", r.Status)
	}
}

func TestPutRefusals(t *testing.T) {
	e := newEnv(t, Config{})
	base := calPath(e.jelle, "personal")
	body := event("u1", "One", "20261110T090000Z", "20261110T100000Z")
	e.mustPut(&e.jelle, base+"a.ics", body)

	cases := []struct {
		name, path, body, ct string
		want                 int
		pre                  string
	}{
		{"media type", base + "b.ics", body, "text/plain", 403, "supported-calendar-data"},
		{"garbage", base + "c.ics", "not a calendar", "text/calendar", 403, "valid-calendar-data"},
		{"uid conflict", base + "d.ics", body, "text/calendar", 403, "no-uid-conflict"},
		{"VTODO in a calendar of events", base + "e.ics", strings.ReplaceAll(strings.ReplaceAll(event("u2", "T", "20261110T090000Z", "20261110T100000Z"), "VEVENT", "VTODO"), "DTEND:20261110T100000Z\r\n", ""), "text/calendar", 403, "supported-calendar-component"},
		{"METHOD", base + "f.ics", strings.Replace(event("u3", "M", "20261110T090000Z", "20261110T100000Z"), "VERSION:2.0", "VERSION:2.0\r\nMETHOD:REQUEST", 1), "text/calendar", 403, "valid-calendar-object-resource"},
		{"changed UID", base + "a.ics", strings.Replace(body, "UID:u1", "UID:other", 1), "text/calendar", 403, "valid-calendar-object-resource"},
		{"too large", base + "g.ics", event("u4", strings.Repeat("x", 1<<20), "20261110T090000Z", "20261110T100000Z"), "text/calendar", 403, "max-resource-size"},
		{"computed", calPath(e.jelle, "meals") + "h.ics", body, "text/calendar", 403, "need-privileges"},
	}
	for _, c := range cases {
		r := e.put(&e.jelle, c.path, c.body, map[string]string{"Content-Type": c.ct})
		if r.Status != c.want || !strings.Contains(r.String(), c.pre) {
			t.Errorf("%s: %d\n%s", c.name, r.Status, r.Body)
		}
	}
	// An adult writes the Family calendar.
	if r := e.put(&e.mila, calPath(e.mila, "family")+"x.ics", event("u5", "Adult", "20261110T090000Z", "20261110T100000Z"), nil); r.Status != 201 {
		t.Errorf("adult writes family: %d", r.Status)
	}
}

func TestCarryOverAndLineEndingsLeaveOutTheETag(t *testing.T) {
	e := newEnv(t, Config{})
	path := calPath(e.jelle, "personal") + "sticky.ics"
	withLine := event("u-sticky", "School run", "20261110T080000Z", "20261110T083000Z", "X-HARBOUR-BRING:list1")
	e.mustPut(&e.jelle, path, withLine)
	// A phone saves the event without the line it does not know.
	r := e.put(&e.jelle, path, event("u-sticky", "School run!", "20261110T080000Z", "20261110T083000Z"), nil)
	if r.Status != 204 {
		t.Fatalf("status %d", r.Status)
	}
	if r.Header.Get("ETag") != "" {
		t.Fatalf("ETag %q sent after a carry-over", r.Header.Get("ETag"))
	}
	g := e.do(&e.jelle, "GET", path, nil, "")
	if !strings.Contains(g.String(), "X-HARBOUR-BRING:list1") || !strings.Contains(g.String(), "School run!") {
		t.Fatalf("carry-over lost: %s", g.Body)
	}
	// Bare LF is stored as CRLF, so the bytes differ and no ETag is sent either.
	lf := strings.ReplaceAll(event("u-lf", "LF", "20261110T080000Z", "20261110T083000Z"), "\r\n", "\n")
	r = e.put(&e.jelle, calPath(e.jelle, "personal")+"lf.ics", lf, nil)
	if r.Status != 201 || r.Header.Get("ETag") != "" {
		t.Fatalf("bare LF: %d etag=%q", r.Status, r.Header.Get("ETag"))
	}
	g = e.do(&e.jelle, "GET", calPath(e.jelle, "personal")+"lf.ics", nil, "")
	if strings.Contains(strings.ReplaceAll(g.String(), "\r\n", ""), "\n") {
		t.Fatal("stored with bare LF")
	}
}

func TestSyncCollectionFromEmptyThenIncremental(t *testing.T) {
	e := newEnv(t, Config{})
	base := calPath(e.jelle, "personal")
	e.mustPut(&e.jelle, base+"a.ics", event("ua", "A", "20261110T090000Z", "20261110T100000Z"))
	e.mustPut(&e.jelle, base+"b.ics", event("ub", "B", "20261111T090000Z", "20261111T100000Z"))

	sync := func(token string) *multistatus {
		body := `<D:sync-collection ` + reportNS + `><D:sync-token>` + token + `</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`
		return parseMultistatus(t, e.do(&e.jelle, "REPORT", base, nil, body))
	}
	first := sync("")
	if len(first.Responses) != 2 || first.SyncToken == "" {
		t.Fatalf("initial: %v token=%q", first.hrefs(), first.SyncToken)
	}
	again := sync(first.SyncToken)
	if len(again.Responses) != 0 {
		t.Fatalf("nothing changed: %v", again.hrefs())
	}
	e.mustPut(&e.jelle, base+"a.ics", event("ua", "A2", "20261110T090000Z", "20261110T100000Z"))
	if r := e.do(&e.jelle, "DELETE", base+"b.ics", nil, ""); r.Status != 204 {
		t.Fatal(r.Status)
	}
	inc := sync(again.SyncToken)
	if len(inc.Responses) != 2 {
		t.Fatalf("incremental: %v", inc.hrefs())
	}
	if r := inc.find(base + "a.ics"); r == nil || r.Props[davxml.D("getetag")] == nil {
		t.Fatalf("changed object missing: %v", inc.hrefs())
	}
	if r := inc.find(base + "b.ics"); r == nil || r.Status != 404 {
		t.Fatalf("tombstone missing: %+v", inc.Responses)
	}
	// A token of another collection is refused with valid-sync-token.
	bad := e.do(&e.jelle, "REPORT", base, nil, `<D:sync-collection `+reportNS+`><D:sync-token>urn:harbour:sync:other:1.0</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`)
	if bad.Status != 403 || !strings.Contains(bad.String(), "valid-sync-token") {
		t.Fatalf("bad token: %d %s", bad.Status, bad.Body)
	}
}

func TestCalendarQueryAndMultiget(t *testing.T) {
	e := newEnv(t, Config{})
	base := calPath(e.jelle, "personal")
	e.mustPut(&e.jelle, base+"weekly.ics", event("uw", "Weekly", "20261102T080000Z", "20261102T090000Z", "RRULE:FREQ=WEEKLY;COUNT=4"))
	e.mustPut(&e.jelle, base+"once.ics", event("uo", "Once", "20261201T080000Z", "20261201T090000Z"))

	q := func(start, end string) *multistatus {
		body := `<C:calendar-query ` + reportNS + `><D:prop><D:getetag/><C:calendar-data/></D:prop><C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VEVENT"><C:time-range start="` + start + `" end="` + end + `"/></C:comp-filter></C:comp-filter></C:filter></C:calendar-query>`
		return parseMultistatus(t, e.do(&e.jelle, "REPORT", base, nil, body))
	}
	// The third occurrence of the weekly event falls on 16 November.
	ms := q("20261116T000000Z", "20261117T000000Z")
	if len(ms.Responses) != 1 || ms.Responses[0].Href != base+"weekly.ics" {
		t.Fatalf("recurring match: %v", ms.hrefs())
	}
	if !strings.Contains(ms.Responses[0].Props[davxml.C("calendar-data")].Text, "SUMMARY:Weekly") {
		t.Fatal("calendar-data missing")
	}
	// After the fourth occurrence (23 November) nothing recurs; the single event is in December.
	if ms := q("20261124T000000Z", "20261130T000000Z"); len(ms.Responses) != 0 {
		t.Fatalf("after the series: %v", ms.hrefs())
	}
	if ms := q("20261201T000000Z", "20261202T000000Z"); len(ms.Responses) != 1 || ms.Responses[0].Href != base+"once.ics" {
		t.Fatalf("single: %v", ms.hrefs())
	}

	mg := `<C:calendar-multiget ` + reportNS + `><D:prop><D:getetag/><C:calendar-data/></D:prop><D:href>` + base + `once.ics</D:href><D:href>` + base + `ghost.ics</D:href></C:calendar-multiget>`
	m := parseMultistatus(t, e.do(&e.jelle, "REPORT", base, nil, mg))
	if r := m.find(base + "once.ics"); r == nil || r.Props[davxml.C("calendar-data")] == nil {
		t.Fatalf("multiget: %+v", m.Responses)
	}
	if r := m.find(base + "ghost.ics"); r == nil || r.Status != 404 {
		t.Fatalf("multiget 404: %+v", m.Responses)
	}
}

func TestVCardRoundTripAndNegotiation(t *testing.T) {
	e := newEnv(t, Config{})
	base := bookPath(e.jelle, "family-book")
	c4 := strings.Join([]string{"BEGIN:VCARD", "VERSION:4.0", "UID:c-oma", "FN:Oma Rie", "KIND:group", "MEMBER:urn:uuid:m1", "END:VCARD"}, "\r\n") + "\r\n"
	e.mustPut(&e.jelle, base+"oma.vcf", c4)

	g := e.do(&e.jelle, "GET", base+"oma.vcf", nil, "")
	if !strings.Contains(g.String(), "VERSION:3.0") || !strings.Contains(g.String(), "X-ADDRESSBOOKSERVER-KIND:group") {
		t.Fatalf("default is 3.0: %s", g.Body)
	}
	g = e.do(&e.jelle, "GET", base+"oma.vcf", map[string]string{"Accept": "text/vcard; version=4.0"}, "")
	if g.String() != c4 {
		t.Fatalf("4.0 as stored: %s", g.Body)
	}
	body := `<CR:addressbook-multiget ` + reportNS + `><D:prop><D:getetag/><CR:address-data content-type="text/vcard" version="4.0"/></D:prop><D:href>` + base + `oma.vcf</D:href></CR:addressbook-multiget>`
	ms := parseMultistatus(t, e.do(&e.jelle, "REPORT", base, nil, body))
	if r := ms.find(base + "oma.vcf"); r == nil || !strings.Contains(r.Props[davxml.CR("address-data")].Text, "VERSION:4.0") {
		t.Fatalf("multiget 4.0: %+v", ms.Responses)
	}
}

func TestDavxmlRoundTrip(t *testing.T) {
	in := `<a:x xmlns:a="urn:example" a:k="v&amp;w"><a:y>text &lt;1&gt;</a:y><z xmlns="DAV:"/></a:x>`
	e, err := davxml.ParseBytes([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	out := davxml.Marshal(e)
	e2, err := davxml.ParseBytes([]byte(out))
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if e2.Child(davxml.Name{Space: "urn:example", Local: "y"}).Text != "text <1>" || e2.Attrs[0].Value != "v&w" || e2.Child(davxml.D("z")) == nil {
		t.Fatalf("round trip: %s", out)
	}
	if _, err := davxml.ParseBytes([]byte("<a><b></a>")); err == nil {
		t.Fatal("malformed XML accepted")
	}
}

// A zone's transitions are found by a bounded scan. This once looped without end (and grew to gigabytes) because
// Time.ZoneBounds went backwards on dates past the zone table.
func TestVTimezoneTerminatesForEveryKindOfZone(t *testing.T) {
	for zone, want := range map[string]string{"Europe/Amsterdam": "TZOFFSETTO:+0200", "America/New_York": "TZOFFSETTO:-0400", "Australia/Sydney": "TZOFFSETTO:+1100", "UTC": "TZOFFSETTO:+0000", "Asia/Kolkata": "TZOFFSETTO:+0530"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan string, 1)
		go func() { done <- vtimezoneCalendar(loc) }()
		select {
		case got := <-done:
			if !strings.Contains(got, "TZID:"+zone) || !strings.Contains(got, want) || len(got) > 20000 {
				t.Errorf("%s: %d bytes, missing %s", zone, len(got), want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: vtimezoneCalendar does not stop", zone)
		}
	}
}

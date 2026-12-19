//go:build davint

// @file int_visibility_test.go
// @description Conformance, part 4: what a second viewer sees of someone else's calendar over DAV, with the real visibility service: the collection's name and privileges, redacted objects and their ETags, a left-out override, sync tokens across a rule change, and the hidden case.
// Used by: `go test -tags davint ./internal/dav/...` (make dav-test). The matrix rows for every exit are in internal/server.
package dav

import (
	"strings"
	"testing"

	"harbour/internal/dav/davxml"
	"harbour/internal/visibility"
)

func TestIntOtherPeoplesCalendars(t *testing.T) {
	e := newEnv(t, Config{})
	jp := e.collection(e.jelle.rec.Id, "calendar", "personal")
	seg := "_" + e.jelle.rec.Id + "_personal"
	mhome := "/dav/calendars/" + e.mila.rec.Id + "/"
	path := mhome + seg + "/"

	secret := event("us", "T-secret", "20261110T090000Z", "20261110T100000Z", "LOCATION:L-secret", "DESCRIPTION:N-secret", "BEGIN:VALARM", "ACTION:DISPLAY", "DESCRIPTION:A-secret", "TRIGGER:-PT5M", "END:VALARM")
	e.mustPut(&e.jelle, calPath(e.jelle, "personal")+"s.ics", secret)
	own := e.do(&e.jelle, "GET", calPath(e.jelle, "personal")+"s.ics", nil, "").Header.Get("ETag")

	// Not shared: hidden. The collection is not listed and its path is a 404.
	e.setLevel(jp, e.mila.rec, visibility.Hidden)
	ms := parseMultistatus(t, e.do(&e.mila, "PROPFIND", mhome, map[string]string{"Depth": "1"}, propfindBody("D:displayname")))
	for _, h := range ms.hrefs() {
		if strings.Contains(h, seg) {
			t.Fatalf("a hidden calendar is listed: %s", h)
		}
	}
	for _, m := range []string{"PROPFIND", "GET", "PUT", "DELETE"} {
		if r := e.do(&e.mila, m, path+"s.ics", map[string]string{"Depth": "0"}, ""); r.Status != 404 {
			t.Errorf("%s on a hidden calendar: %d", m, r.Status)
		}
	}
	if r := e.report(&e.mila, path, calQuery(`<D:getetag/>`, "")); r.Status != 404 {
		t.Errorf("REPORT on a hidden calendar: %d", r.Status)
	}

	// Busy: listed read-only under "<Owner> · <name>"; objects are times and "Busy".
	e.setLevel(jp, e.mila.rec, visibility.Busy)
	c := propOK(t, e, &e.mila, path, "0", []string{"D:displayname", "D:current-user-privilege-set", "D:owner"})
	if c.Props[davxml.D("displayname")].Text != "Jelle · Personal" || c.Props[davxml.D("owner")].Child(davxml.D("href")).Content() != "/dav/principals/"+e.jelle.rec.Id+"/" {
		t.Fatalf("name or owner: %+v", c.Props)
	}
	if p := privileges(c.Props[davxml.D("current-user-privilege-set")]); p["write"] || p["bind"] || !p["read"] {
		t.Fatalf("privileges %v", p)
	}
	g := e.do(&e.mila, "GET", path+"s.ics", nil, "")
	if g.Status != 200 || !strings.Contains(g.String(), "SUMMARY:Busy") || !strings.Contains(g.String(), "DTSTART:20261110T090000Z") {
		t.Fatalf("busy GET: %d %s", g.Status, g.Body)
	}
	for _, leak := range []string{"T-secret", "L-secret", "N-secret", "A-secret", "VALARM", "LOCATION"} {
		if strings.Contains(g.String(), leak) {
			t.Errorf("busy view leaks %s", leak)
		}
	}
	redacted := g.Header.Get("ETag")
	if redacted == "" || redacted == own {
		t.Fatalf("the redacted copy needs its own ETag: %q vs %q", redacted, own)
	}
	if r := e.put(&e.mila, path+"s.ics", secret, nil); r.Status != 403 {
		t.Errorf("write to a read-only calendar: %d", r.Status)
	}
	if r := e.do(&e.mila, "DELETE", path+"s.ics", nil, ""); r.Status != 403 {
		t.Errorf("delete in a read-only calendar: %d", r.Status)
	}
	// Free-busy and a text search see only what the viewer sees.
	fb := e.report(&e.mila, path, `<C:free-busy-query `+reportNS+`><C:time-range start="20261110T000000Z" end="20261111T000000Z"/></C:free-busy-query>`)
	if !strings.Contains(fb.String(), "FREEBUSY;FBTYPE=BUSY:20261110T090000Z/20261110T100000Z") {
		t.Errorf("free-busy: %s", fb.Body)
	}
	q := e.report(&e.mila, path, calQuery(`<D:getetag/>`, vevent(`<C:prop-filter name="SUMMARY"><C:text-match>secret</C:text-match></C:prop-filter>`)))
	if ms := parseMultistatus(t, q); len(ms.Responses) != 0 {
		t.Errorf("a search found a title that Busy hides: %v", ms.hrefs())
	}

	// A rule change makes old sync tokens invalid, and the new level shows in a full resync with new ETags.
	tok := parseMultistatus(t, e.do(&e.mila, "REPORT", path, nil, syncBody("", 0))).SyncToken
	e.setLevel(jp, e.mila.rec, visibility.Titles)
	if r := e.do(&e.mila, "REPORT", path, nil, syncBody(tok, 0)); r.Status != 403 || !strings.Contains(r.String(), "valid-sync-token") {
		t.Fatalf("token across a rule change: %d", r.Status)
	}
	g = e.do(&e.mila, "GET", path+"s.ics", nil, "")
	if !strings.Contains(g.String(), "T-secret") || strings.Contains(g.String(), "L-secret") || g.Header.Get("ETag") == redacted {
		t.Fatalf("titles view: %s etag=%s", g.Body, g.Header.Get("ETag"))
	}

	// An override that is private is left out when the calendar has leave-out on: the master gets an EXDATE for it.
	series := strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//T//EN", "BEGIN:VEVENT", "UID:ser", "DTSTAMP:20261101T100000Z", "DTSTART:20261110T080000Z", "DTEND:20261110T083000Z", "RRULE:FREQ=WEEKLY", "SUMMARY:T-series",
		"END:VEVENT", "BEGIN:VEVENT", "UID:ser", "DTSTAMP:20261101T100000Z", "RECURRENCE-ID:20261117T080000Z", "DTSTART:20261117T100000Z", "DTEND:20261117T103000Z", "SUMMARY:T-private-override", "CLASS:PRIVATE", "END:VEVENT", "END:VCALENDAR", ""}, "\r\n")
	e.mustPut(&e.jelle, calPath(e.jelle, "personal")+"series.ics", series)
	yes := true
	if err := e.vis.SetRules(t.Context(), jp.ID, nil, &yes); err != nil {
		t.Fatal(err)
	}
	g = e.do(&e.mila, "GET", path+"series.ics", nil, "")
	if !strings.Contains(g.String(), "T-series") || strings.Contains(g.String(), "T-private-override") || !strings.Contains(g.String(), "EXDATE:20261117T080000Z") {
		t.Fatalf("left-out override:\n%s", g.Body)
	}
	// The owner still sees the override.
	if own := e.do(&e.jelle, "GET", calPath(e.jelle, "personal")+"series.ics", nil, ""); !strings.Contains(own.String(), "T-private-override") {
		t.Fatal("the owner lost the override")
	}
	// An event that leave-out hides is a 404 for the viewer and a tombstone in their incremental sync.
	e.mustPut(&e.jelle, calPath(e.jelle, "personal")+"free.ics", event("uf", "T-free", "20261111T090000Z", "20261111T100000Z"))
	before := parseMultistatus(t, e.do(&e.mila, "REPORT", path, nil, syncBody("", 0)))
	if before.find(path+"free.ics") == nil {
		t.Fatalf("a visible event is missing: %v", before.hrefs())
	}
	e.mustPut(&e.jelle, calPath(e.jelle, "personal")+"free.ics", event("uf", "T-free", "20261111T090000Z", "20261111T100000Z", "TRANSP:TRANSPARENT"))
	inc := parseMultistatus(t, e.do(&e.mila, "REPORT", path, nil, syncBody(before.SyncToken, 0)))
	if r := inc.find(path + "free.ics"); r == nil || r.Status != 404 {
		t.Fatalf("a left-out event must be reported as gone: %+v", inc.Responses)
	}
	if r := e.do(&e.mila, "GET", path+"free.ics", nil, ""); r.Status != 404 {
		t.Fatalf("left-out GET: %d", r.Status)
	}
}

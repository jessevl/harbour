//go:build davint

// @file int_reports_test.go
// @description Conformance, part 3: the reports. calendar-query over recurring events, filters, expand, both multigets, free-busy-query, addressbook-query, sync-collection (paging, tombstones, stale tokens), computed collections and the principal reports.
// Used by: `go test -tags davint ./internal/dav/...` (make dav-test).
package dav

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/dav/davxml"
)

func (e *env) report(p *person, path, body string) *resp {
	return e.do(p, "REPORT", path, nil, body)
}

func calQuery(props, filter string) string {
	return `<C:calendar-query ` + reportNS + `><D:prop>` + props + `</D:prop><C:filter><C:comp-filter name="VCALENDAR">` + filter + `</C:comp-filter></C:filter></C:calendar-query>`
}

func vevent(inner string) string { return `<C:comp-filter name="VEVENT">` + inner + `</C:comp-filter>` }

func rng(start, end string) string {
	return `<C:time-range start="` + start + `" end="` + end + `"/>`
}

func TestIntCalendarQueryRecurrenceAndFilters(t *testing.T) {
	e := newEnv(t, Config{})
	j, base := &e.jelle, calPath(e.jelle, "personal")
	// Weekly on Mondays from 2 Nov 2026 (Amsterdam), with 9 Nov skipped and 16 Nov moved to 17 Nov by an override.
	weekly := strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//T//EN", "BEGIN:VEVENT", "UID:w", "DTSTAMP:20261101T100000Z",
		"DTSTART;TZID=Europe/Amsterdam:20261102T090000", "DTEND;TZID=Europe/Amsterdam:20261102T100000", "RRULE:FREQ=WEEKLY;COUNT=5", "EXDATE;TZID=Europe/Amsterdam:20261109T090000", "SUMMARY:Standup",
		"END:VEVENT", "BEGIN:VEVENT", "UID:w", "DTSTAMP:20261101T100000Z", "RECURRENCE-ID;TZID=Europe/Amsterdam:20261116T090000", "DTSTART;TZID=Europe/Amsterdam:20261117T150000",
		"DTEND;TZID=Europe/Amsterdam:20261117T160000", "SUMMARY:Standup (moved)", "END:VEVENT", "END:VCALENDAR", ""}, "\r\n")
	e.mustPut(j, base+"weekly.ics", weekly)
	e.mustPut(j, base+"allday.ics", strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//T//EN", "BEGIN:VEVENT", "UID:ad", "DTSTAMP:20261101T100000Z",
		"DTSTART;VALUE=DATE:20261105", "DTEND;VALUE=DATE:20261106", "SUMMARY:Sinterklaas", "CATEGORIES:holiday", "ATTENDEE;PARTSTAT=ACCEPTED:mailto:a@x.org", "END:VEVENT", "END:VCALENDAR", ""}, "\r\n"))
	e.mustPut(j, base+"float.ics", strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//T//EN", "BEGIN:VEVENT", "UID:fl", "DTSTAMP:20261101T100000Z",
		"DTSTART:20261106T120000", "DTEND:20261106T130000", "SUMMARY:Lunch", "BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT10M", "DESCRIPTION:x", "END:VALARM", "END:VEVENT", "END:VCALENDAR", ""}, "\r\n"))

	names := func(ms *multistatus) string {
		var out []string
		for _, h := range ms.hrefs() {
			out = append(out, strings.TrimPrefix(h, base))
		}
		return strings.Join(out, ",")
	}
	q := func(filter string) string {
		return names(parseMultistatus(t, e.report(j, base, calQuery(`<D:getetag/>`, filter))))
	}
	cases := []struct{ name, filter, want string }{
		{"first Monday", vevent(rng("20261102T000000Z", "20261103T000000Z")), "weekly.ics"},
		{"the skipped Monday", vevent(rng("20261109T000000Z", "20261110T000000Z")), ""},
		{"the moved instance on its new day", vevent(rng("20261117T000000Z", "20261118T000000Z")), "weekly.ics"},
		{"the old day of the moved instance", vevent(rng("20261116T000000Z", "20261117T000000Z")), ""},
		{"after COUNT", vevent(rng("20261207T000000Z", "20261231T000000Z")), ""},
		{"the last one", vevent(rng("20261130T000000Z", "20261201T000000Z")), "weekly.ics"},
		{"all-day", vevent(rng("20261105T000000Z", "20261105T230000Z")), "allday.ics"},
		{"floating", vevent(rng("20261106T100000Z", "20261106T130000Z")), "float.ics"},
		{"week", vevent(rng("20261102T000000Z", "20261109T000000Z")), "allday.ics,float.ics,weekly.ics"},
		{"text contains, ascii case", vevent(`<C:prop-filter name="SUMMARY"><C:text-match collation="i;ascii-casemap">STANDUP</C:text-match></C:prop-filter>`), "weekly.ics"},
		{"text equals via negate", vevent(`<C:prop-filter name="SUMMARY"><C:text-match negate-condition="yes">stand</C:text-match></C:prop-filter>`), "allday.ics,float.ics"},
		{"unicode casemap", vevent(`<C:prop-filter name="SUMMARY"><C:text-match collation="i;unicode-casemap">SINTERKLAAS</C:text-match></C:prop-filter>`), "allday.ics"},
		{"octet is case-sensitive", vevent(`<C:prop-filter name="SUMMARY"><C:text-match collation="i;octet">sinterklaas</C:text-match></C:prop-filter>`), ""},
		{"is-not-defined", vevent(`<C:prop-filter name="CATEGORIES"><C:is-not-defined/></C:prop-filter>`), "float.ics,weekly.ics"},
		{"param-filter", vevent(`<C:prop-filter name="ATTENDEE"><C:param-filter name="PARTSTAT"><C:text-match>accepted</C:text-match></C:param-filter></C:prop-filter>`), "allday.ics"},
		{"param is-not-defined", vevent(`<C:prop-filter name="ATTENDEE"><C:param-filter name="ROLE"><C:is-not-defined/></C:param-filter></C:prop-filter>`), "allday.ics"},
		{"sub-component", vevent(`<C:comp-filter name="VALARM"/>`), "float.ics"},
		{"no sub-component", vevent(`<C:comp-filter name="VALARM"><C:is-not-defined/></C:comp-filter>`), "allday.ics,weekly.ics"},
		{"everything", vevent(""), "allday.ics,float.ics,weekly.ics"},
		{"property time-range", vevent(`<C:prop-filter name="DTSTART">` + rng("20261105T000000Z", "20261107T000000Z") + `</C:prop-filter>`), "float.ics"},
	}
	for _, c := range cases {
		if got := q(c.filter); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// calendar-data comes back whole; a moved override is reachable through its master's href.
	ms := parseMultistatus(t, e.report(j, base, calQuery(`<C:calendar-data/>`, vevent(rng("20261117T000000Z", "20261118T000000Z")))))
	if d := ms.Responses[0].Props[davxml.C("calendar-data")].Text; d != weekly {
		t.Fatalf("calendar-data differs from the stored text:\n%s", d)
	}
	// Redundant or odd requests.
	if r := e.report(j, base, `<C:calendar-query `+reportNS+`><D:prop><D:getetag/></D:prop></C:calendar-query>`); r.Status != 207 {
		t.Errorf("no filter: %d", r.Status)
	}
	if r := e.report(j, base, calQuery(`<D:getetag/>`, `<C:comp-filter name="VEVENT"><C:time-range start="nonsense"/></C:comp-filter>`)); r.Status != 400 {
		t.Errorf("bad time-range: %d", r.Status)
	}
	if r := e.report(j, bookPath(e.jelle, "contacts"), calQuery(`<D:getetag/>`, "")); r.Status != 403 || !strings.Contains(r.String(), "supported-report") {
		t.Errorf("calendar-query on a book: %d", r.Status)
	}
	if r := e.report(j, base, `<D:version-tree xmlns:D="DAV:"/>`); r.Status != 403 || !strings.Contains(r.String(), "supported-report") {
		t.Errorf("unknown report: %d %s", r.Status, r.Body)
	}
}

func TestIntExpand(t *testing.T) {
	e := newEnv(t, Config{})
	j, base := &e.jelle, calPath(e.jelle, "personal")
	e.mustPut(j, base+"d.ics", event("ud", "Daily", "20261102T090000Z", "20261102T093000Z", "RRULE:FREQ=DAILY", "X-HARBOUR-NOTE:keep"))
	body := `<C:calendar-query ` + reportNS + `><D:prop><C:calendar-data><C:expand start="20261110T000000Z" end="20261113T000000Z"/></C:calendar-data></D:prop>
		<C:filter><C:comp-filter name="VCALENDAR">` + vevent(rng("20261110T000000Z", "20261113T000000Z")) + `</C:comp-filter></C:filter></C:calendar-query>`
	ms := parseMultistatus(t, e.report(j, base, body))
	data := ms.Responses[0].Props[davxml.C("calendar-data")].Text
	if n := strings.Count(data, "BEGIN:VEVENT"); n != 3 {
		t.Fatalf("%d instances:\n%s", n, data)
	}
	for _, want := range []string{"DTSTART:20261110T090000Z", "DTEND:20261110T093000Z", "RECURRENCE-ID:20261111T090000Z", "SUMMARY:Daily"} {
		if !strings.Contains(data, want) {
			t.Errorf("missing %q in\n%s", want, data)
		}
	}
	if strings.Contains(data, "RRULE") {
		t.Error("RRULE in an expansion")
	}
	// An endless daily rule over a huge range is cut at 1,000 instances per object and still answers 207.
	huge := strings.Replace(body, `end="20261113T000000Z"/></C:calendar-data>`, `end="21001231T000000Z"/></C:calendar-data>`, 1)
	ms = parseMultistatus(t, e.report(j, base, huge))
	if n := strings.Count(ms.Responses[0].Props[davxml.C("calendar-data")].Text, "BEGIN:VEVENT"); n != 1000 {
		t.Fatalf("cap: %d instances", n)
	}
	if r := e.report(j, base, strings.Replace(body, `start="20261110T000000Z" end="20261113T000000Z"/></C:calendar-data>`, `/></C:calendar-data>`, 1)); r.Status != 400 {
		t.Errorf("expand without a range: %d", r.Status)
	}
}

func TestIntMultigets(t *testing.T) {
	e := newEnv(t, Config{})
	j, base := &e.jelle, calPath(e.jelle, "personal")
	e.mustPut(j, base+"a b.ics", event("ua", "A", "20261110T090000Z", "20261110T100000Z"))
	e.mustPut(j, calPath(e.jelle, "family")+"f.ics", event("uf", "F", "20261110T090000Z", "20261110T100000Z"))
	href := func(h string) string { return "<D:href>" + h + "</D:href>" }
	body := func(hrefs ...string) string {
		return `<C:calendar-multiget ` + reportNS + `><D:prop><D:getetag/><C:calendar-data/></D:prop>` + strings.Join(hrefs, "") + `</C:calendar-multiget>`
	}
	ms := parseMultistatus(t, e.report(j, base, body(href(base+"a%20b.ics"), href(e.ts.URL+base+"a%20b.ics"), href(calPath(e.jelle, "family")+"f.ics"), href(calPath(e.mila, "personal")+"x.ics"), href(base+"nope.ics"), href("/elsewhere"))))
	if len(ms.Responses) != 6 {
		t.Fatalf("%d responses", len(ms.Responses))
	}
	if r := ms.Responses[0]; r.Href != base+"a%20b.ics" || r.Props[davxml.C("calendar-data")] == nil {
		t.Fatalf("encoded href: %+v", r)
	}
	if ms.Responses[1].Props[davxml.D("getetag")] == nil {
		t.Fatal("absolute href")
	}
	for i := 2; i < 6; i++ {
		if ms.Responses[i].Status != 404 {
			t.Errorf("response %d (%s): %d", i, ms.Responses[i].Href, ms.Responses[i].Status)
		}
	}
	var many []string
	for i := 0; i < 1001; i++ {
		many = append(many, href(fmt.Sprintf("%sn%d.ics", base, i)))
	}
	if r := e.report(j, base, body(many...)); r.Status != 403 || !strings.Contains(r.String(), "number-of-matches-within-limits") {
		t.Fatalf("1001 hrefs: %d %.200s", r.Status, r.Body)
	}
	if ms := parseMultistatus(t, e.report(j, base, body(many[:1000]...))); len(ms.Responses) != 1000 {
		t.Fatalf("1000 hrefs: %d", len(ms.Responses))
	}
}

func TestIntFreeBusy(t *testing.T) {
	e := newEnv(t, Config{})
	j, base := &e.jelle, calPath(e.jelle, "personal")
	e.mustPut(j, base+"1.ics", event("f1", "Busy 1", "20261110T090000Z", "20261110T100000Z"))
	e.mustPut(j, base+"2.ics", event("f2", "Overlaps", "20261110T093000Z", "20261110T110000Z"))
	e.mustPut(j, base+"3.ics", event("f3", "Free", "20261110T120000Z", "20261110T130000Z", "TRANSP:TRANSPARENT"))
	e.mustPut(j, base+"4.ics", event("f4", "Maybe", "20261110T140000Z", "20261110T150000Z", "STATUS:TENTATIVE"))
	e.mustPut(j, base+"5.ics", event("f5", "Cancelled", "20261110T160000Z", "20261110T170000Z", "STATUS:CANCELLED"))
	e.mustPut(j, base+"6.ics", event("f6", "Edge", "20261110T074500Z", "20261110T081500Z"))
	r := e.report(j, base, `<C:free-busy-query `+reportNS+`><C:time-range start="20261110T080000Z" end="20261110T180000Z"/></C:free-busy-query>`)
	if r.Status != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/calendar") {
		t.Fatalf("%d %s", r.Status, r.Header.Get("Content-Type"))
	}
	got := r.String()
	for _, want := range []string{"BEGIN:VFREEBUSY", "FREEBUSY;FBTYPE=BUSY:20261110T080000Z/20261110T081500Z,20261110T090000Z/20261110T110000Z\r\n", "FREEBUSY;FBTYPE=BUSY-TENTATIVE:20261110T140000Z/20261110T150000Z\r\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "T120000Z") || strings.Contains(got, "T160000Z") || strings.Contains(got, "Busy 1") {
		t.Errorf("transparent, cancelled or titles in the answer:\n%s", got)
	}
	if r := e.report(j, base, `<C:free-busy-query `+reportNS+`/>`); r.Status != 400 {
		t.Errorf("no range: %d", r.Status)
	}
}

func TestIntAddressbookQuery(t *testing.T) {
	e := newEnv(t, Config{})
	j, base := &e.jelle, bookPath(e.jelle, "family-book")
	e.mustPut(j, base+"a.vcf", card("ca", "Ana Smith", "EMAIL;TYPE=work:ana@example.org", "TEL;TYPE=cell:+31612345678", "ORG:Acme;Sales"))
	e.mustPut(j, base+"b.vcf", card("cb", "Bob Jones", "EMAIL:bob@example.com", "NICKNAME:Bobby"))
	e.mustPut(j, base+"c.vcf", card("cc", "Cleo Smit"))
	q := func(attrs, filters string, limit int) *multistatus {
		lim := ""
		if limit > 0 {
			lim = fmt.Sprintf("<CR:limit><CR:nresults>%d</CR:nresults></CR:limit>", limit)
		}
		return parseMultistatus(t, e.report(j, base, `<CR:addressbook-query `+reportNS+`><D:prop><D:getetag/></D:prop><CR:filter `+attrs+`>`+filters+`</CR:filter>`+lim+`</CR:addressbook-query>`))
	}
	pf := func(name, attrs, inner string) string {
		return `<CR:prop-filter name="` + name + `" ` + attrs + `>` + inner + `</CR:prop-filter>`
	}
	tm := func(mt, v string) string { return `<CR:text-match match-type="` + mt + `">` + v + `</CR:text-match>` }
	names := func(ms *multistatus) string {
		var o []string
		for _, h := range ms.hrefs() {
			if !strings.HasSuffix(h, "/") {
				o = append(o, strings.TrimPrefix(h, base))
			}
		}
		return strings.Join(o, ",")
	}
	cases := []struct{ name, attrs, filters, want string }{
		{"contains", "", pf("FN", "", tm("contains", "smi")), "a.vcf,c.vcf"},
		{"equals", "", pf("FN", "", tm("equals", "bob jones")), "b.vcf"},
		{"starts-with", "", pf("FN", "", tm("starts-with", "cle")), "c.vcf"},
		{"ends-with", "", pf("FN", "", tm("ends-with", "smith")), "a.vcf"},
		{"negate", "", pf("FN", "", `<CR:text-match negate-condition="yes">smi</CR:text-match>`), "b.vcf"},
		{"email", "", pf("EMAIL", "", tm("contains", "example.org")), "a.vcf"},
		{"structured ORG", "", pf("ORG", "", tm("contains", "sales")), "a.vcf"},
		{"is-not-defined", "", pf("EMAIL", "", "<CR:is-not-defined/>"), "c.vcf"},
		{"param-filter", "", pf("TEL", "", `<CR:param-filter name="TYPE"><CR:text-match>cell</CR:text-match></CR:param-filter>`), "a.vcf"},
		{"anyof", `test="anyof"`, pf("FN", "", tm("contains", "ana")) + pf("NICKNAME", "", tm("contains", "bobby")), "a.vcf,b.vcf"},
		{"allof", `test="allof"`, pf("FN", "", tm("contains", "smi")) + pf("EMAIL", "", tm("contains", "ana")), "a.vcf"},
		{"x property", "", pf("X-NOPE", "", "<CR:is-not-defined/>"), "a.vcf,b.vcf,c.vcf"},
	}
	for _, c := range cases {
		if got := names(q(c.attrs, c.filters, 0)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	ms := q("", "", 2)
	if len(ms.Responses) != 3 || ms.Responses[2].Status != 507 || ms.Responses[2].Href != base {
		t.Fatalf("limit: %v", ms.hrefs())
	}
}

func syncBody(token string, limit int) string {
	lim := ""
	if limit > 0 {
		lim = fmt.Sprintf("<D:limit><D:nresults>%d</D:nresults></D:limit>", limit)
	}
	return `<D:sync-collection ` + reportNS + `><D:sync-token>` + token + `</D:sync-token><D:sync-level>1</D:sync-level>` + lim + `<D:prop><D:getetag/></D:prop></D:sync-collection>`
}

func TestIntSyncPagingTombstonesAndInvalidTokens(t *testing.T) {
	e := newEnv(t, Config{})
	j, base := &e.jelle, calPath(e.jelle, "personal")
	for i := 0; i < 5; i++ {
		e.mustPut(j, fmt.Sprintf("%so%d.ics", base, i), event(fmt.Sprintf("s%d", i), "S", "20261110T090000Z", "20261110T100000Z"))
	}
	// Paged from empty: pages of two, each ending in a 507 for the collection, until a page without one.
	seen := map[string]bool{}
	token := ""
	pages := 0
	for ; pages < 10; pages++ {
		ms := parseMultistatus(t, e.do(j, "REPORT", base, nil, syncBody(token, 2)))
		truncated := false
		for _, r := range ms.Responses {
			if r.Href == base && r.Status == http.StatusInsufficientStorage {
				truncated = true
				continue
			}
			seen[r.Href] = true
		}
		if ms.SyncToken == "" || ms.SyncToken == token {
			t.Fatalf("page %d: token %q after %q", pages, ms.SyncToken, token)
		}
		token = ms.SyncToken
		if !truncated {
			break
		}
	}
	if len(seen) != 5 || pages != 2 {
		t.Fatalf("paged sync: %d objects in %d pages (%v)", len(seen), pages+1, seen)
	}
	// Incremental: a change, a delete and an object that is not visible any more are reported; tombstones as 404.
	e.mustPut(j, base+"o0.ics", event("s0", "S changed", "20261110T090000Z", "20261110T100000Z"))
	e.do(j, "DELETE", base+"o1.ics", nil, "")
	ms := parseMultistatus(t, e.do(j, "REPORT", base, nil, syncBody(token, 0)))
	if len(ms.Responses) != 2 || ms.find(base + "o0.ics").Props[davxml.D("getetag")] == nil || ms.find(base+"o1.ics").Status != 404 {
		t.Fatalf("incremental: %+v", ms.Responses)
	}
	// sync-level infinite and a missing sync-level.
	r := e.do(j, "REPORT", base, nil, strings.Replace(syncBody("", 0), "<D:sync-level>1<", "<D:sync-level>infinite<", 1))
	if r.Status != 403 || !strings.Contains(r.String(), "sync-traversal-supported") {
		t.Errorf("infinite: %d %s", r.Status, r.Body)
	}
	// Invalid tokens: malformed, another collection, from the future, older than purgedModseq, another rule epoch.
	c := e.collection(e.jelle.rec.Id, "calendar", "personal")
	fam := e.collection("", "calendar", "family")
	bad := []string{"garbage", "urn:harbour:sync:" + fam.ID + ":1.0", fmt.Sprintf("urn:harbour:sync:%s:%d.0", c.ID, c.Modseq+50), fmt.Sprintf("urn:harbour:sync:%s:1.%d", c.ID, c.RuleEpoch+1), "http://example.org/other"}
	for _, tok := range bad {
		r := e.do(j, "REPORT", base, nil, syncBody(tok, 0))
		if r.Status != 403 || !strings.Contains(r.String(), "valid-sync-token") {
			t.Errorf("token %q: %d %s", tok, r.Status, r.Body)
		}
	}
	if _, err := e.app.DB().NewQuery("UPDATE dav_collections SET purgedModseq = 4 WHERE id = {:id}").Bind(map[string]any{"id": c.ID}).Execute(); err != nil {
		t.Fatal(err)
	}
	old := fmt.Sprintf("urn:harbour:sync:%s:2.%d", c.ID, c.RuleEpoch)
	if r := e.do(j, "REPORT", base, nil, syncBody(old, 0)); r.Status != 403 {
		t.Errorf("purged token: %d", r.Status)
	}
	// A visibility change raises ruleEpoch: the old token fails and a full resync works.
	cur := parseMultistatus(t, e.do(j, "REPORT", base, nil, syncBody("", 0))).SyncToken
	if err := e.store.BumpRuleEpoch(t.Context(), c.ID); err != nil {
		t.Fatal(err)
	}
	if r := e.do(j, "REPORT", base, nil, syncBody(cur, 0)); r.Status != 403 || !strings.Contains(r.String(), "valid-sync-token") {
		t.Fatalf("stale ruleEpoch: %d %s", r.Status, r.Body)
	}
	if ms := parseMultistatus(t, e.do(j, "REPORT", base, nil, syncBody("", 0))); len(ms.Responses) != 4 {
		t.Fatalf("resync after the epoch: %v", ms.hrefs())
	}
}

func TestIntComputedCollections(t *testing.T) {
	e := newEnv(t, Config{})
	j := &e.jelle
	meals, birthdays := calPath(e.jelle, "meals"), calPath(e.jelle, "birthdays")
	dinner := strings.ReplaceAll(event("meal-1", "Pasta", "20261110T180000Z", "20261110T190000Z", "TRANSP:TRANSPARENT"), "UID:meal-1", "UID:meal-1")
	bday := strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//T//EN", "BEGIN:VEVENT", "UID:bd-1", "DTSTAMP:20261101T100000Z", "DTSTART;VALUE=DATE:20261114", "DTEND;VALUE=DATE:20261115",
		"RRULE:FREQ=YEARLY", "SUMMARY:Nina 9", "TRANSP:TRANSPARENT", "END:VEVENT", "END:VCALENDAR", ""}, "\r\n")
	e.meals.set("v1", calstore.ComputedObject{Href: "2026-11-10.ics", UID: "meal-1", ETag: `"cabc"`, Data: []byte(dinner)})
	e.birthday.set("b1", calstore.ComputedObject{Href: "bd-1.ics", UID: "bd-1", ETag: `"cdef"`, Data: []byte(bday)})

	ms := parseMultistatus(t, e.do(j, "PROPFIND", meals, map[string]string{"Depth": "1"}, propfindBody("D:getetag", "D:getcontentlength")))
	if len(ms.Responses) != 2 || ms.Responses[1].Props[davxml.D("getetag")].Text != `"cabc"` {
		t.Fatalf("meals listing: %+v", ms.Responses)
	}
	if g := e.do(j, "GET", meals+"2026-11-10.ics", nil, ""); g.Status != 200 || g.String() != dinner || g.Header.Get("ETag") != `"cabc"` {
		t.Fatalf("GET meal: %d", g.Status)
	}
	if ms := parseMultistatus(t, e.report(j, birthdays, calQuery(`<D:getetag/>`, vevent(rng("20271114T000000Z", "20271115T000000Z"))))); len(ms.Responses) != 1 {
		t.Fatalf("yearly birthday in 2027: %v", ms.hrefs())
	}
	if ms := parseMultistatus(t, e.report(j, meals, calQuery(`<D:getetag/>`, vevent(rng("20261111T000000Z", "20261112T000000Z"))))); len(ms.Responses) != 0 {
		t.Fatalf("a day without dinner: %v", ms.hrefs())
	}
	// Transparent events never make anyone busy.
	fb := e.report(j, meals, `<C:free-busy-query `+reportNS+`><C:time-range start="20261110T000000Z" end="20261111T000000Z"/></C:free-busy-query>`)
	if fb.Status != 200 || strings.Contains(fb.String(), "FREEBUSY;") {
		t.Fatalf("free-busy on meals: %d %s", fb.Status, fb.Body)
	}
	// Writes are refused; per-viewer properties are not.
	if r := e.put(j, meals+"x.ics", dinner, nil); r.Status != 403 {
		t.Errorf("PUT: %d", r.Status)
	}
	if r := e.do(j, "DELETE", meals+"2026-11-10.ics", nil, ""); r.Status != 403 {
		t.Errorf("DELETE: %d", r.Status)
	}
	// The token is the version: the same token is current, a changed input invalidates it, and no other token is valid.
	first := parseMultistatus(t, e.do(j, "REPORT", meals, nil, syncBody("", 0)))
	if len(first.Responses) != 1 || !strings.HasSuffix(first.SyncToken, ":c.v1") {
		t.Fatalf("computed sync: %v %q", first.hrefs(), first.SyncToken)
	}
	if again := parseMultistatus(t, e.do(j, "REPORT", meals, nil, syncBody(first.SyncToken, 0))); len(again.Responses) != 0 || again.SyncToken != first.SyncToken {
		t.Fatalf("unchanged: %v", again.hrefs())
	}
	e.meals.set("v2")
	if r := e.do(j, "REPORT", meals, nil, syncBody(first.SyncToken, 0)); r.Status != 403 || !strings.Contains(r.String(), "valid-sync-token") {
		t.Fatalf("changed inputs: %d", r.Status)
	}
	c := e.collection("", "calendar", "meals")
	if r := e.do(j, "REPORT", meals, nil, syncBody(fmt.Sprintf("urn:harbour:sync:%s:5.0", c.ID), 0)); r.Status != 403 {
		t.Fatalf("a local token on a computed collection: %d", r.Status)
	}
	if ms := parseMultistatus(t, e.do(j, "REPORT", meals, nil, syncBody("", 0))); len(ms.Responses) != 0 || !strings.HasSuffix(ms.SyncToken, ":c.v2") {
		t.Fatalf("relist: %v %q", ms.hrefs(), ms.SyncToken)
	}
}

func TestIntPrincipalReports(t *testing.T) {
	e := newEnv(t, Config{})
	pr := "/dav/principals/" + e.jelle.rec.Id + "/"
	r := e.report(&e.jelle, pr, `<D:expand-property xmlns:D="DAV:"><D:property name="calendar-proxy-read-for" namespace="http://calendarserver.org/ns/"><D:property name="displayname"/></D:property></D:expand-property>`)
	ms := parseMultistatus(t, r)
	if ms.Responses[0].Missing[davxml.CS("calendar-proxy-read-for")] != 404 {
		t.Fatalf("expand-property: %+v", ms.Responses[0])
	}
	if r := e.report(&e.jelle, "/dav/principals/", `<D:principal-property-search xmlns:D="DAV:"/>`); r.Status != 207 {
		t.Errorf("principal-property-search: %d", r.Status)
	}
	if r := e.report(&e.jelle, "/dav/principals/", `<D:principal-search-property-set xmlns:D="DAV:"/>`); r.Status != 200 {
		t.Errorf("principal-search-property-set: %d", r.Status)
	}
	if r := e.report(&e.jelle, pr, `<C:calendar-query `+reportNS+`/>`); r.Status != 403 {
		t.Errorf("calendar-query on a principal: %d", r.Status)
	}
	if r := e.report(&e.jelle, "/dav/principals/"+e.mila.rec.Id+"/", `<D:expand-property xmlns:D="DAV:"/>`); r.Status != 404 {
		t.Errorf("another principal: %d", r.Status)
	}
}

func TestIntFreeBusyAllDayIsFreeUnlessOpaque(t *testing.T) {
	e := newEnv(t, Config{})
	j, base := &e.jelle, calPath(e.jelle, "personal")
	allDay := func(uid, day, next, extra string) string {
		return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "@test\r\nDTSTAMP:20261101T080000Z\r\nDTSTART;VALUE=DATE:" + day + "\r\nDTEND;VALUE=DATE:" + next + "\r\nSUMMARY:" + uid + "\r\n" + extra + "END:VEVENT\r\nEND:VCALENDAR\r\n"
	}
	e.mustPut(j, base+"bin.ics", allDay("bin", "20261110", "20261111", ""))
	e.mustPut(j, base+"trip.ics", allDay("trip", "20261112", "20261113", "TRANSP:OPAQUE\r\n"))
	r := e.report(j, base, `<C:free-busy-query `+reportNS+`><C:time-range start="20261110T000000Z" end="20261114T000000Z"/></C:free-busy-query>`)
	got := r.String()
	if strings.Count(got, "FREEBUSY;") != 1 || !strings.Contains(got, "FREEBUSY;FBTYPE=BUSY:20261111T230000Z/20261112T230000Z") {
		t.Errorf("an all-day event is busy only when opaque:\n%s", got)
	}
}

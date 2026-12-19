//go:build davint

// @file int_discovery_test.go
// @description Conformance, part 1: discovery with go-webdav's clients and raw requests, every documented property, sign-in, the limiters, the books scope, OPTIONS and the refused methods.
// Used by: `go test -tags davint ./internal/dav/...` (make dav-test).
package dav

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"
	"github.com/emersion/go-webdav/carddav"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/dav/davxml"
	"harbour/internal/testutil"
)

func (e *env) clients(p *person) (*caldav.Client, *carddav.Client) {
	e.t.Helper()
	hc := webdav.HTTPClientWithBasicAuth(http.DefaultClient, p.user, p.password)
	cal, err := caldav.NewClient(hc, e.ts.URL+"/dav/")
	if err != nil {
		e.t.Fatal(err)
	}
	card, err := carddav.NewClient(hc, e.ts.URL+"/dav/")
	if err != nil {
		e.t.Fatal(err)
	}
	return cal, card
}

func TestIntDiscoveryWithClients(t *testing.T) {
	e := newEnv(t, Config{})
	ctx := context.Background()
	cal, card := e.clients(&e.jelle)

	principal, err := cal.FindCurrentUserPrincipal(ctx)
	if err != nil || principal != "/dav/principals/"+e.jelle.rec.Id+"/" {
		t.Fatalf("principal %q %v", principal, err)
	}
	home, err := cal.FindCalendarHomeSet(ctx, principal)
	if err != nil || home != "/dav/calendars/"+e.jelle.rec.Id+"/" {
		t.Fatalf("calendar home %q %v", home, err)
	}
	cals, err := cal.FindCalendars(ctx, home)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]caldav.Calendar{}
	for _, c := range cals {
		names[c.Path] = c
	}
	for _, seg := range []string{"personal", "family", "meals", "birthdays"} {
		c, ok := names[calPath(e.jelle, seg)]
		if !ok {
			t.Fatalf("calendar %s missing: %v", seg, cals)
		}
		if c.MaxResourceSize != 1<<20 || len(c.SupportedComponentSet) != 1 || c.SupportedComponentSet[0] != "VEVENT" {
			t.Fatalf("calendar %s: %+v", seg, c)
		}
	}
	if names[calPath(e.jelle, "family")].Name != "Family" || names[calPath(e.jelle, "meals")].Name != "Dinners" {
		t.Fatalf("names: %+v", names)
	}

	if err := card.HasSupport(ctx); err != nil {
		t.Fatalf("addressbook support: %v", err)
	}
	abHome, err := card.FindAddressBookHomeSet(ctx, principal)
	if err != nil || abHome != "/dav/addressbooks/"+e.jelle.rec.Id+"/" {
		t.Fatalf("book home %q %v", abHome, err)
	}
	books, err := card.FindAddressBooks(ctx, abHome)
	if err != nil || len(books) != 2 {
		t.Fatalf("books %+v %v", books, err)
	}
	if books[0].Path != bookPath(e.jelle, "family-book") || books[1].Path != bookPath(e.jelle, "contacts") {
		t.Fatalf("the Family book is first: %+v", books)
	}
	if !books[0].SupportsAddressData("text/vcard", "3.0") || !books[0].SupportsAddressData("text/vcard", "4.0") {
		t.Fatalf("supported address data: %+v", books[0].SupportedAddressData)
	}
}

func TestIntWellKnownAnyMethod(t *testing.T) {
	e := newEnv(t, Config{})
	for _, p := range []string{"/.well-known/caldav", "/.well-known/carddav"} {
		for _, m := range []string{"GET", "HEAD", "PROPFIND", "PUT", "POST", "REPORT", "OPTIONS"} {
			r := e.doOpt(m, p, rqOpt{noAuth: true})
			if r.Status != 301 || r.Header.Get("Location") != "/dav/" {
				t.Errorf("%s %s: %d %q", m, p, r.Status, r.Header.Get("Location"))
			}
		}
	}
}

var (
	wantRoot      = []string{"D:current-user-principal", "D:resourcetype"}
	wantPrincipal = []string{"D:displayname", "D:resourcetype", "D:principal-URL", "D:current-user-principal", "D:principal-collection-set", "C:calendar-home-set", "CR:addressbook-home-set", "C:calendar-user-address-set", "CS:email-address-set"}
	wantHome      = []string{"D:resourcetype", "D:displayname", "D:owner", "D:current-user-principal", "D:current-user-privilege-set"}
	wantCalendar  = []string{"D:resourcetype", "D:displayname", "D:owner", "D:current-user-privilege-set", "D:supported-report-set", "D:sync-token", "CS:getctag", "C:supported-calendar-component-set", "C:supported-calendar-data", "C:calendar-description", "C:calendar-timezone", "C:max-resource-size", "C:schedule-calendar-transp", "A:calendar-color", "A:calendar-order"}
	wantBook      = []string{"D:resourcetype", "D:displayname", "D:owner", "D:current-user-privilege-set", "D:supported-report-set", "D:sync-token", "CS:getctag", "CR:supported-address-data", "CR:addressbook-description", "CR:max-resource-size"}
	wantObject    = []string{"D:getetag", "D:getcontenttype", "D:getcontentlength", "D:getlastmodified", "D:resourcetype"}
)

// propOK asks for the properties on a resource and requires each one to come back with a 2xx status.
func propOK(t *testing.T, e *env, p *person, path, depth string, names []string) *msResponse {
	t.Helper()
	r := e.do(p, "PROPFIND", path, map[string]string{"Depth": depth}, propfindBody(names...))
	ms := parseMultistatus(t, r)
	resp := &ms.Responses[0]
	if len(resp.Missing) != 0 {
		t.Fatalf("%s: properties not served: %v", path, resp.Missing)
	}
	if len(resp.Props) != len(names) {
		t.Fatalf("%s: %d properties for %d asked", path, len(resp.Props), len(names))
	}
	return resp
}

func privileges(e *davxml.Elem) map[string]bool {
	out := map[string]bool{}
	for _, p := range e.Children(davxml.D("privilege")) {
		for _, k := range p.Kids {
			out[k.Name.Local] = true
		}
	}
	return out
}

func TestIntPropfindEveryDocumentedProperty(t *testing.T) {
	e := newEnv(t, Config{})
	j := &e.jelle
	e.mustPut(j, calPath(e.jelle, "personal")+"x.ics", event("ux", "X", "20261110T090000Z", "20261110T100000Z"))
	e.mustPut(j, bookPath(e.jelle, "family-book")+"x.vcf", card("cx", "X"))

	propOK(t, e, j, "/dav/", "0", wantRoot)
	pr := propOK(t, e, j, "/dav/principals/"+e.jelle.rec.Id+"/", "0", wantPrincipal)
	if pr.Props[davxml.C("calendar-user-address-set")].Child(davxml.D("href")).Content() != "mailto:jelle@harbour.test" ||
		pr.Props[davxml.CS("email-address-set")].Child(davxml.CS("email-address")).Content() != "jelle@harbour.test" ||
		pr.Props[davxml.D("principal-collection-set")].Child(davxml.D("href")).Content() != "/dav/principals/" {
		t.Fatalf("principal values: %+v", pr.Props)
	}
	h := propOK(t, e, j, "/dav/calendars/"+e.jelle.rec.Id+"/", "0", wantHome)
	if p := privileges(h.Props[davxml.D("current-user-privilege-set")]); !p["read"] || !p["bind"] || !p["unbind"] {
		t.Fatalf("calendar home privileges %v", p)
	}
	h = propOK(t, e, j, "/dav/addressbooks/"+e.jelle.rec.Id+"/", "0", wantHome)
	if p := privileges(h.Props[davxml.D("current-user-privilege-set")]); !p["read"] || p["bind"] {
		t.Fatalf("book home privileges %v", p)
	}

	c := propOK(t, e, j, calPath(e.jelle, "personal"), "0", wantCalendar)
	if c.Props[davxml.CS("getctag")].Text != c.Props[davxml.D("sync-token")].Text || !strings.HasPrefix(c.Props[davxml.D("sync-token")].Text, "urn:harbour:sync:") {
		t.Fatalf("ctag vs sync-token: %q %q", c.Props[davxml.CS("getctag")].Text, c.Props[davxml.D("sync-token")].Text)
	}
	if v := c.Props[davxml.A("calendar-color")].Text; len(v) != 9 || v[0] != '#' || !strings.HasSuffix(v, "FF") {
		t.Fatalf("calendar-color %q", v)
	}
	if tz := c.Props[davxml.C("calendar-timezone")].Text; !strings.Contains(tz, "BEGIN:VTIMEZONE") || !strings.Contains(tz, "TZID:Europe/Amsterdam") || !strings.Contains(tz, "TZOFFSETTO:+0200") {
		t.Fatalf("calendar-timezone %q", tz)
	}
	if c.Props[davxml.C("schedule-calendar-transp")].Child(davxml.C("opaque")) == nil || c.Props[davxml.C("max-resource-size")].Text != "1048576" {
		t.Fatalf("transp/max: %+v", c.Props)
	}
	if sd := c.Props[davxml.C("supported-calendar-data")].Child(davxml.C("calendar-data")); sd == nil || sd.Attr("content-type") != "text/calendar" || sd.Attr("version") != "2.0" {
		t.Fatalf("supported-calendar-data")
	}
	reports := map[string]bool{}
	for _, sr := range c.Props[davxml.D("supported-report-set")].Children(davxml.D("supported-report")) {
		reports[sr.Child(davxml.D("report")).Kids[0].Name.Local] = true
	}
	for _, r := range []string{"calendar-query", "calendar-multiget", "free-busy-query", "sync-collection"} {
		if !reports[r] {
			t.Fatalf("report %s not advertised: %v", r, reports)
		}
	}
	if p := privileges(c.Props[davxml.D("current-user-privilege-set")]); !p["write"] || !p["write-content"] || !p["bind"] || !p["unbind"] {
		t.Fatalf("own calendar privileges %v", p)
	}
	rt := c.Props[davxml.D("resourcetype")]
	if rt.Child(davxml.D("collection")) == nil || rt.Child(davxml.C("calendar")) == nil {
		t.Fatal("resourcetype of a calendar")
	}
	// Computed calendars are transparent and read-only apart from per-viewer properties.
	m := propOK(t, e, j, calPath(e.jelle, "meals"), "0", wantCalendar)
	if m.Props[davxml.C("schedule-calendar-transp")].Child(davxml.C("transparent")) == nil {
		t.Fatal("meals must be transparent")
	}
	if p := privileges(m.Props[davxml.D("current-user-privilege-set")]); p["write"] || p["bind"] || !p["read"] || !p["write-properties"] {
		t.Fatalf("meals privileges %v", p)
	}

	b := propOK(t, e, j, bookPath(e.jelle, "family-book"), "0", wantBook)
	if b.Props[davxml.D("resourcetype")].Child(davxml.CR("addressbook")) == nil || b.Props[davxml.CR("max-resource-size")].Text != "1048576" {
		t.Fatalf("book props %+v", b.Props)
	}
	if n := len(b.Props[davxml.CR("supported-address-data")].Children(davxml.CR("address-data-type"))); n != 2 {
		t.Fatalf("address-data types %d", n)
	}

	o := propOK(t, e, j, calPath(e.jelle, "personal")+"x.ics", "0", wantObject)
	if o.Props[davxml.D("getcontenttype")].Text != "text/calendar; charset=utf-8; component=VEVENT" || o.Props[davxml.D("getcontentlength")].Text == "0" ||
		!strings.HasSuffix(o.Props[davxml.D("getlastmodified")].Text, "GMT") || o.Props[davxml.D("resourcetype")].Kids != nil {
		t.Fatalf("object props %+v", o.Props)
	}
	ob := propOK(t, e, j, bookPath(e.jelle, "family-book")+"x.vcf", "0", wantObject)
	if ob.Props[davxml.D("getcontenttype")].Text != "text/vcard; charset=utf-8" {
		t.Fatalf("card content type %q", ob.Props[davxml.D("getcontenttype")].Text)
	}
}

func TestIntPropfindDepthAllpropPropname(t *testing.T) {
	e := newEnv(t, Config{})
	base := calPath(e.jelle, "personal")
	e.mustPut(&e.jelle, base+"a.ics", event("ua", "A", "20261110T090000Z", "20261110T100000Z"))

	// An unknown property answers 404 in its own propstat.
	r := e.do(&e.jelle, "PROPFIND", base, map[string]string{"Depth": "0"}, propfindBody("D:displayname", "D:no-such-thing"))
	ms := parseMultistatus(t, r)
	if ms.Responses[0].Props[davxml.D("displayname")] == nil || ms.Responses[0].Missing[davxml.D("no-such-thing")] != 404 {
		t.Fatalf("unknown property: %+v", ms.Responses[0])
	}
	// No Depth header reads as 1; the empty body is allprop.
	ms = parseMultistatus(t, e.do(&e.jelle, "PROPFIND", base, nil, ""))
	if len(ms.Responses) != 2 || ms.find(base + "a.ics").Props[davxml.D("getetag")] == nil || ms.find(base).Props[davxml.D("displayname")] == nil {
		t.Fatalf("allprop: %v", ms.hrefs())
	}
	if _, has := ms.find(base + "a.ics").Props[cCalData]; has {
		t.Fatal("allprop must not carry calendar-data")
	}
	// propname lists names without values.
	ms = parseMultistatus(t, e.do(&e.jelle, "PROPFIND", base, map[string]string{"Depth": "0"}, `<D:propfind xmlns:D="DAV:"><D:propname/></D:propfind>`))
	if p := ms.Responses[0].Props[davxml.D("displayname")]; p == nil || p.Text != "" {
		t.Fatalf("propname: %+v", ms.Responses[0].Props)
	}
	// Depth: infinity is refused, anything else that is not 0 or 1 is a bad request.
	r = e.do(&e.jelle, "PROPFIND", base, map[string]string{"Depth": "infinity"}, "")
	if r.Status != 403 || !strings.Contains(r.String(), "propfind-finite-depth") {
		t.Fatalf("infinity: %d %s", r.Status, r.Body)
	}
	if r = e.do(&e.jelle, "PROPFIND", base, map[string]string{"Depth": "2"}, ""); r.Status != 400 {
		t.Fatalf("depth 2: %d", r.Status)
	}
	if r = e.do(&e.jelle, "PROPFIND", base, map[string]string{"Depth": "0"}, "<not-closed"); r.Status != 400 {
		t.Fatalf("malformed: %d", r.Status)
	}
	big := `<D:propfind xmlns:D="DAV:"><D:prop>` + strings.Repeat("<D:x/>", 200000) + `</D:prop></D:propfind>`
	if r = e.do(&e.jelle, "PROPFIND", base, nil, big); r.Status != 413 {
		t.Fatalf("big body: %d", r.Status)
	}
	// Other people's paths and invisible ones are the same 404.
	for _, p := range []string{"/dav/principals/" + e.mila.rec.Id + "/", calPath(e.mila, "personal"), "/dav/calendars/" + e.jelle.rec.Id + "/nope/", "/dav/nothing", "/dav/calendars/"} {
		if r := e.do(&e.jelle, "PROPFIND", p, map[string]string{"Depth": "0"}, ""); r.Status != 404 {
			t.Errorf("%s: %d", p, r.Status)
		}
	}
}

func TestIntSignIn(t *testing.T) {
	e := newEnv(t, Config{})
	hdr := map[string]string{"Depth": "0"}
	// Right user, wrong secret; unknown user; the account password; no header.
	cases := []rqOpt{
		{user: &e.jelle, pass: "wrong", headers: hdr},
		{user: &person{user: "nobody@harbour.test", password: "x"}, headers: hdr},
		{user: &e.jelle, pass: "password1234", headers: hdr},
		{noAuth: true, headers: hdr},
	}
	for i, c := range cases {
		r := e.doOpt("PROPFIND", "/dav/", c)
		if r.Status != 401 || r.Header.Get("WWW-Authenticate") != `Basic realm="Harbour", charset="UTF-8"` {
			t.Errorf("case %d: %d", i, r.Status)
		}
	}
	if r := e.do(&e.jelle, "PROPFIND", "/dav/", hdr, ""); r.Status != 207 {
		t.Fatalf("valid: %d", r.Status)
	}
	// A revoked device fails on its next request; a removed person's device too.
	e.revoke(&e.mila)
	if r := e.do(&e.mila, "PROPFIND", "/dav/", hdr, ""); r.Status != 401 {
		t.Fatalf("revoked: %d", r.Status)
	}
	tom := testutil.CreatePerson(t, e.app, testutil.Person{Name: "Tom", Email: "tom@harbour.test"})
	tomSecret, tomID := e.newDevice(tom, "android", "all")
	gone := person{rec: tom, user: tom.Email(), password: tomSecret, device: tomID}
	if err := e.app.Delete(tom); err != nil {
		t.Fatal(err)
	}
	if r := e.do(&gone, "PROPFIND", "/dav/", hdr, ""); r.Status != 401 {
		t.Fatalf("removed person: %d", r.Status)
	}
	// OPTIONS needs no credentials.
	r := e.doOpt("OPTIONS", "/dav/", rqOpt{noAuth: true})
	if r.Status != 200 || r.Header.Get("DAV") != "1, 3, calendar-access, addressbook, extended-mkcol" || !strings.Contains(r.Header.Get("Allow"), "PROPFIND") {
		t.Fatalf("options: %d %v", r.Status, r.Header)
	}
	r = e.doOpt("OPTIONS", calPath(e.jelle, "personal")+"x.ics", rqOpt{noAuth: true})
	if !strings.Contains(r.Header.Get("Allow"), "PUT") || !strings.Contains(r.Header.Get("Allow"), "MOVE") {
		t.Fatalf("object Allow %q", r.Header.Get("Allow"))
	}
	// The device was touched on a successful request.
	var seen, client string
	if err := e.app.DB().NewQuery("SELECT lastSeenAt, lastClient FROM devices WHERE id = {:id}").Bind(dbx.Params{"id": e.jelle.device}).Row(&seen, &client); err != nil || seen == "" {
		t.Fatalf("device not touched: %q %v", seen, err)
	}
}

func TestIntFailedSignInsAreLimitedPerAddressAndUser(t *testing.T) {
	e := newEnv(t, Config{})
	for i := 0; i < 20; i++ {
		if r := e.doOpt("PROPFIND", "/dav/", rqOpt{user: &e.jelle, pass: "wrong"}); r.Status != 401 {
			t.Fatalf("attempt %d: %d", i, r.Status)
		}
	}
	r := e.doOpt("PROPFIND", "/dav/", rqOpt{user: &e.jelle, pass: "wrong"})
	if r.Status != 429 || r.Header.Get("Retry-After") == "" {
		t.Fatalf("21st attempt: %d retry=%q", r.Status, r.Header.Get("Retry-After"))
	}
	// The right password from the same address is held too: otherwise the limit would not stop guessing.
	if r := e.do(&e.jelle, "PROPFIND", "/dav/", nil, ""); r.Status != 429 {
		t.Fatalf("right password while blocked: %d", r.Status)
	}
	// The same name in another case is the same user.
	upper := e.jelle
	upper.user = strings.ToUpper(upper.user)
	if r := e.do(&upper, "PROPFIND", "/dav/", nil, ""); r.Status != 429 {
		t.Fatalf("the user name in capitals while blocked: %d", r.Status)
	}
	// Another person behind the same address (home NAT, or a proxy Harbour does not know) is not held.
	if r := e.do(&e.mila, "PROPFIND", "/dav/", map[string]string{"Depth": "0"}, ""); r.Status != 207 {
		t.Fatalf("another person from the same address: %d", r.Status)
	}
	// The windows are kept across a restart.
	if err := e.srv.Flush(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.app.DB().NewQuery("SELECT COALESCE(SUM(count), 0) FROM rate_limits WHERE bucket = {:b}").Bind(dbx.Params{"b": "dav-failures"}).Row(&n); err != nil || n < 20 {
		t.Fatalf("persisted failures %d %v", n, err)
	}
	again, err := New(e.app, e.store, e.vis, e.devs, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if blocked, _ := again.lim.blocked("127.0.0.1", e.jelle.user, true); !blocked {
		t.Fatal("the failure window was not reloaded")
	}
	if blocked, _ := again.lim.blocked("127.0.0.1", e.mila.user, true); blocked {
		t.Fatal("another user name is blocked after the reload")
	}
}

// One address that tries many user names is stopped by the looser window per address, whatever the name.
func TestIntFailedSignInsAreCappedPerAddress(t *testing.T) {
	e := newEnv(t, Config{})
	for i := 0; i < addrFailsPerMin; i++ {
		p := person{user: fmt.Sprintf("guess%d@example.org", i), password: "abc.def"}
		if r := e.doOpt("PROPFIND", "/dav/", rqOpt{user: &p}); r.Status != 401 {
			t.Fatalf("attempt %d: %d", i, r.Status)
		}
	}
	if r := e.do(&e.mila, "PROPFIND", "/dav/", nil, ""); r.Status != 429 || r.Header.Get("Retry-After") == "" {
		t.Fatalf("after %d names: %d retry=%q", addrFailsPerMin, r.Status, r.Header.Get("Retry-After"))
	}
	if r := e.doOpt("PROPFIND", "/dav/", rqOpt{noAuth: true}); r.Status != 429 {
		t.Fatalf("without credentials while the address is blocked: %d", r.Status)
	}
}

func TestIntRequestsPerDeviceAreLimited(t *testing.T) {
	e := newEnv(t, Config{Rate: 1}) // a bucket of four seconds: four requests at once
	var last *resp
	ok := 0
	for i := 0; i < 8; i++ {
		last = e.do(&e.jelle, "PROPFIND", "/dav/", map[string]string{"Depth": "0"}, "")
		if last.Status == 207 {
			ok++
		}
	}
	if ok < 4 || ok > 5 || last.Status != 429 || last.Header.Get("Retry-After") == "" {
		t.Fatalf("%d requests served, last status %d retry=%q", ok, last.Status, last.Header.Get("Retry-After"))
	}
	// Another device has its own bucket.
	if r := e.do(&e.mila, "PROPFIND", "/dav/", map[string]string{"Depth": "0"}, ""); r.Status != 207 {
		t.Fatalf("other device: %d", r.Status)
	}
	if err := e.srv.Flush(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.app.DB().NewQuery("SELECT COUNT(*) FROM rate_limits WHERE bucket = {:b}").Bind(dbx.Params{"b": "dav-tokens"}).Row(&n); err != nil || n == 0 {
		t.Fatalf("persisted buckets %d %v", n, err)
	}
}

func TestIntBooksScope(t *testing.T) {
	e := newEnv(t, Config{})
	// A companion-style device that sees only Only mine.
	mineSecret, mineID := e.newDevice(e.mila.rec, "android", "mine")
	mine := person{rec: e.mila.rec, user: e.mila.user, password: mineSecret, device: mineID}
	ms := parseMultistatus(t, e.do(&mine, "PROPFIND", "/dav/addressbooks/"+e.mila.rec.Id+"/", map[string]string{"Depth": "1"}, propfindBody("D:displayname")))
	if len(ms.Responses) != 2 || ms.Responses[1].Href != bookPath(e.mila, "contacts") {
		t.Fatalf("mine: %v", ms.hrefs())
	}
	if r := e.do(&mine, "PROPFIND", bookPath(e.mila, "family-book"), map[string]string{"Depth": "0"}, ""); r.Status != 404 {
		t.Fatalf("family book through a mine device: %d", r.Status)
	}
	// The all device sees both books, the Family book first.
	ms = parseMultistatus(t, e.do(&e.mila, "PROPFIND", "/dav/addressbooks/"+e.mila.rec.Id+"/", map[string]string{"Depth": "1"}, propfindBody("D:displayname")))
	if len(ms.Responses) != 3 || ms.Responses[1].Href != bookPath(e.mila, "family-book") || ms.Responses[2].Href != bookPath(e.mila, "contacts") {
		t.Fatalf("all: %v", ms.hrefs())
	}
	// Calendars are never limited by the scope.
	ms = parseMultistatus(t, e.do(&mine, "PROPFIND", "/dav/calendars/"+e.mila.rec.Id+"/", map[string]string{"Depth": "1"}, propfindBody("D:displayname")))
	if len(ms.Responses) < 5 || ms.find(calPath(e.mila, "personal")) == nil {
		t.Fatalf("calendars through a mine device: %v", ms.hrefs())
	}
	// Writes follow the scope too.
	if r := e.put(&mine, bookPath(e.mila, "family-book")+"x.vcf", card("cx", "X"), nil); r.Status != 404 {
		t.Fatalf("write outside the scope: %d", r.Status)
	}
}

func TestIntRefusedMethods(t *testing.T) {
	e := newEnv(t, Config{})
	base := calPath(e.jelle, "personal")
	e.mustPut(&e.jelle, base+"a.ics", event("ua", "A", "20261110T090000Z", "20261110T100000Z"))
	for _, m := range []string{"COPY", "LOCK", "UNLOCK", "POST", "PATCH"} {
		r := e.do(&e.jelle, m, base+"a.ics", map[string]string{"Destination": base + "b.ics"}, "")
		if r.Status != 405 || r.Header.Get("Allow") == "" {
			t.Errorf("%s: %d allow=%q", m, r.Status, r.Header.Get("Allow"))
		}
	}
	if r := e.do(&e.jelle, "GET", base, nil, ""); r.Status != 405 {
		t.Errorf("GET on a collection: %d", r.Status)
	}
	if r := e.do(&e.jelle, "PROPPATCH", base+"a.ics", nil, `<D:propertyupdate xmlns:D="DAV:"/>`); r.Status != 405 {
		t.Errorf("PROPPATCH on an object: %d", r.Status)
	}
	if r := e.do(&e.jelle, "HEAD", base+"a.ics", nil, ""); r.Status != 200 || len(r.Body) != 0 || r.Header.Get("ETag") == "" {
		t.Errorf("HEAD: %d %d bytes", r.Status, len(r.Body))
	}
}

// A kid has no device password: a device row that somehow outlives the adult it was made for opens nothing.
func TestIntADeviceOfAKidOpensNothing(t *testing.T) {
	e := newEnv(t, Config{})
	hdr := map[string]string{"Depth": "0"}
	if r := e.do(&e.mila, "PROPFIND", "/dav/", hdr, ""); r.Status != 207 {
		t.Fatalf("an adult's device: %d", r.Status)
	}
	if _, err := e.app.DB().NewQuery("UPDATE users SET role = 'kid' WHERE id = {:id}").Bind(map[string]any{"id": e.mila.rec.Id}).Execute(); err != nil {
		t.Fatal(err)
	}
	if r := e.do(&e.mila, "PROPFIND", "/dav/", hdr, ""); r.Status != 401 {
		t.Fatalf("a kid's device: %d, want 401", r.Status)
	}
}

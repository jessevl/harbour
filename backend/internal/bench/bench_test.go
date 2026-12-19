// @file bench_test.go
// @description The server benchmarks on the assembled server with the seeded household and the clock on Monday 9 November 2026: every request goes through the router, the middlewares and the visibility layer, as a phone or the browser does. The tests beside them keep the costs from drifting back: a multiget must be linear and a 304 must cost less than its 200.
// Used by: `make bench`.
package bench

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calendar"
	"harbour/internal/config"
	"harbour/internal/devices"
	"harbour/internal/household"
	"harbour/internal/seed"
	"harbour/internal/server"
	"harbour/internal/testutil"
)

var (
	hrefRe      = regexp.MustCompile(`href>([^<]*\.ics)<`)
	syncTokenRe = regexp.MustCompile(`<(?:\w+:)?sync-token>([^<]*)<`)
)

type env struct {
	tb    testing.TB
	srv   *testutil.Server
	token string // a bearer token for the API
	auth  string // Basic credentials of a device, for DAV
	home  string // the calendar home
	care  string // the Care collection
	fam   string // the Family collection, a local one to compare with
}

func newEnv(tb testing.TB) *env {
	tb.Helper()
	cet := time.FixedZone("CET", 3600)
	cfg := config.Config{Now: time.Date(2026, 11, 9, 7, 42, 0, 0, cet), FrontendDir: tb.TempDir()}
	old := calendar.Now
	tb.Cleanup(func() { calendar.Now = old })
	srv := testutil.NewServer(tb, func(app *tests.TestApp) { server.Setup(app, cfg, "bench") })
	if err := seed.Ensure(srv.App, testutil.Password); err != nil {
		tb.Fatal(err)
	}
	users, err := srv.App.FindAllRecords("users")
	if err != nil {
		tb.Fatal(err)
	}
	e := &env{tb: tb, srv: srv}
	for _, u := range users {
		if !strings.HasPrefix(u.GetString("name"), "Jelle") {
			continue
		}
		e.token = testutil.Token(tb, u)
		svc := devices.New(srv.App, func() string { return "https://home.example.org" })
		c, err := svc.Create(context.Background(), &household.Person{ID: u.Id, Role: household.Role(u.GetString("role")), Admin: u.GetBool("admin"), Email: u.Email()}, devices.CreateInput{Name: "bench", Platform: "ios"})
		if err != nil {
			tb.Fatal(err)
		}
		e.auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(u.Email()+":"+c.Password))
		e.home = "/dav/calendars/" + u.Id + "/"
		e.care, e.fam = e.home+"care/", e.home+"family/"
	}
	if e.token == "" {
		tb.Fatal("no Jelle in the seed")
	}
	return e
}

func (e *env) dav(method, path, depth, body string) (int, string) {
	e.tb.Helper()
	h := map[string]string{"Authorization": e.auth}
	if depth != "" {
		h["Depth"] = depth
	}
	rec := e.srv.Do(testutil.Request{Method: method, URL: path, Headers: h, Body: body, ContentType: "application/xml"})
	return rec.Code, rec.Body.String()
}

func (e *env) api(path string, headers ...string) (int, http.Header) {
	e.tb.Helper()
	h := map[string]string{}
	for i := 0; i+1 < len(headers); i += 2 {
		h[headers[i]] = headers[i+1]
	}
	rec := e.srv.Do(testutil.Request{Method: "GET", URL: path, Token: e.token, Headers: h})
	return rec.Code, rec.Header()
}

const (
	nsRoot      = `xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:CS="http://calendarserver.org/ns/"`
	homeProps   = `<?xml version="1.0"?><D:propfind ` + nsRoot + `><D:prop><D:resourcetype/><D:displayname/><CS:getctag/><D:sync-token/></D:prop></D:propfind>`
	collProps   = `<?xml version="1.0"?><D:propfind ` + nsRoot + `><D:prop><D:resourcetype/><CS:getctag/><D:sync-token/></D:prop></D:propfind>`
	syncPrefix  = `<?xml version="1.0"?><D:sync-collection xmlns:D="DAV:"><D:sync-token>`
	syncSuffix  = `</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`
	weekQuery   = `<?xml version="1.0"?><C:calendar-query ` + nsRoot + `><D:prop><D:getetag/></D:prop><C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VEVENT"><C:time-range start="20261109T000000Z" end="20261116T000000Z"/></C:comp-filter></C:comp-filter></C:filter></C:calendar-query>`
	careWeekURL = "/api/care/week?from=2026-11-09"
	homeURL     = "/api/home"
)

// hrefsOf lists the objects of a collection.
func (e *env) hrefsOf(coll string) []string {
	e.tb.Helper()
	code, body := e.dav("PROPFIND", coll, "1", `<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:getetag/></D:prop></D:propfind>`)
	if code != 207 {
		e.tb.Fatalf("PROPFIND %s: %d", coll, code)
	}
	var out []string
	for _, m := range hrefRe.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

func multiget(hrefs []string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><C:calendar-multiget ` + nsRoot + `><D:prop><D:getetag/><C:calendar-data/></D:prop>`)
	for _, h := range hrefs {
		fmt.Fprintf(&b, "<D:href>%s</D:href>", h)
	}
	b.WriteString(`</C:calendar-multiget>`)
	return b.String()
}

func (e *env) syncToken(coll string) string {
	e.tb.Helper()
	code, body := e.dav("REPORT", coll, "", syncPrefix+syncSuffix)
	m := syncTokenRe.FindStringSubmatch(body)
	if code != 207 || m == nil {
		e.tb.Fatalf("sync %s: %d", coll, code)
	}
	return m[1]
}

// collections is the Care calendar and, to compare with, a local one.
func (e *env) collections() []struct{ name, path string } {
	return []struct{ name, path string }{{"care", e.care}, {"family", e.fam}}
}

func BenchmarkCareMultiget(b *testing.B) {
	e := newEnv(b)
	all := e.hrefsOf(e.care)
	for _, n := range []int{1, 10, 100} {
		if len(all) < n {
			b.Fatalf("the Care calendar has %d objects", len(all))
		}
		body := multiget(all[:n])
		b.Run(fmt.Sprintf("hrefs=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if code, _ := e.dav("REPORT", e.care, "", body); code != 207 {
					b.Fatalf("multiget: %d", code)
				}
			}
		})
	}
}

func BenchmarkSyncCollectionUnchanged(b *testing.B) {
	e := newEnv(b)
	for _, c := range e.collections() {
		body := syncPrefix + e.syncToken(c.path) + syncSuffix
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if code, _ := e.dav("REPORT", c.path, "", body); code != 207 {
					b.Fatalf("sync: %d", code)
				}
			}
		})
	}
}

func BenchmarkPropfindCalendarHome(b *testing.B) {
	e := newEnv(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code, _ := e.dav("PROPFIND", e.home, "1", homeProps); code != 207 {
			b.Fatalf("home: %d", code)
		}
	}
}

func BenchmarkPropfindCollection(b *testing.B) {
	e := newEnv(b)
	for _, c := range e.collections() {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if code, _ := e.dav("PROPFIND", c.path, "0", collProps); code != 207 {
					b.Fatalf("collection: %d", code)
				}
			}
		})
	}
}

func BenchmarkCalendarQueryWeek(b *testing.B) {
	e := newEnv(b)
	for _, c := range e.collections() {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if code, _ := e.dav("REPORT", c.path, "1", weekQuery); code != 207 {
					b.Fatalf("query: %d", code)
				}
			}
		})
	}
}

// benchConditional measures a versioned read: the 200 that carries the ETag and the 304 that answers with it.
func benchConditional(b *testing.B, url string) {
	e := newEnv(b)
	code, h := e.api(url)
	etag := h.Get("ETag")
	if code != 200 || etag == "" {
		b.Fatalf("%s: %d, etag %q", url, code, etag)
	}
	b.Run("200", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if code, _ := e.api(url); code != 200 {
				b.Fatalf("%s: %d", url, code)
			}
		}
	})
	b.Run("304", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if code, _ := e.api(url, "If-None-Match", etag); code != 304 {
				b.Fatalf("%s: %d", url, code)
			}
		}
	})
}

func BenchmarkCareWeek(b *testing.B) { benchConditional(b, careWeekURL) }
func BenchmarkHome(b *testing.B)     { benchConditional(b, homeURL) }

// median runs f n times and returns the median duration of one run.
func median(n int, f func()) time.Duration {
	ds := make([]time.Duration, n)
	for i := range ds {
		t0 := time.Now()
		f()
		ds[i] = time.Since(t0)
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	return ds[n/2]
}

// A multiget of n hrefs costs about n times one object, not n times the whole collection. The ceiling is far above the
// budget (50 ms for 100) because the machine may be loaded; building the calendar once per href would take seconds.
func TestCareMultigetIsLinear(t *testing.T) {
	e := newEnv(t)
	all := e.hrefsOf(e.care)
	if len(all) < 100 {
		t.Fatalf("the Care calendar has %d objects", len(all))
	}
	run := func(n int) time.Duration {
		body := multiget(all[:n])
		return median(5, func() {
			if code, _ := e.dav("REPORT", e.care, "", body); code != 207 {
				t.Fatalf("multiget: %d", code)
			}
		})
	}
	ten, hundred := run(10), run(100)
	t.Logf("multiget of 10: %v, of 100: %v", ten, hundred)
	if hundred > 500*time.Millisecond {
		t.Errorf("100 hrefs took %v", hundred)
	}
	if hundred > 20*ten+50*time.Millisecond {
		t.Errorf("not linear: 10 hrefs %v, 100 hrefs %v", ten, hundred)
	}
}

// A revalidation answers from the version of the inputs, so it costs less than the answer it stands for.
func TestNotModifiedIsCheap(t *testing.T) {
	e := newEnv(t)
	for _, url := range []string{careWeekURL, homeURL} {
		_, h := e.api(url)
		etag := h.Get("ETag")
		full := median(9, func() { e.api(url) })
		cheap := median(9, func() {
			if code, _ := e.api(url, "If-None-Match", etag); code != 304 {
				t.Fatalf("%s: %d", url, code)
			}
		})
		t.Logf("%s: 200 in %v, 304 in %v", url, full, cheap)
		if cheap > full {
			t.Errorf("%s: the 304 (%v) costs more than the 200 (%v)", url, cheap, full)
		}
	}
}

// @file devices_test.go
// @description Tests of device passwords through the router: creation for each platform (QR kinds, the Apple companion), listing, verification and its cache, touching, revoking, the one-time profile, limits and the query plans.
package devices

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"golang.org/x/crypto/bcrypt"

	"harbour/internal/household"
	"harbour/internal/testutil"
)

type fixture struct {
	s                                  *testutil.Server
	svc                                *Service
	now                                time.Time
	admin, adult, kid, other           *core.Record
	adminTok, adultTok, kidTok, otherT string
}

func newFixture(t *testing.T, publicURL string) *fixture {
	t.Helper()
	f := &fixture{now: time.Date(2026, 11, 9, 8, 0, 0, 0, time.UTC)}
	f.s = testutil.NewServer(t, func(app *tests.TestApp) {
		f.svc = New(app, func() string { return publicURL })
		f.svc.now = func() time.Time { return f.now }
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			RegisterRoutes(se.Router, f.svc)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, f.s.App)
	f.admin = testutil.CreateAdmin(t, f.s.App, "admin@example.org")
	f.adult = testutil.CreateAdult(t, f.s.App, "Mila@Example.org")
	f.kid = testutil.CreateKid(t, f.s.App, "nina@example.org")
	f.other = testutil.CreateAdult(t, f.s.App, "other@example.org")
	f.adminTok, f.adultTok, f.kidTok, f.otherT = testutil.Token(t, f.admin), testutil.Token(t, f.adult), testutil.Token(t, f.kid), testutil.Token(t, f.other)
	return f
}

func (f *fixture) call(method, url, tok, body string) (int, []byte) {
	rec := f.s.Do(testutil.Request{Method: method, URL: url, Token: tok, Body: body})
	return rec.Code, rec.Body.Bytes()
}

func (f *fixture) create(t *testing.T, tok, body string) Created {
	t.Helper()
	code, out := f.call("POST", "/api/devices", tok, body)
	if code != http.StatusCreated {
		t.Fatalf("create %s: %d %s", body, code, out)
	}
	var c Created
	if err := json.Unmarshal(out, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

const host = "https://home.example.org"

func TestCreateAndroidDeviceAnswersOnceWithDavx5Link(t *testing.T) {
	f := newFixture(t, host)
	c := f.create(t, f.adultTok, `{"name":"Fold phone","platform":"android"}`)
	if c.Device.Books != "all" || c.Device.Companion != "" || c.Device.LastSeenAt != "" || c.Device.RevokedAt != "" || c.Device.Platform != "android" {
		t.Errorf("device = %+v", c.Device)
	}
	if c.Username != "Mila@Example.org" || c.Server != host+"/dav/" || c.ProfileURL != "" {
		t.Errorf("answer = %+v", c)
	}
	id, secret, _ := strings.Cut(c.Password, ".")
	if id != c.Device.ID || len(secret) != 32 || secret != strings.ToLower(secret) {
		t.Errorf("password %q is not <id>.<32 lower-case base32 characters>", c.Password)
	}
	want := "davx5://Mila%40Example.org:" + c.Password + "@home.example.org/dav/"
	if c.QR.Kind != "davx5" || c.QR.Text != want {
		t.Errorf("qr = %+v, want %s", c.QR, want)
	}
	// The hash is stored, the secret is not.
	var hash string
	if err := f.s.App.DB().NewQuery("SELECT hash FROM devices WHERE id = {:id}").Bind(dbx.Params{"id": id}).Row(&hash); err != nil || !strings.HasPrefix(hash, "$2") || strings.Contains(hash, secret) {
		t.Errorf("hash = %q (%v)", hash, err)
	}
	if code, body := f.call("GET", "/api/devices", f.adultTok, ""); code != 200 || strings.Contains(string(body), secret) || strings.Contains(string(body), "hash") {
		t.Errorf("list leaked or failed: %d %s", code, body)
	}
}

func TestCreateValidationAndLimits(t *testing.T) {
	f := newFixture(t, host)
	for _, body := range []string{`{}`, `{"name":"x"}`, `{"name":"x","platform":"palm"}`, `{"name":"x","platform":"ios","books":"some"}`, `{"name":"` + strings.Repeat("a", 101) + `","platform":"other"}`} {
		if code, _ := f.call("POST", "/api/devices", f.adultTok, body); code != 400 {
			t.Errorf("%s: %d, want 400", body, code)
		}
	}
	if code, body := f.call("POST", "/api/devices", f.adultTok, `{"name":" ","platform":"other"}`); code != 400 || !strings.Contains(string(body), `"data":{"name":`) {
		t.Errorf("blank name: %d %s, want 400 naming the field", code, body)
	}
	if code, _ := f.call("POST", "/api/devices", "", `{"name":"x","platform":"other"}`); code != 401 {
		t.Errorf("anonymous: %d", code)
	}
	for i := 0; i < MaxLive; i++ {
		f.create(t, f.otherT, `{"name":"d","platform":"other"}`)
	}
	if code, _ := f.call("POST", "/api/devices", f.otherT, `{"name":"one too many","platform":"other"}`); code != 400 {
		t.Errorf("21st device: %d, want 400", code)
	}
	// A revoked device frees a place.
	_, list := f.call("GET", "/api/devices", f.otherT, "")
	var ds []Device
	_ = json.Unmarshal(list, &ds)
	if code, _ := f.call("DELETE", "/api/devices/"+ds[0].ID, f.otherT, ""); code != 204 {
		t.Fatal(code)
	}
	f.create(t, f.otherT, `{"name":"again","platform":"other"}`)
}

// Without HARBOUR_PUBLIC_URL or the household's own address, the address the browser used is the server address:
// the device's server, its QR code and the Apple profile all name it.
func TestWithoutAServerAddressTheRequestsAddressIsUsed(t *testing.T) {
	f := newFixture(t, "")
	const lan = "http://192.168.1.20:8070"
	do := func(method, url, tok, body string) (int, []byte) {
		rec := f.s.Do(testutil.Request{Method: method, URL: lan + url, Token: tok, Body: body})
		return rec.Code, rec.Body.Bytes()
	}
	code, out := do("POST", "/api/devices", f.adultTok, `{"name":"Fold","platform":"android"}`)
	var c Created
	if code != http.StatusCreated || json.Unmarshal(out, &c) != nil {
		t.Fatalf("create: %d %s", code, out)
	}
	if c.Server != lan+"/dav/" || !strings.HasSuffix(c.QR.Text, "@192.168.1.20:8070/dav/") {
		t.Errorf("answer = %+v", c)
	}

	code, out = do("POST", "/api/devices", f.adultTok, `{"name":"iPhone","platform":"ios"}`)
	c = Created{}
	if code != http.StatusCreated || json.Unmarshal(out, &c) != nil || !strings.HasPrefix(c.ProfileURL, lan+"/api/devices/setup/") {
		t.Fatalf("apple: %d %s", code, out)
	}
	code, out = do("GET", strings.TrimPrefix(c.ProfileURL, lan), "", "")
	if p := string(out); code != 200 || !strings.Contains(p, "<string>192.168.1.20</string>") || !strings.Contains(p, "<integer>8070</integer>") || !strings.Contains(p, "<false/>") {
		t.Errorf("profile: %d %s", code, out)
	}

	// Behind a proxy that says https, the address is https.
	rec := f.s.Do(testutil.Request{Method: "POST", URL: "http://home.example.org/api/devices", Token: f.adultTok, Body: `{"name":"T","platform":"thunderbird"}`, Headers: map[string]string{"X-Forwarded-Proto": "https"}})
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"server":"https://home.example.org/dav/"`) {
		t.Errorf("behind a proxy: %d %s", rec.Code, rec.Body)
	}
}

func TestAppleDeviceGetsACompanionForOnlyMineAndAOneTimeProfile(t *testing.T) {
	f := newFixture(t, host)
	c := f.create(t, f.adultTok, `{"name":"Mila iPhone","platform":"ios"}`)
	if c.Device.Books != "family" || c.QR.Kind != "apple-profile" || c.QR.Text != c.ProfileURL || !strings.HasPrefix(c.QR.Text, host+"/api/devices/setup/") {
		t.Fatalf("created = %+v", c)
	}
	code, body := f.call("GET", "/api/devices", f.adultTok, "")
	var ds []Device
	_ = json.Unmarshal(body, &ds)
	if code != 200 || len(ds) != 2 {
		t.Fatalf("list: %d %s", code, body)
	}
	var comp Device
	for _, d := range ds {
		if d.Companion != "" {
			comp = d
		}
	}
	if comp.Books != "mine" || comp.Companion != c.Device.ID || comp.Name != "Mila iPhone · Only mine" || comp.Platform != "ios" {
		t.Errorf("companion = %+v", comp)
	}

	// The profile: once, without signing in.
	token := strings.TrimPrefix(c.ProfileURL, host)
	rec := f.s.Do(testutil.Request{Method: "GET", URL: token})
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/x-apple-aspen-config" || !strings.Contains(rec.Header().Get("Content-Disposition"), "Harbour.mobileconfig") {
		t.Fatalf("profile: %d %v", rec.Code, rec.Header())
	}
	p := rec.Body.String()
	for _, want := range []string{"com.apple.caldav.account", "com.apple.carddav.account", "<string>" + c.Password + "</string>", "<key>CalDAVHostName</key>", "<string>home.example.org</string>",
		"/dav/principals/" + f.adult.Id + "/", "<integer>443</integer>", "<string>" + comp.ID + "."} {
		if !strings.Contains(p, want) {
			t.Errorf("profile lacks %s", want)
		}
	}
	if strings.Count(p, "com.apple.carddav.account") != 2 {
		t.Error("an adult's Apple device with both books has two CardDAV accounts")
	}
	if code, _ := f.call("GET", token, "", ""); code != 404 {
		t.Errorf("second fetch: %d, want 404", code)
	}
	var left string
	_ = f.s.App.DB().NewQuery("SELECT setupHash || setupSealed || setupExpiresAt FROM devices WHERE id = {:id}").Bind(dbx.Params{"id": c.Device.ID}).Row(&left)
	if left != "" {
		t.Errorf("setup left behind: %q", left)
	}
	// The passwords of both rows work.
	if _, err := f.svc.Verify(f.adult.Id, c.Password); err != nil {
		t.Error(err)
	}

	// An expired token and a revoked device answer 404 too.
	c2 := f.create(t, f.adultTok, `{"name":"Old","platform":"macos","books":"family"}`)
	f.now = f.now.Add(SetupTTL + time.Second)
	if code, _ := f.call("GET", strings.TrimPrefix(c2.ProfileURL, host), "", ""); code != 404 {
		t.Errorf("expired: %d", code)
	}
	c3 := f.create(t, f.adultTok, `{"name":"Lost","platform":"ios"}`)
	if code, _ := f.call("DELETE", "/api/devices/"+c3.Device.ID, f.adultTok, ""); code != 204 {
		t.Fatal(code)
	}
	if code, _ := f.call("GET", strings.TrimPrefix(c3.ProfileURL, host), "", ""); code != 404 {
		t.Errorf("revoked: %d", code)
	}
	if code, _ := f.call("GET", "/api/devices/setup/"+strings.Repeat("0", 32), "", ""); code != 404 {
		t.Errorf("unknown: %d", code)
	}
}

// A kid does not sign in: no device password, however it is asked, and no row is written.
func TestAKidGetsNoDevicePassword(t *testing.T) {
	f := newFixture(t, host)
	if code, body := f.call("POST", "/api/devices", f.kidTok, `{"name":"Nina tablet","platform":"ios","books":"all"}`); code != 403 {
		t.Errorf("a kid's device = %d %s, want 403", code, body)
	}
	if _, err := f.svc.Create(t.Context(), personOf(t, f.kid), CreateInput{Name: "Nina tablet", Platform: "other"}); err == nil {
		t.Error("the service made a device for a kid")
	}
	var n int
	_ = f.s.App.DB().NewQuery("SELECT COUNT(*) FROM devices WHERE user = {:u}").Bind(dbx.Params{"u": f.kid.Id}).Row(&n)
	if n != 0 {
		t.Errorf("a kid has %d device rows", n)
	}
}

func TestThunderbirdGetsAURL(t *testing.T) {
	f := newFixture(t, host)
	tb := f.create(t, f.adultTok, `{"name":"Laptop","platform":"thunderbird","books":"mine"}`)
	if tb.QR.Kind != "url" || tb.QR.Text != host+"/dav/" || tb.Device.Books != "mine" {
		t.Errorf("thunderbird = %+v", tb)
	}
}

func TestVerifyChecksUserSecretRevocationAndCachesTheHash(t *testing.T) {
	f := newFixture(t, host)
	c := f.create(t, f.adultTok, `{"name":"Phone","platform":"android"}`)
	var hashes atomic.Int32
	compareHash = func(h, p []byte) error { hashes.Add(1); return bcrypt.CompareHashAndPassword(h, p) }
	t.Cleanup(func() { compareHash = bcrypt.CompareHashAndPassword })

	for _, user := range []string{"mila@example.org", " MILA@EXAMPLE.ORG ", f.adult.Id} {
		cred, err := f.svc.Verify(user, c.Password)
		if err != nil || cred.UserID != f.adult.Id || cred.DeviceID != c.Device.ID || cred.Books != "all" {
			t.Errorf("verify as %q: %+v %v", user, cred, err)
		}
	}
	if hashes.Load() != 1 {
		t.Errorf("bcrypt ran %d times for three requests; the cache must answer the second and third", hashes.Load())
	}
	id := c.Device.ID
	bad := []struct{ user, pass string }{
		{"mila@example.org", id + ".wrongsecret"}, {"other@example.org", c.Password}, {"mila@example.org", "nodot"}, {"mila@example.org", "x." + strings.Split(c.Password, ".")[1]},
		{"", c.Password}, {"mila@example.org", id + "."}, {"mila@example.org", strings.Repeat("a", 40) + ".b"},
	}
	for _, b := range bad {
		if _, err := f.svc.Verify(b.user, b.pass); !IsBadCredentials(err) {
			t.Errorf("verify(%q, %q) = %v, want bad credentials", b.user, b.pass, err)
		}
	}
	// The account password is not a device password.
	if _, err := f.svc.Verify("mila@example.org", testutil.Password); err == nil {
		t.Error("the account password was accepted")
	}
	// A changed row invalidates the cache: a hash replaced behind the cache's back is checked again.
	if _, err := f.s.App.DB().NewQuery("UPDATE devices SET hash = {:h} WHERE id = {:id}").Bind(dbx.Params{"h": "$2a$10$abcdefghijklmnopqrstuuOQf1QqP0wZBbPjv3E8m7P1Zq0r0uUe2", "id": id}).Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Verify("mila@example.org", c.Password); err == nil {
		t.Error("a password whose hash changed was accepted from the cache")
	}
	// A person without an e-mail address signs in with the user id.
	noMail := testutil.CreatePerson(t, f.s.App, testutil.Person{Name: "Oma"})
	cred, err := f.svc.Create(t.Context(), personOf(t, noMail), CreateInput{Name: "Oma phone", Platform: "other"})
	if err != nil || cred.Username != noMail.Id {
		t.Fatalf("create without e-mail: %+v %v", cred, err)
	}
	if _, err := f.svc.Verify("", cred.Password); err == nil {
		t.Error("an empty user name was accepted")
	}
	if _, err := f.svc.Verify(noMail.Id, cred.Password); err != nil {
		t.Error(err)
	}
}

func TestRevokingStopsTheNextRequestAndTakesTheCompanion(t *testing.T) {
	f := newFixture(t, host)
	c := f.create(t, f.adultTok, `{"name":"iPhone","platform":"ios"}`)
	_, body := f.call("GET", "/api/devices", f.adultTok, "")
	var ds []Device
	_ = json.Unmarshal(body, &ds)
	var comp Device
	for _, d := range ds {
		if d.Companion != "" {
			comp = d
		}
	}
	if _, err := f.svc.Verify(f.adult.Id, c.Password); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.call("DELETE", "/api/devices/"+c.Device.ID, f.otherT, ""); code != 404 {
		t.Errorf("another person's device: %d, want 404", code)
	}
	if code, _ := f.call("DELETE", "/api/devices/"+c.Device.ID, f.kidTok, ""); code != 404 {
		t.Errorf("a kid revoking an adult's device: %d, want 404", code)
	}
	if code, _ := f.call("DELETE", "/api/devices/"+c.Device.ID, f.adultTok, ""); code != 204 {
		t.Fatal(code)
	}
	if _, err := f.svc.Verify(f.adult.Id, c.Password); !IsBadCredentials(err) {
		t.Errorf("a revoked device still signs in: %v", err)
	}
	var companionHash, revoked string
	_ = f.s.App.DB().NewQuery("SELECT hash, revokedAt FROM devices WHERE id = {:id}").Bind(dbx.Params{"id": comp.ID}).Row(&companionHash)
	_ = f.s.App.DB().NewQuery("SELECT revokedAt FROM devices WHERE id = {:id}").Bind(dbx.Params{"id": comp.ID}).Row(&revoked)
	if companionHash != "" || revoked == "" {
		t.Errorf("the companion was not revoked: hash %q revokedAt %q", companionHash, revoked)
	}
	// Revoked devices stay listed for 30 days, then disappear; the purge deletes them.
	_, body = f.call("GET", "/api/devices", f.adultTok, "")
	_ = json.Unmarshal(body, &ds)
	if len(ds) != 2 || ds[0].RevokedAt == "" {
		t.Errorf("revoked devices are listed with revokedAt: %+v", ds)
	}
	f.now = f.now.Add(RevokedKept + time.Hour)
	_, body = f.call("GET", "/api/devices", f.adultTok, "")
	ds = nil
	_ = json.Unmarshal(body, &ds)
	if len(ds) != 0 {
		t.Errorf("after 30 days: %+v", ds)
	}
	if n, err := f.svc.PurgeRevoked(t.Context(), RevokedKept); err != nil || n != 2 {
		t.Errorf("purge = %d, %v", n, err)
	}
	// An admin may revoke anyone's device (a lost phone of another adult).
	k := f.create(t, f.adultTok, `{"name":"Mila phone","platform":"android"}`)
	if code, _ := f.call("DELETE", "/api/devices/"+k.Device.ID, f.adminTok, ""); code != 204 {
		t.Errorf("admin revoke: %d", code)
	}
	if _, err := f.svc.Verify(f.adult.Id, k.Password); err == nil {
		t.Error("the revoked device still signs in")
	}
}

func TestRenameAndTheAdminList(t *testing.T) {
	f := newFixture(t, host)
	c := f.create(t, f.adultTok, `{"name":"iPhone","platform":"ios"}`)
	code, body := f.call("PATCH", "/api/devices/"+c.Device.ID, f.adultTok, `{"name":"Mila's iPhone"}`)
	var d Device
	_ = json.Unmarshal(body, &d)
	if code != 200 || d.Name != "Mila's iPhone" {
		t.Fatalf("rename: %d %s", code, body)
	}
	var comp string
	_ = f.s.App.DB().NewQuery("SELECT name FROM devices WHERE companion = {:id}").Bind(dbx.Params{"id": c.Device.ID}).Row(&comp)
	if comp != "Mila's iPhone · Only mine" {
		t.Errorf("companion name = %q", comp)
	}
	if code, body := f.call("PATCH", "/api/devices/"+c.Device.ID, f.adultTok, `{"name":""}`); code != 400 || !strings.Contains(string(body), `"data":{"name":`) {
		t.Errorf("empty name: %d %s, want 400 naming the field", code, body)
	}
	if code, _ := f.call("PATCH", "/api/devices/"+c.Device.ID, f.otherT, `{"name":"mine now"}`); code != 404 {
		t.Errorf("someone else's: %d", code)
	}

	f.create(t, f.adminTok, `{"name":"Jelle","platform":"other"}`)
	if code, _ := f.call("GET", "/api/household/devices", f.adultTok, ""); code != 403 {
		t.Errorf("a non-admin adult: %d", code)
	}
	code, body = f.call("GET", "/api/household/devices", f.adminTok, "")
	var all []HouseholdDevice
	_ = json.Unmarshal(body, &all)
	if code != 200 || len(all) != 2 || all[0].User == "" {
		t.Errorf("household list: %d %s", code, body)
	}
}

func TestTouchWritesLastSeenAtMostOnceAMinute(t *testing.T) {
	f := newFixture(t, host)
	c := f.create(t, f.adultTok, `{"name":"Phone","platform":"android"}`)
	cred, err := f.svc.Verify(f.adult.Id, c.Password)
	if err != nil {
		t.Fatal(err)
	}
	seen := func() (string, string) {
		var r struct {
			At     string `db:"at"`
			Client string `db:"client"`
		}
		if err := f.s.App.DB().NewQuery("SELECT COALESCE(lastSeenAt, '') AS at, lastClient AS client FROM devices WHERE id = {:id}").Bind(dbx.Params{"id": c.Device.ID}).One(&r); err != nil {
			t.Fatal(err)
		}
		return r.At, r.Client
	}
	f.svc.Touch(cred, "DAVx5/4.4.2 (dav4jvm; okhttp/4.12)")
	at, client := seen()
	if !strings.HasPrefix(at, "2026-11-09 08:00:00") || client != "davx5" {
		t.Errorf("first touch: %q %q", at, client)
	}
	f.now = f.now.Add(30 * time.Second)
	f.svc.Touch(cred, "iOS/18.1 dataaccessd/1.0")
	if at2, client2 := seen(); at2 != at || client2 != "davx5" {
		t.Errorf("a second touch within a minute wrote: %q %q", at2, client2)
	}
	f.now = f.now.Add(31 * time.Second)
	f.svc.Touch(cred, "iOS/18.1 dataaccessd/1.0")
	if at3, client3 := seen(); at3 == at || client3 != "ios" {
		t.Errorf("a touch after a minute did not write: %q %q", at3, client3)
	}
}

func TestALongNameShortensTheCompanionsNameInsteadOfFailing(t *testing.T) {
	f := newFixture(t, host)
	long := strings.Repeat("é", 100)
	c := f.create(t, f.adultTok, `{"name":"`+long+`","platform":"ios"}`)
	check := func(when string) {
		code, body := f.call("GET", "/api/devices", f.adultTok, "")
		var ds []Device
		_ = json.Unmarshal(body, &ds)
		if code != 200 || len(ds) != 2 {
			t.Fatalf("%s list: %d %s", when, code, body)
		}
		for _, d := range ds {
			if d.Companion != "" && (len([]rune(d.Name)) > 100 || !strings.HasSuffix(d.Name, " · Only mine")) {
				t.Errorf("%s companion = %q", when, d.Name)
			}
		}
	}
	check("create")
	if code, body := f.call("PATCH", "/api/devices/"+c.Device.ID, f.adultTok, `{"name":"`+long+`"}`); code != 200 {
		t.Fatalf("rename: %d %s", code, body)
	}
	check("rename")
}

func TestClientOf(t *testing.T) {
	for ua, want := range map[string]string{
		"DAVx5/4.4.2 (dav4jvm; okhttp/4.12.0) Android/14":                      "davx5",
		"iOS/18.1 (22B83) dataaccessd/1.0":                                     "ios",
		"macOS/15.1 (24B83) CalendarAgent/1000":                                "macos",
		"Mac OS X/10.15.7 (19H2026) CalendarAgent/950":                         "macos",
		"Mozilla/5.0 Gecko/20100101 Thunderbird/128.4.0":                       "thunderbird",
		"Mozilla/5.0 (X11; Linux x86_64) Lightning/102.0 Thunderbird/102.15.1": "thunderbird",
		"curl/8.1": "other",
		"":         "other",
	} {
		if got := ClientOf(ua); got != want {
			t.Errorf("ClientOf(%q) = %s, want %s", ua, got, want)
		}
	}
}

func TestQueryPlans(t *testing.T) {
	f := newFixture(t, host)
	for name, c := range map[string]struct{ q, index string }{
		"list":       {"SELECT id FROM devices WHERE user = {:u} AND (revokedAt = '' OR revokedAt > {:since}) ORDER BY created DESC", "idx_devices_user"},
		"count live": {"SELECT COUNT(*) FROM devices WHERE user = {:u} AND revokedAt = '' AND companion = ''", "idx_devices_user"},
		"setup":      {"SELECT id FROM devices WHERE setupHash = {:h} AND setupHash != '' AND revokedAt = ''", "idx_devices_setup"},
		"verify":     {"SELECT d.hash FROM devices d JOIN users u ON u.id = d.user WHERE d.id = {:h} AND d.revokedAt = ''", "sqlite_autoindex_devices_1"},
	} {
		q := c.q
		plan := testutil.ExplainPlan(t, f.s.App, q, dbx.Params{"u": "x", "since": "x", "h": "x"})
		if !strings.Contains(plan, c.index) {
			t.Errorf("%s does not use "+c.index+":\n%s", name, plan)
		}
		if strings.Contains(plan, "SCAN devices") {
			t.Errorf("%s scans devices:\n%s", name, plan)
		}
	}
}

func personOf(t *testing.T, rec *core.Record) *household.Person {
	t.Helper()
	return &household.Person{ID: rec.Id, Name: rec.GetString("name"), Role: household.Role(rec.GetString("role")), Email: rec.Email()}
}

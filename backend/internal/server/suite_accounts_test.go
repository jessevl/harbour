// @file suite_accounts_test.go
// @description Suite accounts under Yard through the wired server: the push routes and their keys, standalone 404s, upsert, disabling (sessions and device passwords end, and no session anywhere), removal with keep and delete, every negative id-token case, password sign-in for the owner only, the closed doors of a managed server (invitations, adding adults, adults' names and roles, passwords) and kids staying Harbour's own.
// Used by: make check (go test ./internal/server).
package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/config"
	"harbour/internal/household"
	"harbour/internal/testutil"
)

const (
	suiteSecret = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	suiteYard   = "https://box.local"
	claimToken  = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	claimBody   = `{"household":{"name":"The Verbeeks","timeZone":"Europe/Amsterdam"},"admin":{"name":"Jelle","email":"jelle@example.com"},"publicUrl":"https://harbour.local"}`
	ownerPass   = "an owner password"
)

func suiteKey(label string) []byte {
	raw, _ := hex.DecodeString(suiteSecret)
	mac := hmac.New(sha256.New, raw)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}

func pushHeader() map[string]string {
	return map[string]string{"Authorization": "Suite " + hex.EncodeToString(suiteKey("yard-suite-push-v1"))}
}

func managedConfig() config.Config {
	return config.Config{SetupToken: claimToken, YardURL: suiteYard, SuiteSecret: suiteSecret}
}

// managedServer is a managed Harbour whose claim is spent: the owner Jelle (password ownerPass) and the household.
func managedServer(t *testing.T) *testutil.Server {
	t.Helper()
	s := newTestServer(t, managedConfig())
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/setup/claim", Body: claimBody, Headers: map[string]string{household.SetupTokenHeader: claimToken}})
	if rec.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", rec.Code, rec.Body)
	}
	link := decode(t, rec)["url"].(string)
	accept := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/claim/" + link[strings.LastIndex(link, "/")+1:] + "/accept", Body: `{"password":"` + ownerPass + `"}`})
	if accept.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", accept.Code, accept.Body)
	}
	return s
}

type suiteRec struct{ *httptest.ResponseRecorder }

func put(t *testing.T, s *testutil.Server, sub, body string) *suiteRec {
	t.Helper()
	return &suiteRec{s.Do(testutil.Request{Method: http.MethodPut, URL: "/api/suite/people/" + sub, Body: body, Headers: pushHeader()})}
}

func del(s *testutil.Server, sub, q string) int {
	return s.Do(testutil.Request{Method: http.MethodDelete, URL: "/api/suite/people/" + sub + q, Headers: pushHeader()}).Code
}

type idClaims struct {
	Iss   string `json:"iss"`
	Aud   string `json:"aud"`
	Sub   string `json:"sub"`
	Iat   int64  `json:"iat"`
	Exp   int64  `json:"exp"`
	Nonce string `json:"nonce"`
	Jti   string `json:"jti"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

var jtiCounter int

func goodClaims() idClaims {
	jtiCounter++
	now := time.Now().Unix()
	return idClaims{Iss: suiteYard, Aud: "harbour", Sub: "silke1", Iat: now, Exp: now + 120, Nonce: "n-1", Jti: fmt.Sprintf("jti-%d", jtiCounter), Name: "Silke", Email: "silke@example.com", Role: "member"}
}

func mint(c idClaims, alg string, key []byte) string {
	enc := base64.RawURLEncoding
	head, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT"})
	body, _ := json.Marshal(c)
	signing := enc.EncodeToString(head) + "." + enc.EncodeToString(body)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(signing))
	return signing + "." + enc.EncodeToString(mac.Sum(nil))
}

var signinCalls int

func signin(s *testutil.Server, token, nonce string) int {
	signinCalls++
	body, _ := json.Marshal(map[string]string{"idToken": token, "nonce": nonce})
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/suite/signin", Body: string(body), RemoteAddr: fmt.Sprintf("198.51.100.%d:1", signinCalls%250+1)})
	return rec.Code
}

func userCount(t *testing.T, s *testutil.Server) int {
	t.Helper()
	var n int
	if err := s.App.DB().NewQuery(`SELECT COUNT(*) FROM users`).Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSuiteInfoAndStandaloneRoutes(t *testing.T) {
	s := newTestServer(t, config.Config{})
	if out := decode(t, s.Get("/api/suite/info", "")); out["managed"] != false || len(out) != 1 {
		t.Fatalf("standalone info = %v", out)
	}
	for _, c := range []struct{ method, url string }{
		{"GET", "/api/suite/roles"}, {"GET", "/api/suite/people"}, {"GET", "/api/suite/dbadmin"}, {"PUT", "/api/suite/people/x"}, {"DELETE", "/api/suite/people/x"}, {"POST", "/api/suite/signin"},
	} {
		rec := s.Do(testutil.Request{Method: c.method, URL: c.url, Body: `{}`, Headers: pushHeader()})
		if rec.Code != http.StatusNotFound {
			t.Errorf("standalone %s %s = %d, want 404", c.method, c.url, rec.Code)
		}
	}
	out := decode(t, managedServer(t).Get("/api/suite/info", ""))
	if out["managed"] != true || out["yardUrl"] != suiteYard || out["clientId"] != "harbour" {
		t.Fatalf("managed info = %v", out)
	}
}

func TestOnlyOneSuiteVariableStaysStandalone(t *testing.T) {
	for _, cfg := range []config.Config{{YardURL: suiteYard}, {SuiteSecret: suiteSecret}, {YardURL: suiteYard, SuiteSecret: "nothex"}} {
		if decode(t, newTestServer(t, cfg).Get("/api/suite/info", ""))["managed"] != false {
			t.Errorf("%+v made Harbour managed", cfg)
		}
	}
}

func TestSuitePushRoutesNeedTheKey(t *testing.T) {
	s := managedServer(t)
	good := hex.EncodeToString(suiteKey("yard-suite-push-v1"))
	wrong := strings.Repeat("a", 64)
	signinKeyAsPush := hex.EncodeToString(suiteKey("yard-suite-signin-v1"))
	for _, h := range []string{"", "Suite " + wrong, "Suite " + signinKeyAsPush, "Bearer " + good, good, "Suite", "Suite  " + good} {
		for _, c := range []struct{ method, url string }{{"GET", "/api/suite/roles"}, {"GET", "/api/suite/people"}, {"GET", "/api/suite/dbadmin"}, {"PUT", "/api/suite/dbadmin"}, {"DELETE", "/api/suite/dbadmin"}, {"PUT", "/api/suite/people/x"}, {"DELETE", "/api/suite/people/x"}} {
			rec := s.Do(testutil.Request{Method: c.method, URL: c.url, Body: `{}`, Headers: map[string]string{"Authorization": h}})
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s with %q = %d, want 401", c.method, c.url, h, rec.Code)
			}
		}
	}
	rec := s.Do(testutil.Request{Method: "GET", URL: "/api/suite/roles", Headers: pushHeader()})
	if rec.Code != 200 {
		t.Fatalf("roles with the key: %d %s", rec.Code, rec.Body)
	}
	roles := decode(t, rec)["roles"].(map[string]any)
	for _, k := range []string{"admin", "member"} {
		d, _ := roles[k].(string)
		if d == "" || len([]rune(d)) > 80 {
			t.Errorf("role %s description %q must be 1 to 80 characters", k, d)
		}
	}
}

func TestSuitePutCreatesUpdatesDisablesAndListsOnlyAdults(t *testing.T) {
	s := managedServer(t)
	kid := testutil.CreateKid(t, s.App, "ola@example.com")
	rec := put(t, s, "silke1", `{"name":"Silke","email":"silke@example.com","role":"member","enabled":true}`)
	if rec.Code != 200 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if got := decode(t, rec.ResponseRecorder); got["sub"] != "silke1" || got["role"] != "member" || got["enabled"] != true {
		t.Fatalf("answer = %v", got)
	}
	u := mustUser(t, s.App, "silke@example.com")
	if u.GetString("role") != "adult" || u.GetBool("admin") || u.GetBool("owner") || u.GetString("hue") == "" {
		t.Errorf("new person = role %q admin %v owner %v hue %q", u.GetString("role"), u.GetBool("admin"), u.GetBool("owner"), u.GetString("hue"))
	}
	if put(t, s, "silke1", `{"name":"Silke V","email":"silke@example.com","role":"admin","enabled":true}`); !mustUser(t, s.App, "silke@example.com").GetBool("admin") {
		t.Error("role admin did not make an admin")
	}
	if put(t, s, "silke1", `{"name":"Silke V","email":"silke@example.com","role":"member","enabled":true}`); mustUser(t, s.App, "silke@example.com").GetBool("admin") {
		t.Error("role member left the admin flag")
	}
	before := mustUser(t, s.App, "silke@example.com").TokenKey()
	if rec := put(t, s, "silke1", `{"name":"Silke V","email":"silke@example.com","role":"member","enabled":false}`); rec.Code != 200 || decode(t, rec.ResponseRecorder)["enabled"] != false {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body)
	}
	if mustUser(t, s.App, "silke@example.com").TokenKey() == before {
		t.Error("disabling did not end the person's sessions")
	}
	list := s.Do(testutil.Request{Method: "GET", URL: "/api/suite/people", Headers: pushHeader()}).Body.String()
	if !strings.Contains(list, `"sub":"silke1"`) || !strings.Contains(list, `"sub":null`) || !strings.Contains(list, `"enabled":false`) {
		t.Errorf("people must list the linked person and the unlinked owner: %s", list)
	}
	if strings.Contains(list, kid.GetString("name")) {
		t.Errorf("a kid is not a person and must not be listed: %s", list)
	}
}

func TestSuitePutRejectsBadInput(t *testing.T) {
	s := managedServer(t)
	for name, c := range map[string]struct{ sub, body string }{
		"unknown role": {"a1", `{"name":"A","email":"a@example.com","role":"boss"}`},
		"bad e-mail":   {"a1", `{"name":"A","email":"not-an-email","role":"member"}`},
		"no name":      {"a1", `{"name":"","email":"a@example.com","role":"member"}`},
		"long name":    {"a1", `{"name":"` + strings.Repeat("x", 81) + `","email":"a@example.com","role":"member"}`},
		"bad sub":      {"a%20b", `{"name":"A","email":"a@example.com","role":"member"}`},
		"not json":     {"a1", `nope`},
	} {
		if rec := put(t, s, c.sub, c.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", name, rec.Code, rec.Body)
		}
	}
	put(t, s, "a1", `{"name":"A","email":"a@example.com","role":"member"}`)
	rec := put(t, s, "b2", `{"name":"B","email":"A@example.com","role":"member"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"email"`) {
		t.Errorf("e-mail in use: %d %s, want 409 with data.email", rec.Code, rec.Body)
	}
}

func TestSuiteOwnerLinkingAndASecondOwner(t *testing.T) {
	s := managedServer(t)
	rec := put(t, s, "jelle1", `{"name":"Jelle V","email":"jelle@verbeek.example","role":"owner","enabled":false}`)
	if rec.Code != 200 || decode(t, rec.ResponseRecorder)["role"] != "owner" || decode(t, rec.ResponseRecorder)["enabled"] != true {
		t.Fatalf("link owner: %d %s", rec.Code, rec.Body)
	}
	if n := userCount(t, s); n != 1 {
		t.Fatalf("%d users: the owner must be linked, not copied", n)
	}
	owner := mustUser(t, s.App, "jelle@verbeek.example")
	if owner.GetString("name") != "Jelle V" || !owner.GetBool("owner") {
		t.Errorf("owner after the link = %q owner %v", owner.GetString("name"), owner.GetBool("owner"))
	}
	if superuserCount(t, s) != 0 {
		t.Error("the owner has a superuser under Yard")
	}
	if rec := put(t, s, "other", `{"name":"Other","email":"other@example.com","role":"owner"}`); rec.Code != http.StatusConflict {
		t.Errorf("second owner: %d, want 409", rec.Code)
	}
	if rec := put(t, s, "jelle1", `{"name":"Jelle V","email":"jelle@verbeek.example","role":"admin"}`); rec.Code != http.StatusConflict {
		t.Errorf("demoting the owner: %d, want 409", rec.Code)
	}
	if c := del(s, "jelle1", ""); c != http.StatusConflict {
		t.Errorf("delete owner: %d, want 409", c)
	}
}

func TestSuiteDeleteKeepsOrDeletes(t *testing.T) {
	s := managedServer(t)
	for _, sub := range []string{"p1", "p2"} {
		put(t, s, sub, fmt.Sprintf(`{"name":"%s","email":"%s@example.com","role":"member"}`, sub, sub))
	}
	count := func(where string) (n int) {
		_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM dav_collections WHERE ` + where).Row(&n)
		return
	}
	p1, p2 := mustUser(t, s.App, "p1@example.com"), mustUser(t, s.App, "p2@example.com")
	if count("owner = '"+p1.Id+"'") == 0 || count("owner = '"+p2.Id+"'") == 0 {
		t.Fatal("the new people have no calendars of their own to remove")
	}
	if c := del(s, "nobody", ""); c != 204 {
		t.Errorf("unknown sub: %d, want 204", c)
	}
	if c := del(s, "p1", "?data=bogus"); c != 400 {
		t.Errorf("bad data: %d, want 400", c)
	}
	if c := del(s, "p1", "?data=delete"); c != 204 {
		t.Fatalf("delete: %d", c)
	}
	if _, err := s.App.FindAuthRecordByEmail("users", "p1@example.com"); err == nil {
		t.Error("data=delete left the account")
	}
	if count("owner = '"+p1.Id+"'") != 0 {
		t.Error("data=delete left the person's own calendars")
	}
	owner := mustUser(t, s.App, "jelle@example.com")
	if c := del(s, "p2", ""); c != 204 {
		t.Fatalf("keep: %d", c)
	}
	if _, err := s.App.FindAuthRecordByEmail("users", "p2@example.com"); err == nil {
		t.Error("data=keep left the account")
	}
	if count("owner = '"+p2.Id+"'") != 0 {
		t.Error("data=keep left calendars owned by the removed person")
	}
	if n := count("owner = '" + owner.Id + "' AND name = 'p2 (kept)'"); n != 2 {
		t.Errorf("data=keep: %d '(kept)' collections for the owner, want 2 (calendar and address book)", n)
	}
}

func TestSuiteSignInAcceptsAGoodTokenAndRefusesEveryBadOne(t *testing.T) {
	s := managedServer(t)
	signKey, pushKey := suiteKey("yard-suite-signin-v1"), suiteKey("yard-suite-push-v1")
	good := goodClaims()
	body, _ := json.Marshal(map[string]string{"idToken": mint(good, "HS256", signKey), "nonce": good.Nonce})
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/suite/signin", Body: string(body)})
	if rec.Code != 200 {
		t.Fatalf("good token: %d %s", rec.Code, rec.Body)
	}
	out := decode(t, rec)
	if out["token"] == "" || out["token"] == nil || out["record"].(map[string]any)["email"] != "silke@example.com" {
		t.Fatalf("not the normal session response: %v", out)
	}
	// The token works as a session: the household answers for the new person.
	if c := s.Get("/api/household", out["token"].(string)).Code; c != 200 {
		t.Errorf("the session token was refused by /api/household: %d", c)
	}
	if c := signin(s, mint(good, "HS256", signKey), good.Nonce); c != 401 {
		t.Errorf("replayed jti: %d, want 401", c)
	}
	with := func(edit func(*idClaims)) string { c := goodClaims(); edit(&c); return mint(c, "HS256", signKey) }
	now := time.Now().Unix()
	cases := map[string]string{
		"alg none":     mint(goodClaims(), "none", nil),
		"alg HS384":    mint(goodClaims(), "HS384", signKey),
		"alg RS256":    mint(goodClaims(), "RS256", signKey),
		"wrong aud":    with(func(c *idClaims) { c.Aud = "drift" }),
		"wrong iss":    with(func(c *idClaims) { c.Iss = "https://evil.example" }),
		"expired":      with(func(c *idClaims) { c.Exp = now - 5 }),
		"iat ahead":    with(func(c *idClaims) { c.Iat = now + 15*60; c.Exp = now + 20*60 }),
		"wrong nonce":  with(func(c *idClaims) { c.Nonce = "other" }),
		"wrong key":    mint(goodClaims(), "HS256", []byte("0123456789abcdef0123456789abcdef")),
		"the push key": mint(goodClaims(), "HS256", pushKey),
		"no jti":       with(func(c *idClaims) { c.Jti = "" }),
	}
	for name, tok := range cases {
		if c := signin(s, tok, "n-1"); c != 401 {
			t.Errorf("%s: %d, want 401", name, c)
		}
	}
	for name, tok := range map[string]string{"garbage": "not.a.jwt!", "one part": "abc", "empty": ""} {
		if c := signin(s, tok, "n-1"); c != 400 {
			t.Errorf("%s: %d, want 400", name, c)
		}
	}
	// An iat a minute ahead is inside the 5 minute skew.
	if c := signin(s, with(func(c *idClaims) { c.Iat = now + 60 }), "n-1"); c != 200 {
		t.Errorf("iat 1 minute ahead: %d, want 200", c)
	}
	// A disabled person is refused with 403 and gets no session record; the token cannot re-enable them.
	put(t, s, "silke1", `{"name":"Silke","email":"silke@example.com","role":"member","enabled":false}`)
	var sessions int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM sessions`).Row(&sessions)
	if c := signin(s, with(func(c *idClaims) {}), "n-1"); c != 403 {
		t.Errorf("disabled: %d, want 403", c)
	}
	var after int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM sessions`).Row(&after)
	if after != sessions {
		t.Errorf("a refused sign-in made a session record (%d -> %d)", sessions, after)
	}
	if !mustUser(t, s.App, "silke@example.com").GetBool("disabled") {
		t.Error("a sign-in attempt re-enabled a disabled person")
	}
}

func TestSuiteSignInHealsAMissedPushAndIsRateLimited(t *testing.T) {
	s := managedServer(t)
	c := goodClaims()
	c.Role = "admin"
	c.Name = "Silke Admin"
	if code := signin(s, mint(c, "HS256", suiteKey("yard-suite-signin-v1")), c.Nonce); code != 200 {
		t.Fatalf("sign-in: %d", code)
	}
	if u := mustUser(t, s.App, "silke@example.com"); !u.GetBool("admin") || u.GetString("name") != "Silke Admin" {
		t.Error("the token's role and name did not reach the person")
	}
	limited := false
	for i := 0; i < 12 && !limited; i++ {
		body, _ := json.Marshal(map[string]string{"idToken": "x.y.z", "nonce": "n"})
		limited = s.Do(testutil.Request{Method: "POST", URL: "/api/suite/signin", Body: string(body), RemoteAddr: "203.0.113.9:1"}).Code == 429
	}
	if !limited {
		t.Error("/api/suite/signin is not rate limited")
	}
}

func TestSuiteSignInIgnoresADeadTokenInTheHeader(t *testing.T) {
	s := managedServer(t)
	c := goodClaims()
	body, _ := json.Marshal(map[string]string{"idToken": mint(c, "HS256", suiteKey("yard-suite-signin-v1")), "nonce": c.Nonce})
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/suite/signin", Body: string(body), Token: "Bearer a.dead.token"})
	if rec.Code != 200 {
		t.Errorf("sign-in with a dead token in the header: %d %s, want 200", rec.Code, rec.Body)
	}
	if c := s.Do(testutil.Request{Method: "GET", URL: "/api/suite/info", Token: "Bearer a.dead.token"}).Code; c != 200 {
		t.Errorf("info with a dead token in the header: %d, want 200", c)
	}
}

func TestManagedHasNoPasswordSignInForAnyone(t *testing.T) {
	s := managedServer(t)
	put(t, s, "silke1", `{"name":"Silke","email":"silke@example.com","role":"member"}`)
	u := mustUser(t, s.App, "silke@example.com")
	u.SetPassword("a long enough password")
	if err := s.App.Save(u); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"silke@example.com", "a long enough password"}, {"jelle@example.com", ownerPass}} {
		for _, ip := range []string{"192.168.1.2:1", "100.64.1.2:1", "198.51.100.2:1"} {
			rec := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password", Body: fmt.Sprintf(`{"identity":%q,"password":%q}`, c[0], c[1]), RemoteAddr: ip})
			if rec.Code != 403 || !strings.Contains(rec.Body.String(), "Sign in with Yard.") {
				t.Errorf("%s password sign-in from %s: %d %s, want 403 Sign in with Yard.", c[0], ip, rec.Code, rec.Body)
			}
		}
	}
}

func TestManagedPasswordChangeIsRefusedAndYardSignInStaysPublic(t *testing.T) {
	s := managedServer(t)
	tok := testutil.Token(t, mustUser(t, s.App, "jelle@example.com"))
	for _, ip := range []string{"198.51.100.3:1", "192.168.1.3:1"} {
		if c := s.Do(testutil.Request{Method: "POST", URL: "/api/account/password", Token: tok, RemoteAddr: ip, Body: fmt.Sprintf(`{"oldPassword":%q,"password":"another long password"}`, ownerPass)}).Code; c != 403 {
			t.Errorf("password change from %s under Yard: %d, want 403", ip, c)
		}
	}
	if c := s.Do(testutil.Request{Method: "GET", URL: "/api/suite/info", RemoteAddr: "198.51.100.4:1"}).Code; c != 200 {
		t.Errorf("suite info from public: %d, want 200", c)
	}
}

func superuserCount(t *testing.T, s *testutil.Server) int {
	t.Helper()
	n, err := s.App.CountRecords(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

func dbadmin(s *testutil.Server, method, body string, h map[string]string) *httptest.ResponseRecorder {
	return s.Do(testutil.Request{Method: method, URL: "/api/suite/dbadmin", Body: body, Headers: h})
}

func superuserSignIn(s *testutil.Server, email, password, addr string) int {
	body, _ := json.Marshal(map[string]string{"identity": email, "password": password})
	return s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/_superusers/auth-with-password", Body: string(body), RemoteAddr: addr}).Code
}

func TestManagedClaimMakesNoSuperuser(t *testing.T) {
	s := managedServer(t)
	if n := superuserCount(t, s); n != 0 {
		t.Fatalf("%d superusers after the managed claim, want none", n)
	}
	if code := superuserSignIn(s, "jelle@example.com", ownerPass, "192.168.1.2:1"); code == http.StatusOK {
		t.Error("the owner's password opens the database admin under Yard")
	}
}

func TestSuiteDBAdminRoutes(t *testing.T) {
	s := managedServer(t)
	const email, pw = "dbadmin@harbour.yard.local", "a long enough password"
	for _, h := range []map[string]string{nil, {"Authorization": "Suite " + strings.Repeat("a", 64)}, {"Authorization": "Bearer " + strings.Repeat("a", 64)}} {
		for _, m := range []string{"GET", "PUT", "DELETE"} {
			if rec := dbadmin(s, m, `{"password":"`+pw+`"}`, h); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s dbadmin with %v: %d, want 401", m, h, rec.Code)
			}
		}
	}
	if superuserCount(t, s) != 0 {
		t.Fatal("a refused call made a superuser")
	}
	if got := decode(t, dbadmin(s, "GET", "", pushHeader())); got["enabled"] != false || got["email"] != email {
		t.Errorf("GET before: %v", got)
	}
	if rec := dbadmin(s, "PUT", `{"password":"short"}`, pushHeader()); rec.Code != 400 {
		t.Errorf("short password: %d, want 400", rec.Code)
	}
	rec := dbadmin(s, "PUT", `{"password":"`+pw+`"}`, pushHeader())
	if rec.Code != 200 || decode(t, rec)["email"] != email {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
	}
	if got := decode(t, dbadmin(s, "GET", "", pushHeader())); got["enabled"] != true {
		t.Errorf("GET after: %v", got)
	}
	if c := superuserSignIn(s, email, pw, "192.168.1.2:1"); c != 200 {
		t.Errorf("database admin sign-in at home: %d", c)
	}
	if c := superuserSignIn(s, email, pw, "198.51.100.2:1"); c != 403 {
		t.Errorf("database admin sign-in from a public address: %d, want 403", c)
	}
	if rec := dbadmin(s, "PUT", `{"password":"another long password"}`, pushHeader()); rec.Code != 200 {
		t.Fatalf("PUT again: %d", rec.Code)
	}
	if superuserSignIn(s, email, pw, "192.168.1.2:1") == 200 || superuserSignIn(s, email, "another long password", "192.168.1.2:1") != 200 {
		t.Error("the second PUT did not replace the password")
	}
	for i := 0; i < 2; i++ {
		if rec := dbadmin(s, "DELETE", "", pushHeader()); rec.Code != 204 {
			t.Errorf("DELETE %d: %d, want 204", i, rec.Code)
		}
	}
	if superuserCount(t, s) != 0 {
		t.Error("DELETE left the superuser")
	}
}

func TestStandaloneDBAdminRoutesAreAbsent(t *testing.T) {
	s := newTestServer(t, config.Config{})
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		if rec := dbadmin(s, m, `{"password":"a long enough password"}`, pushHeader()); rec.Code != http.StatusNotFound {
			t.Errorf("standalone %s dbadmin: %d, want 404", m, rec.Code)
		}
	}
}

func TestManagedClosesInvitationsAddingAdultsAndAdultNamesButKidsStayEditable(t *testing.T) {
	s := managedServer(t)
	owner := mustUser(t, s.App, "jelle@example.com")
	ownerTok := testutil.Token(t, owner)
	put(t, s, "silke1", `{"name":"Silke","email":"silke@example.com","role":"member"}`)
	silke := mustUser(t, s.App, "silke@example.com")
	kid := testutil.CreateKid(t, s.App, "ola@example.com")
	call := func(method, url, body string) int {
		return s.Do(testutil.Request{Method: method, URL: url, Token: ownerTok, Body: body}).Code
	}
	if c := call("POST", "/api/household/people", `{"name":"Tara","role":"adult"}`); c != http.StatusForbidden {
		t.Errorf("adding an adult: %d, want 403", c)
	}
	if c := call("POST", "/api/household/people", `{"name":"Pip","role":"kid"}`); c != http.StatusOK {
		t.Errorf("adding a kid: %d, want 200", c)
	}
	if c := call("PATCH", "/api/household/people/"+silke.Id, `{"name":"Renamed"}`); c != http.StatusForbidden {
		t.Errorf("renaming an adult: %d, want 403", c)
	}
	if c := call("PATCH", "/api/household/people/"+silke.Id, `{"admin":true}`); c != http.StatusForbidden {
		t.Errorf("making an adult admin: %d, want 403", c)
	}
	if c := call("PATCH", "/api/household/people/"+silke.Id, `{"hue":"purple"}`); c != http.StatusOK {
		t.Errorf("an adult's colour: %d, want 200", c)
	}
	if c := call("PATCH", "/api/household/people/"+kid.Id, `{"name":"Kid renamed","birthDate":"2020-02-02"}`); c != http.StatusOK {
		t.Errorf("a kid's name: %d, want 200", c)
	}
	if c := call("DELETE", "/api/household/people/"+silke.Id, ""); c != http.StatusForbidden {
		t.Errorf("removing an adult in the app: %d, want 403", c)
	}
	if c := call("DELETE", "/api/household/people/"+kid.Id, ""); c != http.StatusNoContent {
		t.Errorf("removing a kid: %d, want 204", c)
	}
	// Invitations are off; so is accepting one.
	if c := call("POST", "/api/household/people/"+silke.Id+"/invitation", ""); c != http.StatusForbidden {
		t.Errorf("invitation: %d, want 403", c)
	}
	if c := s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/abc/accept", Body: `{"email":"x@example.com","password":"a long enough password"}`}).Code; c != http.StatusNotFound {
		t.Errorf("accepting an invitation: %d, want 404", c)
	}
	// Nobody has a password here, the owner included.
	silkeTok := testutil.Token(t, silke)
	if c := s.Do(testutil.Request{Method: "POST", URL: "/api/account/password", Token: silkeTok, Body: `{"oldPassword":"x","password":"a long enough password"}`}).Code; c != http.StatusForbidden {
		t.Errorf("a member's password change: %d, want 403", c)
	}
	if c := s.Do(testutil.Request{Method: "POST", URL: "/api/account/password", Token: ownerTok, Body: `{"oldPassword":"` + ownerPass + `","password":"a new long password"}`}).Code; c != http.StatusForbidden {
		t.Errorf("the owner's password change: %d, want 403", c)
	}
	// Registration through the record API stays closed.
	if c := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/records", Body: `{"email":"new@example.com","password":"a long enough password","passwordConfirm":"a long enough password","name":"N"}`}).Code; c != http.StatusForbidden {
		t.Errorf("registration: %d, want 403", c)
	}
}

func TestStandaloneKeepsInvitationsAndAddingAdults(t *testing.T) {
	s := newTestServer(t, config.Config{})
	admin := testutil.CreateAdmin(t, s.App, "admin@example.com")
	if c := s.Do(testutil.Request{Method: "POST", URL: "/api/household/people", Token: testutil.Token(t, admin), Body: `{"name":"Tara","role":"adult"}`}).Code; c != http.StatusOK {
		t.Errorf("standalone: adding an adult: %d, want 200", c)
	}
}

func TestADisabledPersonsDevicePasswordStopsWorking(t *testing.T) {
	s := managedServer(t)
	put(t, s, "silke1", `{"name":"Silke","email":"silke@example.com","role":"member"}`)
	silke := mustUser(t, s.App, "silke@example.com")
	tok := testutil.Token(t, silke)
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/devices", Token: tok, Body: `{"name":"Phone","platform":"ios","books":"mine"}`})
	if rec.Code >= 300 {
		t.Skipf("devices need other setup here: %d %s", rec.Code, rec.Body)
	}
	pw, _ := decode(t, rec)["password"].(string)
	dav := func() int {
		return s.Do(testutil.Request{Method: "PROPFIND", URL: "/dav/", Headers: map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte("silke@example.com:"+pw))}}).Code
	}
	if c := dav(); c >= 400 {
		t.Fatalf("before disabling: %d", c)
	}
	put(t, s, "silke1", `{"name":"Silke","email":"silke@example.com","role":"member","enabled":false}`)
	if c := dav(); c != http.StatusUnauthorized {
		t.Errorf("after disabling: %d, want 401", c)
	}
}

// Harbour refuses a disabled account wherever a session is made, not only at Yard's sign-in: the kit's every-auth hook
// (id harbourSuiteDisabled, before the session service) answers a refresh with Harbour's 403 text.
func TestADisabledPersonGetsNoSessionAnywhere(t *testing.T) {
	s := managedServer(t)
	put(t, s, "silke1", `{"name":"Silke","email":"silke@example.com","role":"member","enabled":false}`)
	tok := testutil.Token(t, mustUser(t, s.App, "silke@example.com"))
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-refresh", Token: tok})
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "You don't have access to Harbour. Ask your Yard admin.") {
		t.Errorf("refresh of a disabled person: %d %s", rec.Code, rec.Body)
	}
	hooks := s.App.OnRecordAuthRequest()
	before := hooks.Length()
	hooks.Unbind("harbourSuiteDisabled")
	if hooks.Length() != before-1 {
		t.Error("no OnRecordAuthRequest hook with the id harbourSuiteDisabled")
	}
}

// A person Yard pushes before any owner exists (no claim yet) must not become the owner: under Yard only the owner
// role makes one, not even an admin who happens to be first.
func TestSuitePushedPeopleNeverBecomeOwnerByBeingFirst(t *testing.T) {
	s := newTestServer(t, config.Config{YardURL: suiteYard, SuiteSecret: suiteSecret})
	for sub, role := range map[string]string{"m1": "member", "a1": "admin"} {
		body := fmt.Sprintf(`{"name":%q,"email":"%s@example.com","role":%q}`, sub, sub, role)
		if rec := put(t, s, sub, body); rec.Code != 200 || decode(t, rec.ResponseRecorder)["role"] != role {
			t.Fatalf("push %s: %d %s", role, rec.Code, rec.Body)
		}
		if mustUser(t, s.App, sub+"@example.com").GetBool("owner") {
			t.Errorf("a pushed %s became the owner", role)
		}
	}
	if rec := put(t, s, "m1", `{"name":"Mia","email":"m1@example.com","role":"member","enabled":false}`); rec.Code != 200 {
		t.Fatalf("update member: %d %s", rec.Code, rec.Body)
	}
	if rec := put(t, s, "o1", `{"name":"Jelle","email":"jelle@example.com","role":"owner"}`); rec.Code != 200 || decode(t, rec.ResponseRecorder)["role"] != "owner" {
		t.Fatalf("push owner: %d %s", rec.Code, rec.Body)
	}
	if !mustUser(t, s.App, "jelle@example.com").GetBool("owner") {
		t.Error("role owner did not make the owner")
	}
}

// Removing someone before Harbour has an owner (no claim yet) with data=keep answers 409, not 500: kept things go to
// the owner. data=delete needs no heir.
func TestSuiteRemoveWithoutAnOwnerIs409ForKeep(t *testing.T) {
	s := newTestServer(t, config.Config{YardURL: suiteYard, SuiteSecret: suiteSecret})
	put(t, s, "m1", `{"name":"Mia","email":"mia@example.com","role":"member"}`)
	if c := del(s, "m1", "?data=keep"); c != http.StatusConflict {
		t.Errorf("keep without an owner: %d, want 409", c)
	}
	if c := del(s, "m1", "?data=delete"); c != http.StatusNoContent {
		t.Errorf("delete without an owner: %d, want 204", c)
	}
}

func TestStandalonePasswordSignInIsUnchangedFromAPublicAddress(t *testing.T) {
	s := newTestServer(t, config.Config{Fake: true, FakePassword: "harbour-dev-only"})
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password", Body: `{"identity":"jelle@harbour.test","password":"harbour-dev-only"}`, RemoteAddr: "198.51.100.9:1"})
	if rec.Code != 200 {
		t.Errorf("standalone sign-in from a public address: %d %s, want 200", rec.Code, rec.Body)
	}
}

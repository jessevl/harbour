// @file household_test.go
// @description Tests the household endpoints against a temporary PocketBase app: first run, the household (with its first day of the week), people and roles, hues, sorting, e-mail visibility, last-admin protection, Require, and the realtime topic.
package household_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"harbour/internal/household"
	"harbour/internal/testutil"
)

func newServer(t *testing.T) *testutil.Server {
	t.Helper()
	return testutil.NewServer(t, func(app *tests.TestApp) {
		household.RegisterHooks(app)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			household.RegisterRoutes(se.Router, household.Options{})
			// A route to try Require on its own.
			se.Router.GET("/test/kids-only", func(e *core.RequestEvent) error {
				if _, err := household.Require(e, household.RoleKid); err != nil {
					return err
				}
				return e.NoContent(http.StatusNoContent)
			})
			return se.Next()
		})
	})
}

// fixture is a household with an admin, a second adult and two kids. A kid never signs in, so a kid's token is minted: what a stale or forged one would do.
type fixture struct {
	s                                *testutil.Server
	admin, adult, kid, noSignIn, pip *core.Record
	tok                              map[string]string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	s := newServer(t)
	testutil.CreateHousehold(t, s.App)
	f := &fixture{s: s, tok: map[string]string{}}
	f.admin = testutil.CreatePerson(t, s.App, testutil.Person{Name: "Jelle", Email: "jelle@example.com", Admin: true, Hue: "blue"})
	f.adult = testutil.CreatePerson(t, s.App, testutil.Person{Name: "Mila", Email: "mila@example.com", Hue: "orange"})
	f.kid = testutil.CreatePerson(t, s.App, testutil.Person{Name: "Nina", Email: "nina@example.com", Role: "kid", Hue: "teal", BirthDate: "2017-03-02"})
	f.noSignIn = testutil.CreatePerson(t, s.App, testutil.Person{Name: "Pip", Hue: "pink"}) // an adult nobody has invited yet
	f.pip = testutil.CreatePerson(t, s.App, testutil.Person{Name: "Tim", Role: "kid", Hue: "yellow", BirthDate: "2019-06-14"})
	for name, u := range map[string]*core.Record{"admin": f.admin, "adult": f.adult, "kid": f.kid} {
		f.tok[name] = testutil.Token(t, u)
	}
	return f
}

func (f *fixture) do(method, url, who, body string) *httptest.ResponseRecorder {
	return f.s.Do(testutil.Request{Method: method, URL: url, Token: f.tok[who], Body: body})
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("not a JSON object: %v (%s)", err, rec.Body)
	}
	return out
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status %d, want %d: %s", rec.Code, want, rec.Body)
	}
}

const setupBody = `{
  "household": {"name": "The Verbeek home", "timeZone": "Europe/Amsterdam"},
  "admin": {"name": "Jelle", "email": "jelle@example.org", "password": "correct horse battery"},
  "people": [
    {"name": "Mila", "role": "adult"},
    {"name": "Nina", "role": "kid", "birthDate": "2017-03-02", "schoolGroup": "group 5"},
    {"name": "Pip", "role": "kid"}
  ]
}`

func TestFirstRun(t *testing.T) {
	s := newServer(t)
	if got := decode(t, s.Get("/api/setup", "")); got["needsSetup"] != true {
		t.Fatalf("needsSetup = %v", got)
	}

	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody})
	wantStatus(t, rec, http.StatusOK)
	out := decode(t, rec)
	token, _ := out["token"].(string)
	record, _ := out["record"].(map[string]any)
	hh, _ := out["household"].(map[string]any)
	if token == "" || record["email"] != "jelle@example.org" || record["admin"] != true || record["role"] != "adult" {
		t.Fatalf("auth response = %v", out)
	}
	if hh["name"] != "The Verbeek home" || hh["timeZone"] != "Europe/Amsterdam" || hh["weekStart"] != "monday" || len(hh["people"].([]any)) != 4 {
		t.Fatalf("household = %v", hh)
	}

	// The token works, the admin is blue, the others follow in order, and they cannot sign in yet.
	view := decode(t, s.Get("/api/household", token))
	people := view["people"].([]any)
	var hues, signIns []string
	for _, p := range people {
		m := p.(map[string]any)
		hues = append(hues, m["hue"].(string))
		if m["hasSignIn"] == true {
			signIns = append(signIns, m["name"].(string))
		}
	}
	if strings.Join(hues, ",") != "blue,purple,pink,red" {
		t.Errorf("hues = %v", hues)
	}
	if len(signIns) != 1 || signIns[0] != "Jelle" {
		t.Errorf("only the admin can sign in, got %v", signIns)
	}
	if got := decode(t, s.Get("/api/setup", "")); got["needsSetup"] != false {
		t.Errorf("needsSetup after setup = %v", got)
	}

	// The password works through PocketBase's own sign-in.
	signIn := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password", Body: `{"identity":"jelle@example.org","password":"correct horse battery"}`})
	wantStatus(t, signIn, http.StatusOK)

	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody}), http.StatusConflict)
}

func TestSetupValidatesAndRollsBack(t *testing.T) {
	s := newServer(t)
	cases := map[string]string{
		"short password": strings.Replace(setupBody, "correct horse battery", "short", 1),
		"bad e-mail":     strings.Replace(setupBody, "jelle@example.org", "not-an-email", 1),
		"bad time zone":  strings.Replace(setupBody, "Europe/Amsterdam", "Mars/Olympus", 1),
		"no name":        strings.Replace(setupBody, "The Verbeek home", "", 1),
		"bad role":       strings.Replace(setupBody, `"name": "Pip", "role": "kid"`, `"name": "Pip", "role": "boss"`, 1),
		"bad birth date": strings.Replace(setupBody, "2017-03-02", "2 March", 1),
	}
	for name, body := range cases {
		wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: body}), http.StatusBadRequest)
		if got := decode(t, s.Get("/api/setup", "")); got["needsSetup"] != true {
			t.Errorf("%s: a failed setup left a household behind", name)
		}
	}
	var n int
	_ = s.App.DB().NewQuery("SELECT COUNT(*) FROM users").Row(&n)
	if n != 0 {
		t.Errorf("a failed setup left %d people behind", n)
	}
	// An empty time zone falls back to UTC; people may be empty.
	body := `{"household":{"name":"H"},"admin":{"name":"A","email":"a@example.org","password":"0123456789"}}`
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: body}), http.StatusOK)
	h, _ := s.App.FindFirstRecordByFilter("household", "id != ''")
	if h.GetString("timeZone") != "UTC" {
		t.Errorf("timeZone = %q", h.GetString("timeZone"))
	}
}

func TestOnlyOneHouseholdRow(t *testing.T) {
	app := testutil.NewApp(t)
	household.RegisterHooks(app)
	testutil.CreateHousehold(t, app)
	if _, err := household.CreateHousehold(app, "Second", "UTC"); err == nil {
		t.Fatal("a second household must be refused")
	}
}

func TestHouseholdShapeOrderAndEmailVisibility(t *testing.T) {
	f := newFixture(t)
	// A second kid and a third adult added later still sort by role: adults, then kids by birth date.
	testutil.CreatePerson(t, f.s.App, testutil.Person{Name: "Bo", Role: "kid", BirthDate: "2019-06-14", SchoolGroup: "group 3"})
	testutil.CreatePerson(t, f.s.App, testutil.Person{Name: "Opa", Email: "opa@example.com"})

	type person struct {
		ID, Name, Initial, Hue, Role, Email, BirthDate, SchoolGroup string
		Admin, HasSignIn                                            bool
	}
	read := func(who string) []person {
		rec := f.do("GET", "/api/household", who, "")
		wantStatus(t, rec, http.StatusOK)
		var out struct {
			Name, TimeZone string
			People         []person
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.Name != "The Verbeek home" || out.TimeZone != "Europe/Amsterdam" {
			t.Errorf("household = %+v", out)
		}
		return out.People
	}

	names := func(ps []person) string {
		var n []string
		for _, p := range ps {
			n = append(n, p.Name)
		}
		return strings.Join(n, ",")
	}
	adminView := read("admin")
	if got := names(adminView); got != "Jelle,Mila,Pip,Opa,Nina,Tim,Bo" {
		t.Errorf("order = %s (kids by birth date, unknown dates last)", got)
	}
	if p := adminView[0]; p.Initial != "J" || p.Hue != "blue" || p.Role != "adult" || !p.Admin || !p.HasSignIn || p.Email != "jelle@example.com" {
		t.Errorf("person shape = %+v", p)
	}
	if p := adminView[4]; p.BirthDate != "2017-03-02" || p.Role != "kid" {
		t.Errorf("kid = %+v", p)
	}

	emails := func(ps []person) map[string]string {
		m := map[string]string{}
		for _, p := range ps {
			if p.Email != "" {
				m[p.Name] = p.Email
			}
		}
		return m
	}
	if got := emails(read("adult")); len(got) != 3 {
		t.Errorf("an adult sees every address, got %v", got)
	}
	for _, who := range []string{"kid"} {
		if got := emails(read(who)); len(got) != 0 {
			t.Errorf("%s sees %v: a kid has no address and sees nobody's", who, got)
		}
	}
	for _, p := range read("kid") {
		if p.Name == "Jelle" && !p.HasSignIn {
			t.Error("hasSignIn is visible to everyone")
		}
	}
}

func TestHouseholdRequiresSignInAndSetup(t *testing.T) {
	f := newFixture(t)
	wantStatus(t, f.do("GET", "/api/household", "", ""), http.StatusUnauthorized)
	s := newServer(t)
	su := testutil.Token(t, newSuperuser(t, s.App))
	wantStatus(t, s.Get("/api/household", su), http.StatusForbidden) // a superuser is not a person
	person := testutil.CreateAdmin(t, s.App, "x@example.com")
	wantStatus(t, s.Get("/api/household", testutil.Token(t, person)), http.StatusNotFound) // no household yet
}

func newSuperuser(t *testing.T, app core.App) *core.Record {
	t.Helper()
	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	su := core.NewRecord(col)
	su.SetEmail("root@example.com")
	su.SetPassword("password1234")
	if err := app.Save(su); err != nil {
		t.Fatal(err)
	}
	return su
}

func TestPatchHousehold(t *testing.T) {
	f := newFixture(t)
	for _, who := range []string{"adult", "kid"} {
		wantStatus(t, f.do("PATCH", "/api/household", who, `{"name":"Mine"}`), http.StatusForbidden)
	}
	wantStatus(t, f.do("PATCH", "/api/household", "", `{"name":"Mine"}`), http.StatusUnauthorized)

	rec := f.do("PATCH", "/api/household", "admin", `{"name":"  The Verbeeks ","timeZone":"America/New_York"}`)
	wantStatus(t, rec, http.StatusOK)
	if out := decode(t, rec); out["name"] != "The Verbeeks" || out["timeZone"] != "America/New_York" {
		t.Errorf("household = %v", out)
	}
	wantStatus(t, f.do("PATCH", "/api/household", "admin", `{"timeZone":"Nowhere/Land"}`), http.StatusBadRequest)
	wantStatus(t, f.do("PATCH", "/api/household", "admin", `{"name":" "}`), http.StatusBadRequest)
	if out := decode(t, f.do("GET", "/api/household", "kid", "")); out["timeZone"] != "America/New_York" {
		t.Errorf("a rejected change must not apply: %v", out)
	}
}

func TestAddPersonAssignsHuesInOrderAndDefaults(t *testing.T) {
	f := newFixture(t) // blue, orange, teal, yellow, pink are taken
	var hues []string
	for _, name := range []string{"Ada", "Bo", "Cy", "Di", "Ed", "Flo"} {
		rec := f.do("POST", "/api/household/people", "admin", `{"name":"`+name+`","role":"kid"}`)
		wantStatus(t, rec, http.StatusOK)
		p := decode(t, rec)
		hues = append(hues, p["hue"].(string))
		if p["initial"] != name[:1] || p["hasSignIn"] != false || p["role"] != "kid" || p["email"] != "" {
			t.Errorf("person = %v", p)
		}
	}
	// The first not yet taken, in the order blue, purple, pink, red, gray, brown, orange, yellow, green, teal.
	if got := strings.Join(hues, ","); got != "purple,red,gray,brown,green,blue" {
		t.Errorf("hues = %s", got)
	}

	rec := f.do("POST", "/api/household/people", "admin", `{"name":"émile","role":"kid","hue":"gray","birthDate":"2020-02-29","schoolGroup":" group 1 "}`)
	wantStatus(t, rec, http.StatusOK)
	if p := decode(t, rec); p["initial"] != "É" || p["hue"] != "gray" || p["schoolGroup"] != "group 1" || p["birthDate"] != "2020-02-29" {
		t.Errorf("person = %v", p)
	}
	rec = f.do("POST", "/api/household/people", "admin", `{"name":"Zed","role":"adult","admin":true,"initial":"ZZ"}`)
	wantStatus(t, rec, http.StatusOK)
	if p := decode(t, rec); p["admin"] != true || p["initial"] != "ZZ" {
		t.Errorf("person = %v", p)
	}
}

func TestAddPersonValidation(t *testing.T) {
	f := newFixture(t)
	for name, body := range map[string]string{
		"no name":        `{"role":"kid"}`,
		"no role":        `{"name":"X"}`,
		"bad role":       `{"name":"X","role":"king"}`,
		"coral":          `{"name":"X","role":"kid","hue":"coral"}`,
		"admin kid":      `{"name":"X","role":"kid","admin":true}`,
		"bad date":       `{"name":"X","role":"kid","birthDate":"2017-13-40"}`,
		"long initial":   `{"name":"X","role":"kid","initial":"ABCDE"}`,
		"malformed JSON": `{"name":`,
	} {
		if rec := f.do("POST", "/api/household/people", "admin", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d: %s", name, rec.Code, rec.Body)
		}
	}
	for _, who := range []string{"adult", "kid"} {
		wantStatus(t, f.do("POST", "/api/household/people", who, `{"name":"X","role":"kid"}`), http.StatusForbidden)
	}
	wantStatus(t, f.do("POST", "/api/household/people", "", `{"name":"X","role":"kid"}`), http.StatusUnauthorized)
}

func TestPatchPerson(t *testing.T) {
	f := newFixture(t)
	url := "/api/household/people/" + f.kid.Id

	t.Run("a person changes their own name, initial and hue", func(t *testing.T) {
		rec := f.do("PATCH", url, "kid", `{"name":"Ninette","hue":"green"}`)
		wantStatus(t, rec, http.StatusOK)
		p := decode(t, rec)
		if p["name"] != "Ninette" || p["hue"] != "green" || p["initial"] != "N" || p["email"] != "" {
			t.Errorf("person = %v", p)
		}
		wantStatus(t, f.do("PATCH", url, "kid", `{"initial":"Q"}`), http.StatusOK)
		rec = f.do("PATCH", url, "kid", `{"name":"Ruby"}`)
		if p := decode(t, rec); p["initial"] != "Q" {
			t.Errorf("a set initial survives a rename: %v", p)
		}
	})
	t.Run("a person cannot change anything else about themself", func(t *testing.T) {
		for _, body := range []string{`{"role":"adult"}`, `{"admin":true}`, `{"birthDate":"2000-01-01"}`, `{"schoolGroup":"x"}`} {
			wantStatus(t, f.do("PATCH", url, "kid", body), http.StatusForbidden)
		}
		kid, _ := f.s.App.FindRecordById("users", f.kid.Id)
		if kid.GetString("role") != "kid" || kid.GetBool("admin") {
			t.Error("a forbidden change was applied")
		}
	})
	t.Run("nobody but an admin changes another person", func(t *testing.T) {
		for _, who := range []string{"adult"} {
			wantStatus(t, f.do("PATCH", url, who, `{"name":"X"}`), http.StatusForbidden)
		}
		wantStatus(t, f.do("PATCH", url, "", `{"name":"X"}`), http.StatusUnauthorized)
	})
	t.Run("an admin changes everything", func(t *testing.T) {
		rec := f.do("PATCH", url, "admin", `{"schoolGroup":"group 6","birthDate":"2016-01-01","role":"adult"}`)
		wantStatus(t, rec, http.StatusOK)
		if p := decode(t, rec); p["schoolGroup"] != "group 6" || p["birthDate"] != "2016-01-01" || p["role"] != "adult" {
			t.Errorf("person = %v", p)
		}
	})
	t.Run("validation and unknown people", func(t *testing.T) {
		wantStatus(t, f.do("PATCH", url, "admin", `{"hue":"coral"}`), http.StatusBadRequest)
		wantStatus(t, f.do("PATCH", url, "admin", `{"role":"boss"}`), http.StatusBadRequest)
		wantStatus(t, f.do("PATCH", url, "admin", `{"name":""}`), http.StatusBadRequest)
		wantStatus(t, f.do("PATCH", "/api/household/people/nope00000000000", "admin", `{"name":"X"}`), http.StatusNotFound)
	})
}

func TestAdminRules(t *testing.T) {
	f := newFixture(t)
	me := "/api/household/people/" + f.admin.Id
	mila := "/api/household/people/" + f.adult.Id

	// Admin only for adults.
	wantStatus(t, f.do("PATCH", "/api/household/people/"+f.kid.Id, "admin", `{"admin":true}`), http.StatusBadRequest)
	// Jelle is the owner (the first admin): he stays an adult admin whoever asks.
	wantStatus(t, f.do("PATCH", me, "admin", `{"admin":false}`), http.StatusConflict)
	wantStatus(t, f.do("PATCH", me, "admin", `{"role":"kid"}`), http.StatusConflict)
	wantStatus(t, f.do("PATCH", mila, "admin", `{"admin":true}`), http.StatusOK)
	f.tok["adult"] = testutil.Token(t, f.adult)
	wantStatus(t, f.do("PATCH", me, "adult", `{"admin":false}`), http.StatusConflict)
	wantStatus(t, f.do("PATCH", me, "adult", `{"role":"kid"}`), http.StatusConflict)
	// Another admin may step down and becomes a member; an adult who signs in never becomes a kid.
	rec := f.do("PATCH", mila, "admin", `{"admin":false}`)
	wantStatus(t, rec, http.StatusOK)
	if p := decode(t, rec); p["admin"] != false || p["role"] != "adult" || p["owner"] != false {
		t.Errorf("stepping down leaves a member: %v", p)
	}
	wantStatus(t, f.do("PATCH", mila, "admin", `{"role":"kid"}`), http.StatusConflict)
	// A demoted admin loses the rights at once, with the same token.
	wantStatus(t, f.do("POST", "/api/household/people", "adult", `{"name":"X","role":"kid"}`), http.StatusForbidden)
	if p := decode(t, f.do("GET", "/api/household", "kid", "")); p["people"].([]any)[0].(map[string]any)["owner"] != true {
		t.Errorf("the owner is marked in the household: %v", p)
	}
}

// TestLastAdminWithoutOwner covers a household with no owner marked: the last admin keeps the flag and the role.
func TestLastAdminWithoutOwner(t *testing.T) {
	f := newFixture(t)
	if _, err := f.s.App.DB().NewQuery("UPDATE users SET owner = 0").Execute(); err != nil {
		t.Fatal(err)
	}
	me := "/api/household/people/" + f.admin.Id
	mila := "/api/household/people/" + f.adult.Id
	wantStatus(t, f.do("PATCH", me, "admin", `{"admin":false}`), http.StatusConflict)
	wantStatus(t, f.do("PATCH", me, "admin", `{"role":"kid"}`), http.StatusConflict)
	wantStatus(t, f.do("PATCH", mila, "admin", `{"admin":true}`), http.StatusOK)
	wantStatus(t, f.do("PATCH", me, "admin", `{"admin":false}`), http.StatusOK)
	f.tok["adult"] = testutil.Token(t, f.adult)
	wantStatus(t, f.do("PATCH", mila, "adult", `{"role":"kid"}`), http.StatusConflict) // the last admin again
	wantStatus(t, f.do("DELETE", me, "adult", ""), http.StatusNoContent)               // not an admin, not the owner
	wantStatus(t, f.do("DELETE", mila, "adult", ""), http.StatusConflict)              // yourself
}

func TestRoleChangeKeepsAdultAccounts(t *testing.T) {
	f := newFixture(t)
	mila := "/api/household/people/" + f.noSignIn.Id // an adult nobody has invited yet
	if _, err := f.s.App.DB().NewQuery("INSERT INTO mail_accounts (id, owner) VALUES ('acc000000000001', {:o})").Bind(map[string]any{"o": f.noSignIn.Id}).Execute(); err != nil {
		t.Fatal(err)
	}
	rec := f.do("PATCH", mila, "admin", `{"role":"kid"}`)
	wantStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "only adults have") {
		t.Errorf("message = %s", rec.Body)
	}
	if _, err := f.s.App.DB().NewQuery("DELETE FROM mail_accounts").Execute(); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, f.do("PATCH", mila, "admin", `{"role":"kid"}`), http.StatusOK)
	// A kid's birth date and group change with a role change.
	rec = f.do("PATCH", "/api/household/people/"+f.noSignIn.Id, "admin", `{"birthDate":"2023-12-01","schoolGroup":" group 1 "}`)
	wantStatus(t, rec, http.StatusOK)
	if p := decode(t, rec); p["birthDate"] != "2023-12-01" || p["schoolGroup"] != "group 1" {
		t.Errorf("kid = %v", p)
	}
	wantStatus(t, f.do("PATCH", "/api/household/people/"+f.noSignIn.Id, "admin", `{"birthDate":"2023-13-01"}`), http.StatusBadRequest)
}

func TestDeletePerson(t *testing.T) {
	f := newFixture(t)
	wantStatus(t, f.do("DELETE", "/api/household/people/"+f.admin.Id, "admin", ""), http.StatusConflict) // yourself
	for _, who := range []string{"adult", "kid"} {
		wantStatus(t, f.do("DELETE", "/api/household/people/"+f.noSignIn.Id, who, ""), http.StatusForbidden)
	}
	wantStatus(t, f.do("DELETE", "/api/household/people/"+f.noSignIn.Id, "", ""), http.StatusUnauthorized)
	wantStatus(t, f.do("DELETE", "/api/household/people/"+f.noSignIn.Id, "admin", ""), http.StatusNoContent)
	wantStatus(t, f.do("DELETE", "/api/household/people/"+f.noSignIn.Id, "admin", ""), http.StatusNotFound)
	if _, err := f.s.App.FindRecordById("users", f.noSignIn.Id); err == nil {
		t.Error("the person is still there")
	}

	// A second admin cannot remove the owner, but the owner can remove the second admin.
	wantStatus(t, f.do("PATCH", "/api/household/people/"+f.adult.Id, "admin", `{"admin":true}`), http.StatusOK)
	f.tok["adult"] = testutil.Token(t, f.adult)
	rec := f.do("DELETE", "/api/household/people/"+f.admin.Id, "adult", "")
	wantStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "owns this Harbour") {
		t.Errorf("message = %s", rec.Body)
	}
	wantStatus(t, f.do("DELETE", "/api/household/people/"+f.adult.Id, "admin", ""), http.StatusNoContent)
}

func TestDeparturesRunBeforeTheRowGoes(t *testing.T) {
	deps := &household.Departures{}
	var seen []string
	deps.Add(func(_ context.Context, person *core.Record) error {
		seen = append(seen, person.GetString("name"))
		if person.GetString("name") == "Rie" {
			return router.NewApiError(http.StatusConflict, "A message is being sent.", nil)
		}
		return nil
	})
	s := testutil.NewServer(t, func(app *tests.TestApp) {
		household.RegisterHooks(app)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			household.RegisterRoutes(se.Router, household.Options{Departures: deps})
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, s.App)
	admin := testutil.CreatePerson(t, s.App, testutil.Person{Name: "Jelle", Email: "jelle@example.com", Admin: true})
	rie := testutil.CreatePerson(t, s.App, testutil.Person{Name: "Rie"})
	pip := testutil.CreatePerson(t, s.App, testutil.Person{Name: "Pip", Role: "kid"})
	tok := testutil.Token(t, admin)
	wantStatus(t, s.Do(testutil.Request{Method: "DELETE", URL: "/api/household/people/" + rie.Id, Token: tok}), http.StatusConflict)
	if _, err := s.App.FindRecordById("users", rie.Id); err != nil {
		t.Error("a refused step keeps the person")
	}
	wantStatus(t, s.Do(testutil.Request{Method: "DELETE", URL: "/api/household/people/" + pip.Id, Token: tok}), http.StatusNoContent)
	if strings.Join(seen, ",") != "Rie,Pip" {
		t.Errorf("steps ran for %v", seen)
	}
}

func TestRequire(t *testing.T) {
	f := newFixture(t)
	wantStatus(t, f.do("GET", "/test/kids-only", "", ""), http.StatusUnauthorized)
	for _, who := range []string{"admin", "adult"} {
		wantStatus(t, f.do("GET", "/test/kids-only", who, ""), http.StatusForbidden)
	}
	wantStatus(t, f.do("GET", "/test/kids-only", "kid", ""), http.StatusNoContent)
	su := testutil.Token(t, newSuperuser(t, f.s.App))
	wantStatus(t, f.s.Get("/test/kids-only", su), http.StatusForbidden)
}

func TestRecordAPICannotCreatePeople(t *testing.T) {
	f := newFixture(t)
	body := `{"email":"evil@example.com","password":"password1234","passwordConfirm":"password1234","name":"Evil","role":"adult","hue":"red","admin":true}`
	for _, who := range []string{"", "admin", "kid"} {
		rec := f.do("POST", "/api/collections/users/records", who, body)
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status %d, want a refusal: %s", who, rec.Code, rec.Body)
		}
	}
	if _, err := f.s.App.FindAuthRecordByEmail("users", "evil@example.com"); err == nil {
		t.Fatal("registration is closed, yet a person was created")
	}
	// Nor can a person rewrite their own role through the record API.
	rec := f.do("PATCH", "/api/collections/users/records/"+f.kid.Id, "kid", `{"role":"adult","admin":true}`)
	if rec.Code < 400 {
		t.Errorf("status %d: a kid changed their own record", rec.Code)
	}
}

func TestHouseholdTopicIsPublishedOnChanges(t *testing.T) {
	f := newFixture(t)
	connect := func(who *core.Record) subscriptions.Client {
		c := subscriptions.NewDefaultClient()
		c.Set(apis.RealtimeClientAuthKey, who)
		c.Subscribe("household")
		f.s.App.SubscriptionsBroker().Register(c)
		t.Cleanup(func() { f.s.App.SubscriptionsBroker().Unregister(c.Id()) })
		return c
	}
	adult, kid := connect(f.adult), connect(f.kid)
	next := func(c subscriptions.Client) map[string]any {
		t.Helper()
		select {
		case m := <-c.Channel():
			var out map[string]any
			if err := json.Unmarshal(m.Data, &out); err != nil || m.Name != "household" {
				t.Fatalf("message %q %s (%v)", m.Name, m.Data, err)
			}
			return out
		case <-time.After(2 * time.Second):
			t.Fatal("no household message")
			return nil
		}
	}

	wantStatus(t, f.do("POST", "/api/household/people", "admin", `{"name":"Tim","role":"kid"}`), http.StatusOK)
	for name, c := range map[string]subscriptions.Client{"adult": adult, "kid": kid} {
		msg := next(c)
		hh, _ := msg["household"].(map[string]any)
		if msg["action"] != "update" || hh["name"] != "The Verbeek home" || len(hh["people"].([]any)) != 6 {
			t.Errorf("%s got %v", name, msg)
		}
		// The e-mail rule holds in the broadcast too.
		withEmail := 0
		for _, p := range hh["people"].([]any) {
			if p.(map[string]any)["email"] != "" {
				withEmail++
			}
		}
		if (name == "adult" && withEmail != 2) || (name == "kid" && withEmail != 0) {
			t.Errorf("%s sees %d addresses", name, withEmail)
		}
	}
	wantStatus(t, f.do("PATCH", "/api/household", "admin", `{"name":"New name"}`), http.StatusOK)
	if hh := next(adult)["household"].(map[string]any); hh["name"] != "New name" {
		t.Errorf("household = %v", hh)
	}
	wantStatus(t, f.do("DELETE", "/api/household/people/"+f.noSignIn.Id, "admin", ""), http.StatusNoContent)
	if hh := next(adult)["household"].(map[string]any); len(hh["people"].([]any)) != 5 {
		t.Errorf("household = %v", hh)
	}
}

func TestNextHue(t *testing.T) {
	if got := household.NextHue(nil); got != "blue" {
		t.Errorf("first hue = %s", got)
	}
	if got := household.NextHue(map[string]int{"blue": 1}); got != "purple" {
		t.Errorf("second hue = %s", got)
	}
	all := map[string]int{}
	for _, h := range []string{"gray", "brown", "orange", "yellow", "green", "teal", "blue", "purple", "pink", "red"} {
		all[h] = 1
	}
	all["red"] = 2
	if got := household.NextHue(all); got != "blue" {
		t.Errorf("all taken: %s, want the least used, in order", got)
	}
}

func TestZoneChangeStartsTheRebuild(t *testing.T) {
	calls := 0
	s := testutil.NewServer(t, func(app *tests.TestApp) {
		household.RegisterHooks(app)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			household.RegisterRoutes(se.Router, household.Options{ZoneChanged: func(_ context.Context, tx core.App) (string, error) {
				calls++
				var zone string
				if err := tx.DB().NewQuery("SELECT timeZone FROM household").Row(&zone); err != nil || zone != "Europe/London" {
					t.Errorf("the hook runs after the zone is saved in its transaction: %q %v", zone, err)
				}
				return "job0000000000001", nil
			}})
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, s.App)
	tok := testutil.Token(t, testutil.CreatePerson(t, s.App, testutil.Person{Name: "Jelle", Email: "jelle@example.com", Admin: true}))
	patch := func(body string) map[string]any {
		rec := s.Do(testutil.Request{Method: "PATCH", URL: "/api/household", Token: tok, Body: body})
		wantStatus(t, rec, http.StatusOK)
		return decode(t, rec)
	}
	if out := patch(`{"name":"Home"}`); out["zoneJob"] != nil || calls != 0 {
		t.Errorf("a name change starts nothing: %v", out)
	}
	if out := patch(`{"timeZone":"Europe/London"}`); out["zoneJob"] != "job0000000000001" || out["timeZone"] != "Europe/London" || calls != 1 {
		t.Errorf("a zone change answers the job: %v", out)
	}
	if out := patch(`{"timeZone":"Europe/London"}`); out["zoneJob"] != nil || calls != 1 {
		t.Errorf("the same zone again starts nothing: %v", out)
	}
}

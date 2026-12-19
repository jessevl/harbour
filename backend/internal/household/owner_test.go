// @file owner_test.go
// @description Tests of the owner and its superuser mirror: the first admin is the owner whichever path creates it, there is only one, the API cannot set the flag, and the superuser follows the owner's password and e-mail through the claim, the setup and the record API while other people touch no superuser.
// Used by: go test.
package household_test

import (
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/testutil"
)

const ownerPassword = "correct horse battery"

func superusers(t *testing.T, app core.App) []*core.Record {
	t.Helper()
	recs, err := app.FindAllRecords(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func wantSuperuserPassword(t *testing.T, app core.App, email, password string) {
	t.Helper()
	su, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, email)
	if err != nil {
		t.Fatalf("no superuser %s: %v", email, err)
	}
	if !su.ValidatePassword(password) {
		t.Fatalf("superuser %s does not accept %q", email, password)
	}
}

func TestFirstAdminIsOwnerAndOnlyOne(t *testing.T) {
	s := newServer(t)
	testutil.CreateHousehold(t, s.App)
	testutil.CreatePerson(t, s.App, testutil.Person{Name: "Kid", Role: "kid"})
	if o, err := household.Owner(s.App); err != nil || o != nil {
		t.Fatalf("a household without an admin has an owner: %v %v", o, err)
	}
	first := testutil.CreatePerson(t, s.App, testutil.Person{Email: "first@example.com", Admin: true})
	second := testutil.CreatePerson(t, s.App, testutil.Person{Email: "second@example.com", Admin: true})
	third := testutil.CreatePerson(t, s.App, testutil.Person{Email: "third@example.com"})
	o, err := household.Owner(s.App)
	if err != nil || o == nil || o.Id != first.Id {
		t.Fatalf("owner = %v, %v; want the first admin", o, err)
	}
	for _, p := range []*core.Record{second, third} {
		got, _ := s.App.FindRecordById("users", p.Id)
		if got.GetBool("owner") {
			t.Errorf("%s is an owner too", p.Email())
		}
	}
	if sus := superusers(t, s.App); len(sus) != 1 || sus[0].Email() != "first@example.com" {
		t.Errorf("superusers = %v, want only the owner's", sus)
	}
}

func TestAddPersonMakesTheFirstAdminOwner(t *testing.T) {
	s := newServer(t)
	testutil.CreateHousehold(t, s.App)
	p, err := household.AddPerson(s.App, household.NewPerson{Name: "Jelle", Role: household.RoleAdult, Admin: true, Email: "jelle@example.com", Password: ownerPassword})
	if err != nil {
		t.Fatal(err)
	}
	if o, _ := household.Owner(s.App); o == nil || o.Id != p.Id {
		t.Fatalf("owner = %v", o)
	}
	wantSuperuserPassword(t, s.App, "jelle@example.com", ownerPassword)
}

func TestSetupMakesTheOwnerAndItsSuperuser(t *testing.T) {
	s := newServer(t)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody}), http.StatusOK)
	o, err := household.Owner(s.App)
	if err != nil || o == nil || o.Email() != "jelle@example.org" {
		t.Fatalf("owner = %v, %v", o, err)
	}
	wantSuperuserPassword(t, s.App, "jelle@example.org", ownerPassword)
	if n := len(superusers(t, s.App)); n != 1 {
		t.Errorf("%d superusers; the people without a sign-in have none", n)
	}
}

func TestClaimMakesTheOwnerAndItsSuperuserFollowsThePassword(t *testing.T) {
	s := claimServer(t, claimToken)
	_, token := claimURLToken(t, postClaim(s, claimToken, claimBody))
	o, _ := household.Owner(s.App)
	if o == nil || o.Email() != "jelle@example.com" {
		t.Fatalf("the claim's admin is not the owner: %v", o)
	}
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: `{"password":"` + ownerPassword + `"}`}), http.StatusOK)
	wantSuperuserPassword(t, s.App, "jelle@example.com", ownerPassword)
	wantStatus(t, s.Do(testutil.Request{Method: "POST", URL: "/api/collections/_superusers/auth-with-password", Body: `{"identity":"jelle@example.com","password":"` + ownerPassword + `"}`}), http.StatusOK)
}

func TestSuperuserFollowsOwnerPasswordAndEmail(t *testing.T) {
	s := newServer(t)
	testutil.CreateHousehold(t, s.App)
	owner := testutil.CreatePerson(t, s.App, testutil.Person{Email: "owner@example.com", Admin: true})
	before, _ := s.App.FindAuthRecordByEmail(core.CollectionNameSuperusers, "owner@example.com")
	oldKey := before.TokenKey()

	owner.SetPassword("another long password")
	if err := s.App.Save(owner); err != nil {
		t.Fatal(err)
	}
	wantSuperuserPassword(t, s.App, "owner@example.com", "another long password")
	after, _ := s.App.FindAuthRecordByEmail(core.CollectionNameSuperusers, "owner@example.com")
	if after.Id != before.Id || after.TokenKey() == oldKey {
		t.Errorf("same superuser expected with a renewed token key: %s vs %s", after.Id, before.Id)
	}

	// An e-mail change through the confirm path is a plain save of the record.
	owner, _ = s.App.FindRecordById("users", owner.Id)
	owner.SetEmail("renamed@example.com")
	if err := s.App.Save(owner); err != nil {
		t.Fatal(err)
	}
	sus := superusers(t, s.App)
	if len(sus) != 1 || sus[0].Id != before.Id || sus[0].Email() != "renamed@example.com" {
		t.Fatalf("superusers = %v", sus)
	}
	wantSuperuserPassword(t, s.App, "renamed@example.com", "another long password")

	// A save that changes neither leaves the superuser alone.
	key := sus[0].TokenKey()
	owner, _ = s.App.FindRecordById("users", owner.Id)
	owner.Set("name", "New name")
	if err := s.App.Save(owner); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.App.FindRecordById(core.CollectionNameSuperusers, before.Id); again.TokenKey() != key {
		t.Error("a name change touched the superuser")
	}
}

func TestOtherPeopleTouchNoSuperuser(t *testing.T) {
	s := newServer(t)
	testutil.CreateHousehold(t, s.App)
	testutil.CreatePerson(t, s.App, testutil.Person{Email: "owner@example.com", Admin: true})
	admin2 := testutil.CreatePerson(t, s.App, testutil.Person{Email: "admin2@example.com", Admin: true})
	adult := testutil.CreatePerson(t, s.App, testutil.Person{Email: "adult@example.com"})
	ownerSU, _ := s.App.FindAuthRecordByEmail(core.CollectionNameSuperusers, "owner@example.com")
	for _, p := range []*core.Record{admin2, adult} {
		p.SetPassword("another long password")
		p.SetEmail("x" + p.Email())
		if err := s.App.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	sus := superusers(t, s.App)
	if len(sus) != 1 || sus[0].Id != ownerSU.Id || sus[0].Email() != "owner@example.com" || sus[0].TokenKey() != ownerSU.TokenKey() {
		t.Errorf("superusers changed: %v", sus)
	}
}

func TestOwnerWithoutEmailHasNoSuperuser(t *testing.T) {
	s := newServer(t)
	testutil.CreateHousehold(t, s.App)
	owner := testutil.CreatePerson(t, s.App, testutil.Person{Name: "NoMail", Admin: true})
	if !owner.GetBool("owner") {
		t.Fatal("the first admin is the owner even without an address")
	}
	if n := len(superusers(t, s.App)); n != 0 {
		t.Errorf("%d superusers", n)
	}
}

func TestRecordAPICannotSetOwner(t *testing.T) {
	f := newFixture(t)
	for _, who := range []string{"admin", "adult"} {
		wantStatus(t, f.do("PATCH", "/api/collections/users/records/"+f.adult.Id, who, `{"owner":true}`), http.StatusForbidden)
		wantStatus(t, f.do("POST", "/api/collections/users/records", who, `{"owner":true,"name":"X","role":"adult","hue":"gray","email":"x@example.com","password":"password1234","passwordConfirm":"password1234"}`), http.StatusForbidden)
	}
	if o, _ := household.Owner(f.s.App); o == nil || o.Id != f.admin.Id {
		t.Fatalf("owner = %v", o)
	}
	// The flag is not in any read either.
	rec := f.do("GET", "/api/collections/users/records/"+f.admin.Id, "admin", "")
	wantStatus(t, rec, http.StatusOK)
	if _, ok := decode(t, rec)["owner"]; ok {
		t.Error("owner is readable through the record API")
	}
}

func TestEnsureOwnerSuperuserCreatesOnlyWhenMissing(t *testing.T) {
	s := newServer(t)
	testutil.CreateHousehold(t, s.App)
	testutil.CreatePerson(t, s.App, testutil.Person{Email: "owner@example.com", Admin: true})
	su, _ := s.App.FindAuthRecordByEmail(core.CollectionNameSuperusers, "owner@example.com")
	// A superuser made with `superuser upsert` keeps its own password.
	su.SetPassword("dashboard only pass")
	if err := s.App.Save(su); err != nil {
		t.Fatal(err)
	}
	if made, err := household.EnsureOwnerSuperuser(s.App); err != nil || made {
		t.Fatalf("made = %v, %v", made, err)
	}
	wantSuperuserPassword(t, s.App, "owner@example.com", "dashboard only pass")
	// A household from before the contract has none: it gets one.
	newSuperuser(t, s.App) // PocketBase keeps at least one superuser
	if err := s.App.Delete(su); err != nil {
		t.Fatal(err)
	}
	if made, err := household.EnsureOwnerSuperuser(s.App); err != nil || !made {
		t.Fatalf("made = %v, %v", made, err)
	}
	wantSuperuserPassword(t, s.App, "owner@example.com", testutil.Password)
}

func TestChangePassword(t *testing.T) {
	f := newFixture(t)
	f.tok["adult"] = testutil.Token(t, f.adult)
	url := "/api/account/password"
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: url, Body: `{}`}), http.StatusUnauthorized)
	wantStatus(t, f.do("POST", url, "admin", `{"oldPassword":"wrong","password":"another long password"}`), http.StatusBadRequest)
	wantStatus(t, f.do("POST", url, "admin", `{"oldPassword":"`+testutil.Password+`","password":"short"}`), http.StatusBadRequest)
	wantStatus(t, f.do("POST", url, "admin", `{"oldPassword":"`+testutil.Password+`","password":"`+strings.Repeat("x", 72)+`"}`), http.StatusBadRequest)
	wantStatus(t, f.do("POST", url, "admin", `not json`), http.StatusBadRequest)
	wantSuperuserPassword(t, f.s.App, "jelle@example.com", testutil.Password) // refused changes touched nothing

	oldToken := f.tok["admin"]
	rec := f.do("POST", url, "admin", `{"oldPassword":"`+testutil.Password+`","password":"another long password"}`)
	wantStatus(t, rec, http.StatusOK)
	fresh, _ := decode(t, rec)["token"].(string)
	if fresh == "" {
		t.Fatal("no fresh token")
	}
	// The old session ended, the fresh one works, and the new password signs in.
	wantStatus(t, f.s.Get("/api/household", oldToken), http.StatusUnauthorized)
	wantStatus(t, f.s.Get("/api/household", fresh), http.StatusOK)
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password", Body: `{"identity":"jelle@example.com","password":"another long password"}`}), http.StatusOK)
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password", Body: `{"identity":"jelle@example.com","password":"` + testutil.Password + `"}`}), http.StatusBadRequest)
	// The admin is the owner: the superuser follows.
	wantSuperuserPassword(t, f.s.App, "jelle@example.com", "another long password")

	// Another person's change leaves the owner's sessions and superuser alone.
	wantStatus(t, f.do("POST", url, "adult", `{"oldPassword":"`+testutil.Password+`","password":"third long password"}`), http.StatusOK)
	wantStatus(t, f.s.Get("/api/household", fresh), http.StatusOK)
	wantSuperuserPassword(t, f.s.App, "jelle@example.com", "another long password")
	// A superuser is not a person.
	su := testutil.Token(t, newSuperuser(t, f.s.App))
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: url, Token: su, Body: `{"oldPassword":"password1234","password":"another long password"}`}), http.StatusForbidden)
}

func TestSignOutEverywhere(t *testing.T) {
	f := newFixture(t)
	f.tok["adult"] = testutil.Token(t, f.adult)
	url := "/api/account/sign-out-everywhere"
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: url}), http.StatusUnauthorized)
	su := testutil.Token(t, newSuperuser(t, f.s.App))
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: url, Token: su}), http.StatusForbidden)

	// A second token of the same person (another device) and the owner's superuser token.
	other := testutil.Token(t, f.adult)
	owner, err := f.s.App.FindAuthRecordByEmail("users", "jelle@example.com")
	if err != nil {
		t.Fatal(err)
	}
	ownerOther := testutil.Token(t, owner)
	ownerSu, err := f.s.App.FindAuthRecordByEmail(core.CollectionNameSuperusers, "jelle@example.com")
	if err != nil {
		t.Fatal(err)
	}
	suToken := testutil.Token(t, ownerSu)
	wantStatus(t, f.s.Get("/api/household", ownerOther), http.StatusOK)
	wantStatus(t, f.s.Get("/api/collections/_superusers/records", suToken), http.StatusOK)

	wantStatus(t, f.do("POST", url, "adult", ``), http.StatusNoContent)
	wantStatus(t, f.s.Get("/api/household", f.tok["adult"]), http.StatusUnauthorized)
	wantStatus(t, f.s.Get("/api/household", other), http.StatusUnauthorized)
	// Nobody else's sessions end.
	wantStatus(t, f.s.Get("/api/household", f.tok["admin"]), http.StatusOK)
	wantStatus(t, f.s.Get("/api/household", ownerOther), http.StatusOK)
	// The password still signs in.
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password", Body: `{"identity":"` + f.adult.Email() + `","password":"` + testutil.Password + `"}`}), http.StatusOK)

	// The owner's sessions end, and so does the superuser's.
	wantStatus(t, f.do("POST", url, "admin", ``), http.StatusNoContent)
	wantStatus(t, f.s.Get("/api/household", f.tok["admin"]), http.StatusUnauthorized)
	wantStatus(t, f.s.Get("/api/household", ownerOther), http.StatusUnauthorized)
	wantStatus(t, f.s.Get("/api/collections/_superusers/records", suToken), http.StatusUnauthorized) // an ended superuser token is no token (PocketBase v0.42 answers 401 to a token that loads nobody)
}

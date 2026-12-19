// @file seed_test.go
// @description Tests the fake household: the people of docs/api/household.md, their sign-ins, and that seeding twice changes nothing.
package seed_test

import (
	"testing"

	"harbour/internal/config"
	"harbour/internal/household"
	"harbour/internal/seed"
	"harbour/internal/testutil"
)

func TestEnsureSeedsTheCanvasHousehold(t *testing.T) {
	app := testutil.NewApp(t)
	if err := seed.Ensure(app, "harbour-dev-only"); err != nil {
		t.Fatal(err)
	}

	h, err := household.Get(app)
	if err != nil || h.GetString("name") != "The Verbeek home" || h.GetString("timeZone") != "Europe/Amsterdam" {
		t.Fatalf("household = %v, %v", h, err)
	}
	jelle, err := app.FindAuthRecordByEmail("users", "jelle@harbour.test")
	if err != nil {
		t.Fatal(err)
	}
	view, err := household.Load(app, jelle)
	if err != nil {
		t.Fatal(err)
	}

	type row struct {
		name, role, hue, birth, group string
		admin, signIn                 bool
	}
	want := []row{
		{"Jelle", "adult", "blue", "", "", true, true},
		{"Mila", "adult", "orange", "", "", false, true},
		{"Nina", "kid", "teal", "2017-03-02", "group 5", false, false},
		{"Tim", "kid", "purple", "2019-06-14", "group 3", false, false},
		{"Pip", "kid", "pink", "2024-01-20", "", false, false},
	}
	if len(view.People) != len(want) {
		t.Fatalf("%d people, want %d", len(view.People), len(want))
	}
	for i, w := range want {
		p := view.People[i]
		got := row{p.Name, string(p.Role), p.Hue, p.BirthDate, p.SchoolGroup, p.Admin, p.HasSignIn}
		if got != w {
			t.Errorf("person %d = %+v, want %+v", i, got, w)
		}
	}

	for _, email := range []string{"jelle@harbour.test", "mila@harbour.test"} {
		rec, err := app.FindAuthRecordByEmail("users", email)
		if err != nil || !rec.ValidatePassword("harbour-dev-only") {
			t.Errorf("%s cannot sign in with the fake password (%v)", email, err)
		}
	}
}

func TestEnsureIsIdempotentAndLeavesARealHouseholdAlone(t *testing.T) {
	app := testutil.NewApp(t)
	for i := 0; i < 2; i++ {
		if err := seed.Ensure(app, "harbour-dev-only"); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := app.CountRecords("users"); n != 5 {
		t.Errorf("%d people after seeding twice", n)
	}
	if n, _ := app.CountRecords("household"); n != 1 {
		t.Errorf("%d households after seeding twice", n)
	}

	real := testutil.NewApp(t)
	testutil.CreateHousehold(t, real)
	testutil.CreateAdmin(t, real, "real@example.org")
	if err := seed.Ensure(real, ""); err != nil {
		t.Fatal(err)
	}
	if n, _ := real.CountRecords("users"); n != 1 {
		t.Errorf("the seed added people to a real household: %d", n)
	}
}

func TestEmptyPasswordFallsBackToTheDefault(t *testing.T) {
	app := testutil.NewApp(t)
	if err := seed.Ensure(app, ""); err != nil {
		t.Fatal(err)
	}
	rec, _ := app.FindAuthRecordByEmail("users", "jelle@harbour.test")
	if !rec.ValidatePassword(config.DefaultFakePassword) {
		t.Error("the default fake password does not work")
	}
}

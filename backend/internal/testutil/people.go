// @file people.go
// @description Factories for a household and its people, written straight to the records so testutil never imports internal/household.
// Used by: tests in every backend package.
//
// A person without an e-mail address gets a random password, as internal/household does, so the record is valid but
// nobody can sign in as them.
package testutil

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Password is what every test person with a sign-in has.
const Password = "password1234"

// Person describes a test person. Zero values give an adult called after the e-mail address, with no admin rights.
type Person struct {
	Name        string
	Email       string // empty: the person has no sign-in
	Role        string // adult (default) or kid
	Admin       bool
	Hue         string // default gray
	BirthDate   string
	SchoolGroup string
}

// CreateHousehold saves the household row ("The Verbeek home", Europe/Amsterdam).
func CreateHousehold(t testing.TB, app core.App) *core.Record {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("household")
	if err != nil {
		t.Fatal(err)
	}
	h := core.NewRecord(col)
	h.Set("name", "The Verbeek home")
	h.Set("timeZone", "Europe/Amsterdam")
	if err := app.Save(h); err != nil {
		t.Fatalf("create household: %v", err)
	}
	return h
}

// CreatePerson saves a person. Hooks registered on app run as usual.
func CreatePerson(t testing.TB, app core.App, p Person) *core.Record {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name == "" && p.Email != "" {
		local := strings.SplitN(p.Email, "@", 2)[0]
		p.Name = strings.ToUpper(local[:1]) + local[1:]
	}
	if p.Role == "" {
		p.Role = "adult"
	}
	if p.Hue == "" {
		p.Hue = "gray"
	}
	rec := core.NewRecord(col)
	rec.Set("name", p.Name)
	rec.Set("initial", strings.ToUpper(p.Name[:1]))
	rec.Set("role", p.Role)
	rec.Set("admin", p.Admin)
	rec.Set("hue", p.Hue)
	rec.Set("birthDate", p.BirthDate)
	rec.Set("schoolGroup", p.SchoolGroup)
	if p.Email != "" && p.Role != "kid" { // a kid never signs in: the address is left out, a token is minted with Token
		rec.SetEmail(p.Email)
		rec.SetPassword(Password)
		rec.SetVerified(true)
	} else {
		rec.SetRandomPassword()
	}
	if err := app.Save(rec); err != nil {
		t.Fatalf("create person %q: %v", p.Name, err)
	}
	return rec
}

// CreateAdmin saves an adult administrator who can sign in.
func CreateAdmin(t testing.TB, app core.App, email string) *core.Record {
	t.Helper()
	return CreatePerson(t, app, Person{Email: email, Admin: true})
}

// CreateAdult saves an adult (not an administrator) who can sign in.
func CreateAdult(t testing.TB, app core.App, email string) *core.Record {
	t.Helper()
	return CreatePerson(t, app, Person{Email: email})
}

// CreateKid saves a kid. A kid never signs in, so the address only names them and is not stored; a test that needs a kid's token mints one
// with Token, as a stale or forged token would arrive.
func CreateKid(t testing.TB, app core.App, email string) *core.Record {
	t.Helper()
	return CreatePerson(t, app, Person{Email: email, Role: "kid"}) // CreatePerson names the kid after the address and leaves the address out
}

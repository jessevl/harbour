// @file owner_test.go
// @description Tests of the accounts at start: HARBOUR_ADMIN_* makes the owner and, through the mirror, the superuser on an empty server and does nothing otherwise; HARBOUR_RESET_ADMIN_* resets the owner or a named person, ends sessions, spends an open setup claim, and never logs the password.
// Used by: go test.
package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/config"
	"harbour/internal/household"
	"harbour/internal/testutil"
)

const (
	envPassword = "an environment password"
	newPassword = "a brand new password"
)

func testLog() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func mustUser(t *testing.T, app core.App, email string) *core.Record {
	t.Helper()
	u, err := app.FindAuthRecordByEmail("users", email)
	if err != nil {
		t.Fatalf("no person %s: %v", email, err)
	}
	return u
}

func superuserAccepts(t *testing.T, app core.App, email, password string) bool {
	t.Helper()
	su, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, email)
	return err == nil && su.ValidatePassword(password)
}

func TestOwnerFromEnvironment(t *testing.T) {
	app := testutil.NewApp(t)
	household.RegisterHooks(app)
	log, buf := testLog()
	cfg := config.Config{AdminEmail: "jelle@example.com", AdminPassword: envPassword, TimeZone: "Europe/Amsterdam"}

	for i := 0; i < 2; i++ { // the second call finds a person and does nothing
		if err := ensureOwner(app, log, cfg); err != nil {
			t.Fatal(err)
		}
	}
	h, err := household.Get(app)
	if err != nil || h.GetString("name") != "Home" || h.GetString("timeZone") != "Europe/Amsterdam" {
		t.Fatalf("household = %v, %v", h, err)
	}
	owner, _ := household.Owner(app)
	if owner == nil || owner.Email() != "jelle@example.com" || owner.GetString("name") != "jelle" || owner.GetString("role") != "adult" || !owner.GetBool("admin") || !owner.ValidatePassword(envPassword) {
		t.Fatalf("owner = %v", owner)
	}
	if n, _ := household.CountPeople(app); n != 1 {
		t.Errorf("%d people", n)
	}
	if !superuserAccepts(t, app, "jelle@example.com", envPassword) {
		t.Error("the owner's superuser does not accept the password")
	}
	if all, _ := app.FindAllRecords(core.CollectionNameSuperusers); len(all) != 1 {
		t.Errorf("%d superusers", len(all))
	}
	if strings.Contains(buf.String(), envPassword) {
		t.Error("the password was logged")
	}
	if !strings.Contains(buf.String(), "already has people") {
		t.Errorf("the second start does not say why it did nothing: %s", buf)
	}
	if !strings.Contains(buf.String(), "level=INFO msg=\"The household's time zone is Europe/Amsterdam\"") || strings.Contains(buf.String(), "level=WARN") {
		t.Errorf("the zone is not said once, plainly: %s", buf)
	}
}

func TestOwnerFromEnvironmentTimeZoneFallsBackToUTC(t *testing.T) {
	for tz, want := range map[string]string{"": "TZ is not set", "Mars/Base": `TZ \"Mars/Base\" is not a time zone name`, "Local": `TZ \"Local\" is not a time zone name`} {
		app := testutil.NewApp(t)
		household.RegisterHooks(app)
		log, buf := testLog()
		if err := ensureOwner(app, log, config.Config{AdminEmail: "a@example.com", AdminPassword: envPassword, TimeZone: tz}); err != nil {
			t.Fatal(err)
		}
		if h, err := household.Get(app); err != nil || h.GetString("timeZone") != "UTC" {
			t.Errorf("TZ %q: household = %v, %v", tz, h, err)
		}
		if !strings.Contains(buf.String(), "level=WARN msg=\""+want) || !strings.Contains(buf.String(), "timeZone=UTC") {
			t.Errorf("TZ %q: the fallback to UTC is not warned about: %s", tz, buf)
		}
	}
}

func TestOwnerFromEnvironmentDoesNothingWhenItShouldNot(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Config
		seed bool
		want string
	}{
		{"short password", config.Config{AdminEmail: "a@example.com", AdminPassword: "short"}, false, "did not create the owner"},
		{"password over 71 bytes", config.Config{AdminEmail: "a@example.com", AdminPassword: strings.Repeat("x", 72)}, false, "did not create the owner"},
		{"not an address", config.Config{AdminEmail: "nope", AdminPassword: envPassword}, false, "did not create the owner"},
		{"only the address", config.Config{AdminEmail: "a@example.com"}, false, "must both be set"},
		{"only the password", config.Config{AdminPassword: envPassword}, false, "must both be set"},
		{"setup token set", config.Config{AdminEmail: "a@example.com", AdminPassword: envPassword, SetupToken: "0123456789abcdef"}, false, "HARBOUR_SETUP_TOKEN"},
		{"people exist", config.Config{AdminEmail: "a@example.com", AdminPassword: envPassword}, true, "already has people"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := testutil.NewApp(t)
			household.RegisterHooks(app)
			if tc.seed {
				testutil.CreateHousehold(t, app)
				testutil.CreatePerson(t, app, testutil.Person{Email: "existing@example.com", Admin: true})
			}
			before, _ := household.CountPeople(app)
			sus, _ := app.FindAllRecords(core.CollectionNameSuperusers)
			log, buf := testLog()
			if err := ensureOwner(app, log, tc.cfg); err != nil {
				t.Fatal(err)
			}
			if after, _ := household.CountPeople(app); after != before {
				t.Errorf("people %d -> %d", before, after)
			}
			if need, _ := household.NeedsSetup(app); need == tc.seed {
				t.Errorf("needsSetup = %v", need)
			}
			if after, _ := app.FindAllRecords(core.CollectionNameSuperusers); len(after) != len(sus) {
				t.Errorf("superusers %d -> %d", len(sus), len(after))
			}
			if !strings.Contains(buf.String(), tc.want) {
				t.Errorf("log does not say why (%q): %s", tc.want, buf)
			}
			for _, secret := range []string{envPassword, "short", strings.Repeat("x", 72)} {
				if tc.cfg.AdminPassword == secret && strings.Contains(buf.String(), secret) {
					t.Errorf("the password was logged: %s", buf)
				}
			}
		})
	}
}

// The wiring: a server started with the variables on an empty database lets the owner sign in to the database admin.
func TestOwnerFromEnvironmentOnServe(t *testing.T) {
	s := newTestServer(t, config.Config{AdminEmail: "admin@example.com", AdminPassword: envPassword})
	wantCode := func(collection, password string, want int) {
		t.Helper()
		rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/" + collection + "/auth-with-password", Body: `{"identity":"admin@example.com","password":"` + password + `"}`})
		if rec.Code != want {
			t.Fatalf("%s sign-in: %d %s", collection, rec.Code, rec.Body)
		}
	}
	wantCode("users", envPassword, http.StatusOK)
	wantCode("_superusers", envPassword, http.StatusOK)
	wantCode("_superusers", "wrong password!", http.StatusBadRequest)
}

func resetFixture(t *testing.T) (app core.App, owner, adult *core.Record) {
	t.Helper()
	a := testutil.NewApp(t)
	household.RegisterHooks(a)
	testutil.CreateHousehold(t, a)
	owner = testutil.CreatePerson(t, a, testutil.Person{Email: "owner@example.com", Admin: true})
	adult = testutil.CreatePerson(t, a, testutil.Person{Email: "adult@example.com"})
	return a, owner, adult
}

func TestManagedResetSetsTheDatabaseAdminAndLeavesTheOwnerAlone(t *testing.T) {
	a := testutil.NewApp(t)
	household.RegisterHooksFor(a, true)
	testutil.CreateHousehold(t, a)
	testutil.CreatePerson(t, a, testutil.Person{Email: "owner@example.com", Admin: true})
	if n, _ := a.CountRecords(core.CollectionNameSuperusers); n != 0 {
		t.Fatalf("%d superusers after a managed owner was made, want none", n)
	}
	log, buf := testLog()
	if err := resetAdminPassword(a, log, config.Config{ResetAdminPassword: newPassword}, true); err != nil {
		t.Fatal(err)
	}
	if !superuserAccepts(t, a, household.DBAdminEmail, newPassword) {
		t.Error("the database admin has no new password")
	}
	if mustUser(t, a, "owner@example.com").ValidatePassword(newPassword) {
		t.Error("the owner's password changed")
	}
	if strings.Contains(buf.String(), newPassword) {
		t.Errorf("the password is in the log: %s", buf.String())
	}
}

func TestResetOwnerPassword(t *testing.T) {
	app, owner, adult := resetFixture(t)
	oldToken := testutil.Token(t, owner)
	log, buf := testLog()
	if err := resetAdminPassword(app, log, config.Config{ResetAdminPassword: newPassword}, false); err != nil {
		t.Fatal(err)
	}
	got := mustUser(t, app, "owner@example.com")
	if !got.ValidatePassword(newPassword) || got.ValidatePassword(testutil.Password) {
		t.Fatal("the owner's password was not reset")
	}
	if !superuserAccepts(t, app, "owner@example.com", newPassword) {
		t.Error("the superuser did not follow")
	}
	if _, err := app.FindAuthRecordByToken(oldToken, core.TokenTypeAuth); err == nil {
		t.Error("an old session still works")
	}
	if !mustUser(t, app, adult.Email()).ValidatePassword(testutil.Password) {
		t.Error("another person's password changed")
	}
	out := buf.String()
	if !strings.Contains(out, "HARBOUR_RESET_ADMIN_PASSWORD set the password of owner@example.com; remove it from the environment now") || !strings.Contains(out, "level=WARN") {
		t.Errorf("warning missing: %s", out)
	}
	if strings.Contains(out, newPassword) {
		t.Error("the password was logged")
	}
}

func TestResetNamedPersonLeavesTheSuperuserAlone(t *testing.T) {
	app, owner, _ := resetFixture(t)
	suBefore, _ := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, owner.Email())
	log, _ := testLog()
	cfg := config.Config{ResetAdminPassword: newPassword, ResetAdminEmail: "adult@example.com"}
	if err := resetAdminPassword(app, log, cfg, false); err != nil {
		t.Fatal(err)
	}
	if !mustUser(t, app, "adult@example.com").ValidatePassword(newPassword) {
		t.Error("the named person was not reset")
	}
	if !mustUser(t, app, "owner@example.com").ValidatePassword(testutil.Password) || !superuserAccepts(t, app, "owner@example.com", testutil.Password) {
		t.Error("the owner or its superuser changed")
	}
	if su, _ := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, owner.Email()); su.TokenKey() != suBefore.TokenKey() {
		t.Error("the superuser's sessions ended")
	}
	// The named owner's superuser follows.
	cfg.ResetAdminEmail = "OWNER@example.com"
	if err := resetAdminPassword(app, log, cfg, false); err != nil {
		t.Fatal(err)
	}
	if !superuserAccepts(t, app, "owner@example.com", newPassword) {
		t.Error("naming the owner did not move the superuser")
	}
}

func TestResetChangesNothingWhenItCannot(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Config
		want string
	}{
		{"short password", config.Config{ResetAdminPassword: "short"}, "not a valid password"},
		{"password over 71 bytes", config.Config{ResetAdminPassword: strings.Repeat("y", 72)}, "not a valid password"},
		{"unknown address", config.Config{ResetAdminPassword: newPassword, ResetAdminEmail: "nobody@example.com"}, "nobody has the e-mail address"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app, _, _ := resetFixture(t)
			log, buf := testLog()
			if err := resetAdminPassword(app, log, tc.cfg, false); err != nil {
				t.Fatal(err)
			}
			for _, e := range []string{"owner@example.com", "adult@example.com"} {
				if !mustUser(t, app, e).ValidatePassword(testutil.Password) {
					t.Errorf("%s changed", e)
				}
			}
			if !strings.Contains(buf.String(), tc.want) || strings.Contains(buf.String(), "remove it from the environment") {
				t.Errorf("log: %s", buf)
			}
			if strings.Contains(buf.String(), tc.cfg.ResetAdminPassword) {
				t.Error("the password was logged")
			}
		})
	}
}

func TestResetWithoutAnOwnerChangesNothing(t *testing.T) {
	app := testutil.NewApp(t)
	household.RegisterHooks(app)
	log, buf := testLog()
	if err := resetAdminPassword(app, log, config.Config{ResetAdminPassword: newPassword}, false); err != nil {
		t.Fatal(err)
	}
	if n, _ := household.CountPeople(app); n != 0 || !strings.Contains(buf.String(), "no owner") {
		t.Errorf("people %d, log %s", n, buf)
	}
	if err := resetAdminPassword(app, log, config.Config{}, false); err != nil {
		t.Fatal(err)
	}
}

// Yard's claim is open until its admin has a password; a reset by hand spends it, with the setup token still set.
func TestResetSpendsAnOpenSetupClaim(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const body = `{"household":{"name":"The Verbeeks","timeZone":"Europe/Amsterdam"},"admin":{"name":"Jelle","email":"jelle@example.com"},"publicUrl":"https://harbour.local"}`
	s := newTestServer(t, config.Config{SetupToken: token})
	post := func() int {
		return s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/setup/claim", Body: body, Headers: map[string]string{household.SetupTokenHeader: token}}).Code
	}
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/setup/claim", Body: body, Headers: map[string]string{household.SetupTokenHeader: token}})
	if rec.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", rec.Code, rec.Body)
	}
	link := decode(t, rec)["url"].(string)
	claimToken := link[strings.LastIndex(link, "/")+1:]

	log, _ := testLog()
	if err := resetAdminPassword(s.App, log, config.Config{SetupToken: token, ResetAdminPassword: newPassword}, false); err != nil {
		t.Fatal(err)
	}
	if !superuserAccepts(t, s.App, "jelle@example.com", newPassword) {
		t.Error("the owner's superuser does not accept the reset password")
	}
	if code := post(); code != http.StatusConflict {
		t.Errorf("the claim after a reset answers %d, want 409", code)
	}
	if code := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/claim/" + claimToken + "/accept", Body: `{"password":"another long password"}`}).Code; code != http.StatusNotFound {
		t.Errorf("the old claim link answers %d, want 404", code)
	}
	rec = s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password", Body: `{"identity":"jelle@example.com","password":"` + newPassword + `"}`})
	if rec.Code != http.StatusOK {
		t.Errorf("sign-in with the reset password: %d", rec.Code)
	}
}

func TestOwnerWithoutSuperuserGetsOneAtStart(t *testing.T) {
	app, owner, _ := resetFixture(t)
	su, _ := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, owner.Email())
	extra := core.NewRecord(su.Collection())
	extra.SetEmail("root@example.com")
	extra.SetPassword("password1234")
	if err := app.Save(extra); err != nil {
		t.Fatal(err)
	}
	if err := app.Delete(su); err != nil {
		t.Fatal(err)
	}
	log, buf := testLog()
	for i := 0; i < 2; i++ {
		if err := ensureOwnerSuperuser(app, log); err != nil {
			t.Fatal(err)
		}
	}
	if !superuserAccepts(t, app, owner.Email(), testutil.Password) {
		t.Error("the owner has no superuser")
	}
	if strings.Count(buf.String(), "Created the superuser") != 1 {
		t.Errorf("log: %s", buf)
	}
}

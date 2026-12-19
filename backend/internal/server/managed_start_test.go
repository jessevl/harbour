// @file managed_start_test.go
// @description Tests the managed start: leftover superusers go, only dbadmin stays, no installer superuser or link, OTP and OAuth2 are off on users; standalone keeps its superuser.
package server

import (
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/config"
	"harbour/internal/household"
	"harbour/internal/testutil"
)

func addSuperuser(t *testing.T, app core.App, email string) {
	t.Helper()
	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	r := core.NewRecord(col)
	r.SetEmail(email)
	r.SetPassword("a long enough password")
	if err := app.Save(r); err != nil {
		t.Fatal(err)
	}
}

func superuserEmails(t *testing.T, app core.App) []string {
	t.Helper()
	all, err := app.FindAllRecords(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range all {
		out = append(out, r.Email())
	}
	return out
}

func TestManagedStartRemovesEveryOtherSuperuser(t *testing.T) {
	var installer func(core.App, *core.Record, string) error = func(core.App, *core.Record, string) error { return nil }
	s := newTestServerWith(t, config.Config{YardURL: suiteYard, SuiteSecret: suiteSecret}, func(app *tests.TestApp) {
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			err := se.Next()
			installer = se.InstallerFunc
			return err
		})
	})
	if installer != nil {
		t.Error("a managed start leaves PocketBase's installer func set: it would make __pbinstaller@example.com and print a /_/ link")
	}
	addSuperuser(t, s.App, "jelle@example.com") // the owner's mirror from a standalone first run
	addSuperuser(t, s.App, core.DefaultInstallerEmail)
	s.Restart(t)
	if got := superuserEmails(t, s.App); len(got) != 0 {
		t.Fatalf("superusers after a managed start: %v, want none", got)
	}

	if _, err := household.SetDBAdmin(s.App, "a long enough password"); err != nil {
		t.Fatal(err)
	}
	addSuperuser(t, s.App, "jelle@example.com")
	s.Restart(t)
	if got := superuserEmails(t, s.App); len(got) != 1 || got[0] != household.DBAdminEmail {
		t.Fatalf("superusers after a managed start with dbadmin on: %v, want only %s", got, household.DBAdminEmail)
	}
}

func TestStandaloneStartKeepsItsSuperuser(t *testing.T) {
	var installer func(core.App, *core.Record, string) error
	s := newTestServerWith(t, config.Config{}, func(app *tests.TestApp) {
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			err := se.Next()
			installer = se.InstallerFunc
			return err
		})
	})
	if installer == nil {
		t.Error("standalone lost its installer hint")
	}
	addSuperuser(t, s.App, "jelle@example.com")
	s.Restart(t)
	if got := superuserEmails(t, s.App); len(got) != 1 || got[0] != "jelle@example.com" {
		t.Fatalf("standalone superusers: %v, want the owner's", got)
	}
}

func TestManagedStartTurnsOffOTPAndOAuth2(t *testing.T) {
	s := managedServer(t)
	col, err := s.App.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	col.OTP.Enabled = true
	col.OAuth2.Enabled = true
	if err := s.App.Save(col); err != nil {
		t.Fatal(err)
	}
	s.Restart(t)
	col, _ = s.App.FindCollectionByNameOrId("users")
	if col.OTP.Enabled || col.OAuth2.Enabled {
		t.Fatalf("after a managed start: otp %v, oauth2 %v, want both off", col.OTP.Enabled, col.OAuth2.Enabled)
	}
	for _, url := range []string{"/api/collections/users/request-otp", "/api/collections/users/auth-with-otp", "/api/collections/users/auth-with-oauth2"} {
		rec := s.Do(testutil.Request{Method: http.MethodPost, URL: url, Body: `{"email":"jelle@example.com","otpId":"x","password":"x","provider":"google","code":"x","codeVerifier":"x","redirectURL":"https://a.b"}`, RemoteAddr: "198.51.100.2:1"})
		if rec.Code == http.StatusOK || rec.Code == http.StatusNoContent {
			t.Errorf("%s: %d, want a refusal", url, rec.Code)
		}
	}
}

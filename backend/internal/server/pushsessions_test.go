// @file pushsessions_test.go
// @description The wiring of push's session hook: Sign out everywhere and a password change through the account routes remove every push subscription of the person, and nobody else's.
package server

import (
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/config"
	"harbour/internal/testutil"
)

func addPushRow(t *testing.T, app core.App, user, endpoint string) {
	t.Helper()
	_, err := app.DB().NewQuery("INSERT INTO push_subscriptions (id, `user`, endpoint, p256dh, auth, label, failures, kinds, mailAccounts, preview, created, updated) VALUES ({:id}, {:u}, {:e}, 'p', 'a', 'iPad · Safari', 0, '[\"care\",\"mail\"]', '[]', TRUE, '2026-11-12 08:00:00.000Z', '2026-11-12 08:00:00.000Z')").
		Bind(dbx.Params{"id": core.GenerateDefaultRandomId(), "u": user, "e": endpoint}).Execute()
	if err != nil {
		t.Fatal(err)
	}
}

func pushRowsOf(t *testing.T, app core.App, user string) int {
	t.Helper()
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM push_subscriptions WHERE `user` = {:u}").Bind(dbx.Params{"u": user}).Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSessionsEndingRemovePushSubscriptions(t *testing.T) {
	s := newTestServer(t, config.Config{})
	testutil.CreateHousehold(t, s.App)
	mila := testutil.CreatePerson(t, s.App, testutil.Person{Name: "Mila", Email: "mila@harbour.test"})
	jelle := testutil.CreatePerson(t, s.App, testutil.Person{Name: "Jelle", Email: "jelle@harbour.test"})
	addPushRow(t, s.App, mila.Id, "https://push.example/mila-ipad")
	addPushRow(t, s.App, mila.Id, "https://push.example/mila-phone")
	addPushRow(t, s.App, jelle.Id, "https://push.example/jelle-phone")

	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/account/sign-out-everywhere", Token: testutil.Token(t, mila)})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("sign out everywhere: %d %s", rec.Code, rec.Body)
	}
	if n := pushRowsOf(t, s.App, mila.Id); n != 0 {
		t.Errorf("after Sign out everywhere Mila has %d subscriptions", n)
	}
	if n := pushRowsOf(t, s.App, jelle.Id); n != 1 {
		t.Errorf("Jelle's subscription went with Mila's sessions (%d left)", n)
	}

	rec = s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/account/password", Token: testutil.Token(t, jelle), Body: `{"oldPassword":"` + testutil.Password + `","password":"another long password"}`})
	if rec.Code != http.StatusOK {
		t.Fatalf("password change: %d %s", rec.Code, rec.Body)
	}
	if n := pushRowsOf(t, s.App, jelle.Id); n != 0 {
		t.Errorf("after a password change Jelle has %d subscriptions", n)
	}
}

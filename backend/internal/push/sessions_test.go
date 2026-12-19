// @file sessions_test.go
// @description A person's push subscriptions go when their token key is renewed (Sign out everywhere, a password change), and only theirs; any other change to the person keeps them.
package push_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/push"
)

func subscriptionsOf(t *testing.T, e *env, user string) int {
	t.Helper()
	var n int
	if err := e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM push_subscriptions WHERE `user` = {:u}").Bind(dbx.Params{"u": user}).Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSubscriptionsEndWithTheSessions(t *testing.T) {
	e := newEnv(t)
	push.RegisterHooks(e.srv.App)
	e.subscribe(t, e.rie, e.fake.NewSubscription())
	e.subscribe(t, e.rie, e.fake.NewSubscription())
	e.subscribe(t, e.hans, e.fake.NewSubscription())

	// A change that ends no session (a new name) keeps them.
	rie, err := e.srv.App.FindRecordById("users", e.rie.Id)
	if err != nil {
		t.Fatal(err)
	}
	rie.Set("name", "Oma Rie de Vries")
	if err := e.srv.App.Save(rie); err != nil {
		t.Fatal(err)
	}
	if n := subscriptionsOf(t, e, e.rie.Id); n != 2 {
		t.Fatalf("a rename left %d subscriptions, want 2", n)
	}

	// Sign out everywhere renews the token key.
	rie, _ = e.srv.App.FindRecordById("users", e.rie.Id)
	rie.RefreshTokenKey()
	if err := e.srv.App.Save(rie); err != nil {
		t.Fatal(err)
	}
	if n := subscriptionsOf(t, e, e.rie.Id); n != 0 {
		t.Fatalf("after the sessions ended %d subscriptions are left", n)
	}
	if n := subscriptionsOf(t, e, e.hans.Id); n != 1 {
		t.Fatalf("someone else's subscriptions went too: %d left", n)
	}

	// A password change renews it too (PocketBase does it on save).
	hans, _ := e.srv.App.FindRecordById("users", e.hans.Id)
	hans.SetPassword("a brand new password")
	if err := e.srv.App.Save(hans); err != nil {
		t.Fatal(err)
	}
	if n := subscriptionsOf(t, e, e.hans.Id); n != 0 {
		t.Fatalf("after a password change %d subscriptions are left", n)
	}
}

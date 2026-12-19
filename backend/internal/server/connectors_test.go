// @file connectors_test.go
// @description Tests the connectors wiring: in fake mode Jelle's Work is a seeded feed connector the API shows, the buoy's list has it at rest, the fake controls take the feed down and up, and without HARBOUR_FAKE=1 the controls do not exist.
// Used by: make check (go test ./internal/server).
package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"harbour/internal/config"
	"harbour/internal/connectors"
	"harbour/internal/testutil"
)

func fakeSignIn(t *testing.T, s *testutil.Server, who string) string {
	t.Helper()
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password", Body: `{"identity":"` + who + `@harbour.test","password":"harbour-dev-only"}`})
	if rec.Code != http.StatusOK {
		t.Fatalf("sign-in of %s: %d %s", who, rec.Code, rec.Body)
	}
	token, _ := decode(t, rec)["token"].(string)
	return token
}

func TestFakeWorkFeedIsAConnector(t *testing.T) {
	s := newTestServer(t, config.Config{Fake: true, FakePassword: "harbour-dev-only"})
	jelle, mila := fakeSignIn(t, s, "jelle"), fakeSignIn(t, s, "mila")

	var list []connectors.View
	if err := json.Unmarshal(s.Get("/api/connectors", jelle).Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("connectors = %d, %v", len(list), err)
	}
	w := list[0]
	if w.Provider != "ics" || w.Label != "Work" || w.State != "ok" || w.Schedule.Every != "30m" || w.Schedule.During != "workdays" || w.Feed == nil || w.Feed.Display == "" {
		t.Errorf("work feed = %+v", w)
	}
	// Mila sees that it exists, in the short form, and has none of her own.
	var theirs []map[string]any
	if err := json.Unmarshal(s.Get("/api/connectors", mila).Body.Bytes(), &theirs); err != nil || len(theirs) != 1 || theirs[0]["collections"] != nil {
		t.Errorf("mila's list = %v, %v", theirs, err)
	}
	var st struct {
		Sources []connectors.Source `json:"sources"`
	}
	_ = json.Unmarshal(s.Get("/api/sources/status", jelle).Body.Bytes(), &st)
	if len(st.Sources) == 0 || st.Sources[0].Kind != "connector" || st.Sources[0].State != "ok" || st.Sources[0].Words != "" || st.Sources[0].Action != nil {
		t.Errorf("jelle's sources = %+v", st.Sources)
	}
	_ = json.Unmarshal(s.Get("/api/sources/status", mila).Body.Bytes(), &st)
	for _, x := range st.Sources {
		if x.Kind == "connector" {
			t.Errorf("mila's buoy lists %+v", x)
		}
	}

	// The fake controls take the feed down and up again.
	for _, c := range []struct {
		path string
		want int
	}{
		{"/api/fake/connectors/ics/down", http.StatusNoContent}, {"/api/fake/connectors/ics/up", http.StatusNoContent},
		{"/api/fake/connectors/ics/nonsense", http.StatusBadRequest}, {"/api/fake/connectors/nobody/down", http.StatusNotFound},
	} {
		if got := s.Do(testutil.Request{Method: http.MethodPost, URL: c.path, Token: jelle}); got.Code != c.want {
			t.Errorf("%s = %d, want %d", c.path, got.Code, c.want)
		}
	}
	if got := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/fake/connectors/ics/down"}); got.Code != http.StatusUnauthorized {
		t.Errorf("anonymous control = %d", got.Code)
	}
}

func TestFakeControlsDoNotExistInRealMode(t *testing.T) {
	s := newTestServer(t, config.Config{})
	if got := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/fake/connectors/ics/down"}); got.Code == http.StatusNoContent || got.Code == http.StatusUnauthorized {
		t.Errorf("the fake control answers %d outside fake mode", got.Code)
	}
}

// TestFakeMicrosoftSignInEndToEnd walks Mila's sign-in with the fake household: the device code is approved on the third poll
// and a calendar, a contacts move and a mail account are set up, all against the in-process Microsoft, with no network.
func TestFakeMicrosoftSignInEndToEnd(t *testing.T) {
	s := newTestServer(t, config.Config{Fake: true, FakePassword: "harbour-dev-only"})
	mila := fakeSignIn(t, s, "mila")
	rec := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/connect/microsoft", Token: mila, Body: `{"calendar": true, "contacts": "move", "mail": true, "returnTo": "/onboarding"}`})
	if rec.Code != http.StatusCreated {
		t.Fatalf("start = %d %s", rec.Code, rec.Body)
	}
	flow := decode(t, rec)
	if flow["state"] != "pending" || flow["userCode"] == "" {
		t.Fatalf("flow = %v", flow)
	}
	var done map[string]any
	for i := 0; i < 600 && done == nil; i++ {
		time.Sleep(50 * time.Millisecond)
		got := decode(t, s.Get("/api/connect/flows/"+flow["id"].(string), mila))
		switch got["state"] {
		case "done":
			done = got
		case "pending":
		default:
			t.Fatalf("flow ended %v", got)
		}
	}
	if done == nil {
		t.Fatal("the sign-in never finished")
	}
	if done["error"] != "" || done["connector"] == nil {
		t.Fatalf("done = %v", done)
	}
	var list []map[string]any
	_ = json.Unmarshal(s.Get("/api/connectors", mila).Body.Bytes(), &list)
	if len(list) < 1 || list[0]["provider"] != "microsoft" || list[0]["account"] != "mila@outlook.com" || list[0]["mailAccount"] == nil {
		t.Fatalf("mila's connectors = %v", list)
	}
	// Let the move finish before the test ends: its writes must not outlive the app.
	for i := 0; i < 600; i++ {
		_ = json.Unmarshal(s.Get("/api/connectors", mila).Body.Bytes(), &list)
		if perms, _ := list[0]["permissions"].(map[string]any); perms["contacts"] == "none" && list[0]["moving"] == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	// Revoke at Microsoft: the buoy list asks for a sign-in after the next check.
	if got := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/fake/connectors/microsoft/revoke", Token: mila}); got.Code != http.StatusNoContent {
		t.Fatalf("revoke control = %d", got.Code)
	}
	if got := s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/connectors/" + done["connector"].(string) + "/sync", Token: mila}); got.Code != http.StatusAccepted {
		t.Fatalf("sync = %d", got.Code)
	}
	for i := 0; i < 200; i++ {
		var one map[string]any
		_ = json.Unmarshal(s.Get("/api/connectors/"+done["connector"].(string), mila).Body.Bytes(), &one)
		if one["state"] == "revoked" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("a revoked token never showed")
}

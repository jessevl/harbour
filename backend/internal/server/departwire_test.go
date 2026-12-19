// @file departwire_test.go
// @description Tests removing a person on the whole server: Mila's mail account, ICS feed connector and own calendars and address book go with her, her Family event moves to the Everyone lane, the owner cannot be removed, and a removed person's sign-in stops working.
package server

import (
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/config"
)

func TestRemovingAPersonClearsWhatIsTheirs(t *testing.T) {
	const pw = "harbour-dev-only"
	s := newTestServer(t, config.Config{Fake: true, FakePassword: pw})
	jelle, mila := signIn(t, s, "jelle@harbour.test", pw), signIn(t, s, "mila@harbour.test", pw)
	var milaID string
	if err := s.App.DB().NewQuery("SELECT id FROM users WHERE email = 'mila@harbour.test'").Row(&milaID); err != nil {
		t.Fatal(err)
	}

	if code, out, _ := jsonCall(s, "POST", "/api/mail/accounts", mila, `{"address":"mila@harbour.test","password":"`+pw+`"}`); code != http.StatusCreated {
		t.Fatalf("add mila's mailbox = %d %v", code, out)
	}
	if code, _, body := jsonCall(s, "POST", "/api/connect/ics", mila, `{"url":"https://outlook.office365.com/owa/calendar/fake0000/calendar.ics","name":"Work","for":"me"}`); code != http.StatusCreated && code != http.StatusAccepted {
		t.Fatalf("connect a feed = %d %s", code, body)
	}
	// A Family event for Mila alone.
	var famID string
	if err := s.App.DB().NewQuery("SELECT id FROM dav_collections WHERE owner = '' AND slug = 'family' AND kind = 'calendar'").Row(&famID); err != nil {
		t.Fatal(err)
	}
	code, _, body := jsonCall(s, "POST", "/api/calendar/events", jelle, `{"collection":"`+famID+`","event":{"summary":"Haircut Mila","start":{"dateTime":"2026-11-12T10:00:00","tzid":"Europe/Amsterdam"},"end":{"dateTime":"2026-11-12T11:00:00","tzid":"Europe/Amsterdam"},"for":["`+milaID+`"]}}`)
	if code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("create event = %d %s", code, body)
	}
	count := func(q string) int {
		var n int
		if err := s.App.DB().NewQuery(q).Bind(dbx.Params{"u": milaID}).Row(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count("SELECT COUNT(*) FROM mail_accounts WHERE owner = {:u}") != 1 || count("SELECT COUNT(*) FROM connectors WHERE user = {:u}") != 1 || count("SELECT COUNT(*) FROM dav_collections WHERE owner = {:u}") < 3 {
		t.Fatal("the fixture is not as expected")
	}

	// A role change away from adult is refused while she has accounts; the owner cannot be removed.
	if code, _, body := jsonCall(s, "PATCH", "/api/household/people/"+milaID, jelle, `{"role":"kid"}`); code != http.StatusConflict {
		t.Errorf("role change with accounts = %d %s", code, body)
	}
	var jelleID string
	_ = s.App.DB().NewQuery("SELECT id FROM users WHERE email = 'jelle@harbour.test'").Row(&jelleID)
	if code, _, _ := jsonCall(s, "PATCH", "/api/household/people/"+milaID, jelle, `{"admin":true}`); code != http.StatusOK {
		t.Fatal("make mila an admin")
	}
	if code, _, body := jsonCall(s, "DELETE", "/api/household/people/"+jelleID, mila, ""); code != http.StatusConflict || !strings.Contains(body, "owns this Harbour") {
		t.Errorf("removing the owner = %d %s", code, body)
	}

	if code, _, body := jsonCall(s, "DELETE", "/api/household/people/"+milaID, jelle, ""); code != http.StatusNoContent {
		t.Fatalf("remove mila = %d %s", code, body)
	}
	for _, q := range []string{
		"SELECT COUNT(*) FROM users WHERE id = {:u}",
		"SELECT COUNT(*) FROM mail_accounts WHERE owner = {:u}",
		"SELECT COUNT(*) FROM connectors WHERE user = {:u}",
		"SELECT COUNT(*) FROM dav_collections WHERE owner = {:u}",
		"SELECT COUNT(*) FROM dav_objects WHERE collection NOT IN (SELECT id FROM dav_collections)",
		"SELECT COUNT(*) FROM devices WHERE user = {:u}",
	} {
		if n := count(q); n != 0 {
			t.Errorf("%s = %d after the removal", q, n)
		}
	}
	// Her Family event is the household's again: the Everyone lane, no lane of hers.
	code, out, body := jsonCall(s, "GET", "/api/calendar/range?from=2026-11-12&to=2026-11-13", jelle, "")
	if code != http.StatusOK {
		t.Fatalf("range = %d %s", code, body)
	}
	found := false
	for _, raw := range out["instances"].([]any) {
		in := raw.(map[string]any)
		if in["summary"] != "Haircut Mila" {
			continue
		}
		found = true
		for _, l := range in["lanes"].([]any) {
			if l == milaID {
				t.Errorf("the event keeps a lane for Mila: %v", in["lanes"])
			}
		}
		if len(in["lanes"].([]any)) == 0 {
			t.Errorf("the event has no lane: %v", in)
		}
	}
	if !found {
		t.Errorf("the event is gone: %s", body)
	}
	// Her session ended with her.
	if rec := s.Get("/api/household", mila); rec.Code != http.StatusUnauthorized {
		t.Errorf("mila's token after the removal: %d", rec.Code)
	}
}

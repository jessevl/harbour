// @file findings_wire_test.go
// @description Tests the findings wiring of the server: with HARBOUR_FAKE=1 the seeded school letter becomes the family home page's question ("... found in ...", open-mail).
// Used by: go test.
package server

import (
	"testing"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/config"
)

func TestFakeMailReachesToday(t *testing.T) {
	const pw = "harbour-dev-only"
	// Sit in the seed week (a Monday), as the e2e suite does, so the question never depends on the real date: findings are stamped with the same clock.
	was := calendar.Now
	t.Cleanup(func() { calendar.Now = was })
	s := newTestServer(t, config.Config{Fake: true, FakePassword: pw, Now: time.Date(2026, 11, 9, 7, 42, 0, 0, time.FixedZone("CET", 3600))})
	jelle := signIn(t, s, "jelle@harbour.test", pw)
	var question map[string]any
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		_, today, _ := jsonCall(s, "GET", "/api/home", jelle, "")
		question, _ = today["question"].(map[string]any)
		if question != nil && question["kind"] == "finding" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if question == nil || question["kind"] != "finding" || question["action"] != "open-mail" || question["thread"] == "" {
		t.Errorf("today's question = %v", question)
	}
}

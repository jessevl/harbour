// @file userclock_test.go
// @description The mail service answers "free from today" by the household clock (calendar.Now, which HARBOUR_NOW moves in fake mode), not by the job manager's clock.
// Used by: go test.
package mail_test

import (
	"strings"
	"testing"
	"time"

	"harbour/internal/calendar"
)

func TestFreeTimesFollowTheHouseholdClock(t *testing.T) {
	c := newComposeE2E(t) // the job manager runs on the real time
	fixed := time.Date(2026, 11, 9, 7, 42, 0, 0, time.FixedZone("CET", 3600))
	old := calendar.Now
	calendar.Now = func() time.Time { return fixed }
	t.Cleanup(func() { calendar.Now = old })

	free := c.must("GET", "/api/mail/free?days=1&minutes=60", "")
	if txt, _ := free["text"].(string); !strings.Contains(txt, "Monday 9 November") && !strings.Contains(txt, "Tuesday 10 November") {
		t.Errorf("free from the household's today: %q", txt)
	}
}

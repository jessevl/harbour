// @file eventsource_test.go
// @description The origin line of an event made from a mail: Mila, who does not read Jelle's mail, sees "From a mail from De Rozenhoek school" on the seeded Sports day without the thread.
package mail_test

import (
	"encoding/json"
	"testing"

	"harbour/internal/testutil"
)

func TestSourceWithoutTheThreadForSomeoneWhoDoesNotReadTheMail(t *testing.T) {
	e := newE2E(t)
	e.threadOf("Sports day on Friday 13 November") // the letter is in the mail cache once Jelle's inbox has synced
	mila, err := e.srv.App.FindAuthRecordByEmail("users", "mila@harbour.test")
	if err != nil {
		t.Fatal(err)
	}
	rec := e.srv.Do(testutil.Request{Method: "GET", URL: "/api/calendar/range?from=2026-11-13&to=2026-11-14", Token: testutil.Token(t, mila)})
	var rng struct {
		Instances []struct {
			Summary string
			Source  *struct{ Thread, Label string }
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rng); err != nil {
		t.Fatalf("range: %d %s", rec.Code, rec.Body.String())
	}
	for _, in := range rng.Instances {
		if in.Summary != "Sports day" {
			continue
		}
		if in.Source == nil || in.Source.Thread != "" || in.Source.Label != "From a mail from De Rozenhoek school" {
			t.Errorf("Mila sees source %+v, want the line without the thread", in.Source)
		}
		return
	}
	t.Fatalf("Mila does not see Sports day: %+v", rng.Instances)
}

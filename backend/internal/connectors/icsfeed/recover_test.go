// @file recover_test.go
// @description Tests of a feed that misbehaves for a while: a body cut off before END:VCALENDAR or an empty VCALENDAR where events were keeps the events (a failed check; an empty feed is believed after a day); 401, 403, 404 and 410 keep polling as failing checks, say the link no longer works after a day and never ask to sign in again; a feed an older version marked revoked is checked again.
// Used by: go test.
package icsfeed_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"harbour/internal/connectors"
)

const cutURL = "https://school.fake.harbour.test/term.ics"

// count is the number of events the feed's calendar holds.
func (e *env) count(id string) int {
	e.t.Helper()
	return len(mustList(e.t, e, e.collection(id).ID))
}

// failCheck runs a check that must fail with want.
func (e *env) failCheck(id string, want error) {
	e.t.Helper()
	e.now = e.now.Add(30 * time.Minute)
	if _, err := e.reg.Sync(ctx, id); !errors.Is(err, want) {
		e.t.Fatalf("Sync = %v, want %v", err, want)
	}
}

func (e *env) history(id string) []connectors.HistoryEntry {
	e.t.Helper()
	h, err := e.reg.History(id)
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

func TestCutOffFeedKeepsTheEvents(t *testing.T) {
	e := newEnv(t)
	full := feedText(event("a@t", "One"), event("b@t", "Two"), event("c@t", "Three"))
	e.set.ICS.Set(cutURL, full)
	rec := e.create(cutURL, "School")
	if n := e.count(rec.Id); n != 3 {
		t.Fatalf("events = %d", n)
	}
	// The download ends inside the second event: no END:VCALENDAR.
	e.set.ICS.Set(cutURL, full[:strings.Index(full, "SUMMARY:Two")])
	e.failCheck(rec.Id, connectors.ErrIncomplete)
	if n := e.count(rec.Id); n != 3 {
		t.Errorf("a cut-off feed left %d events, want 3", n)
	}
	if h := e.history(rec.Id); h[0].Result != "failed" || h[0].Error != "incomplete" {
		t.Errorf("history = %+v", h[0])
	}
	// Complete again: one check brings it back to ok with nothing lost.
	e.set.ICS.Set(cutURL, full)
	e.check(rec.Id)
	if v, _ := e.reg.Full(ctx, e.reload(rec.Id)); v.State != "ok" || e.count(rec.Id) != 3 {
		t.Errorf("state %s, %d events", v.State, e.count(rec.Id))
	}
}

func TestEmptyFeedIsBelievedOnlyAfterADay(t *testing.T) {
	e := newEnv(t)
	e.set.ICS.Set(cutURL, feedText(event("a@t", "One"), event("b@t", "Two")))
	rec := e.create(cutURL, "School")
	e.set.ICS.Set(cutURL, feedText()) // a whole VCALENDAR with nothing in it
	e.failCheck(rec.Id, connectors.ErrIncomplete)
	if n := e.count(rec.Id); n != 2 {
		t.Fatalf("an empty feed left %d events, want 2", n)
	}
	// It comes back: the empty answer is forgotten.
	e.set.ICS.Set(cutURL, feedText(event("a@t", "One"), event("b@t", "Two")))
	e.check(rec.Id)
	e.set.ICS.Set(cutURL, feedText())
	start := e.now
	for e.now.Sub(start) < 23*time.Hour {
		e.failCheck(rec.Id, connectors.ErrIncomplete)
	}
	if n := e.count(rec.Id); n != 2 {
		t.Fatalf("a feed empty for less than a day left %d events", n)
	}
	for e.now.Sub(start) < 25*time.Hour {
		e.now = e.now.Add(30 * time.Minute)
		if _, err := e.reg.Sync(ctx, rec.Id); err == nil {
			break
		}
	}
	if n := e.count(rec.Id); n != 0 {
		t.Errorf("a feed empty for a day still holds %d events", n)
	}
	if h := e.history(rec.Id); !strings.Contains(h[0].Note, "has been empty since") {
		t.Errorf("history = %+v", h[0])
	}
}

func TestLinkThatStopsWorkingKeepsPollingAndNeverAsksToSignIn(t *testing.T) {
	for _, status := range []int{401, 403, 404, 410} {
		e := newEnv(t)
		e.set.ICS.Set(cutURL, feedText(event("a@t", "One")))
		rec := e.create(cutURL, "School")
		e.set.ICS.Status(cutURL, status)
		start := e.now
		for i := 0; i < 3; i++ {
			e.failCheck(rec.Id, connectors.ErrLinkBroken)
		}
		v, _ := e.reg.Full(ctx, e.reload(rec.Id))
		if v.State != "failing" || v.StateWords != "School not reachable" {
			t.Errorf("%d: state = %s %q", status, v.State, v.StateWords)
		}
		if e.reload(rec.Id).GetDateTime("nextSyncAt").IsZero() {
			t.Errorf("%d: no next check", status)
		}
		for e.now.Sub(start) <= 24*time.Hour {
			e.failCheck(rec.Id, connectors.ErrLinkBroken)
		}
		v, _ = e.reg.Full(ctx, e.reload(rec.Id))
		if v.State != "failing" || v.StateWords != "School link no longer works" {
			t.Errorf("%d: state after a day = %s %q", status, v.State, v.StateWords)
		}
		if e.count(rec.Id) != 1 {
			t.Errorf("%d: the events were not kept", status)
		}
		if h := e.history(rec.Id); h[0].Error != "link-broken" {
			t.Errorf("%d: history = %+v", status, h[0])
		}
		e.set.ICS.Status(cutURL, 0)
		e.check(rec.Id)
		if v, _ := e.reg.Full(ctx, e.reload(rec.Id)); v.State != "ok" || v.StateWords != "" {
			t.Errorf("%d: state after the link works again = %s %q", status, v.State, v.StateWords)
		}
	}
}

func TestFeedMarkedRevokedByAnOlderVersionIsCheckedAgain(t *testing.T) {
	e := newEnv(t)
	e.set.ICS.Set(cutURL, feedText(event("a@t", "One")))
	rec := e.create(cutURL, "School")
	cur := e.reload(rec.Id)
	cur.Set("state", "revoked")
	cur.Set("stateWords", "School needs you to sign in again")
	if err := e.app.Save(cur); err != nil {
		t.Fatal(err)
	}
	e.check(rec.Id)
	if v, _ := e.reg.Full(ctx, e.reload(rec.Id)); v.State != "ok" || v.StateWords != "" {
		t.Errorf("state = %s %q", v.State, v.StateWords)
	}
}

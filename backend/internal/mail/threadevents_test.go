// @file threadevents_test.go
// @description The thread's `events` (mail.md): the seeded Sports day letter lists the event made from it; the birthday party's thread lists none until its finding is accepted, lists the new event after, and none again after Undo.
package mail_test

import "testing"

func threadEvents(e *e2e, thread string) []jm {
	e.t.Helper()
	d := e.must("GET", "/api/mail/threads/"+thread, "")
	list, ok := d["events"].([]any)
	if !ok {
		e.t.Fatalf("thread %s has no events list: %v", thread, d["events"])
	}
	out := make([]jm, 0, len(list))
	for _, x := range list {
		out = append(out, x.(jm))
	}
	return out
}

func TestThreadListsTheEventsMadeFromItsMails(t *testing.T) {
	e := newE2E(t)
	sports := threadEvents(e, e.threadOf("Sports day on Friday 13 November"))
	if len(sports) != 1 || sports[0]["title"] != "Sports day" || sports[0]["object"] == "" {
		t.Errorf("Sports day thread events = %v", sports)
	}

	party := e.threadOf("Idris turns 8!")
	pf := kindOf(e.findings(party, 1), "event")
	if evs := threadEvents(e, party); len(evs) != 0 {
		t.Fatalf("before accept: %v", evs)
	}
	acc := e.must("POST", "/api/mail/findings/"+pf["id"].(string)+"/accept", "{}")
	made := objectsOf(acc)[0]
	evs := threadEvents(e, party)
	if len(evs) != 1 || evs[0]["object"] != made["id"] || evs[0]["collection"] != made["collection"] ||
		evs[0]["title"] != "Party" || evs[0]["start"] != "2026-11-21T14:00:00+01:00" || evs[0]["allDay"] != false {
		t.Errorf("after accept: %v (made %v)", evs, made)
	}
	e.must("POST", "/api/mail/findings/"+pf["id"].(string)+"/undo", "")
	if evs := threadEvents(e, party); len(evs) != 0 {
		t.Errorf("after undo: %v", evs)
	}
}

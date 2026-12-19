// @file recover_test.go
// @description Tests against the fake Google of the sync that recovers by itself: the calendar list is read with hidden calendars and every page, a calendar that leaves the list keeps its copy, and an event Google refuses to change (forbiddenForNonOrganizer) is set aside while the others go out.
// Used by: go test.
package google_test

import (
	"strings"
	"testing"
)

// view returns the connector's collections as GET /api/connectors/{id} gives them.
func (e *env) view(id string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	for _, c := range e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))["collections"].([]any) {
		out = append(out, c.(map[string]any))
	}
	return out
}

func TestGoogleListsHiddenCalendarsAndEveryPage(t *testing.T) {
	e := newEnv(t)
	// Two calendars of the fake, three more: with three per page the list has two pages, and one of them is hidden.
	e.g.AddCalendar("school@group.calendar.google.com", "School", false)
	e.g.AddCalendar("hidden@group.calendar.google.com", "Old club", true)
	e.g.AddCalendar("work@group.calendar.google.com", "Work", false)
	id, _ := e.signedIn(`{"calendar":true}`)
	names := map[string]bool{}
	for _, c := range e.view(id) {
		names[str(c["remoteName"])] = true
	}
	for _, want := range []string{"Family", "School", "Old club", "Work"} {
		if !names[want] {
			t.Errorf("%q is not listed: %v", want, names)
		}
	}
}

func TestGoogleCalendarGoneFromTheListKeepsItsCopy(t *testing.T) {
	e := newEnv(t)
	id, cal := e.signedIn(`{"calendar":true}`)
	e.g.RemoveCalendar("mila.fake@gmail.com")
	gone := false
	for i := 0; i < 8 && !gone; i++ { // the list is read every sixth check (and every check while a calendar is gone)
		e.sync(id)
		for _, c := range e.view(id) {
			if c["id"] == cal && c["gone"] == true {
				gone = true
			}
		}
	}
	if !gone {
		t.Fatal("the calendar was never marked gone")
	}
	if n := e.objects(cal); n != 4 {
		t.Errorf("the copy holds %d events, want 4", n)
	}
	h, err := e.reg.History(id)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range h {
		found = found || strings.Contains(x.Note, "Google no longer lists")
	}
	if !found {
		t.Errorf("the history does not say the calendar left the list: %+v", h)
	}
}

func TestGoogleRefusedEventIsSetAside(t *testing.T) {
	e := newEnv(t)
	id, cal := e.signedIn(`{"calendar":true}`)
	e.g.RefuseWrites("pottery") // an event Mila was invited to: Google answers 403 forbiddenForNonOrganizer
	e.edit(cal, e.href(cal, "pottery"), "SUMMARY:Pottery", "SUMMARY:Pottery with Anna")
	e.edit(cal, e.href(cal, "birthday"), "SUMMARY:Oma's birthday", "SUMMARY:Oma's 80th birthday")
	e.sync(id)
	if got := e.g.Event("birthday")["summary"]; got != "Oma's 80th birthday" {
		t.Errorf("the change after the refused one did not reach Google: %v", got)
	}
	if got := e.g.Event("pottery")["summary"]; got != "Pottery" {
		t.Errorf("the refused change reached Google: %v", got)
	}
	h, err := e.reg.History(id)
	if err != nil {
		t.Fatal(err)
	}
	if h[0].Result == "failed" || !strings.Contains(h[0].Note, "403 forbiddenForNonOrganizer") {
		t.Errorf("history = %+v", h[0])
	}
	if got := e.text(cal, e.href(cal, "pottery")); !strings.Contains(got, "SUMMARY:Pottery with Anna") {
		t.Errorf("Harbour lost its version:\n%s", got)
	}
	// The next check does not send it again.
	writes := len(e.g.Writes())
	e.sync(id)
	if n := len(e.g.Writes()); n != writes {
		t.Errorf("the next check wrote %d more times", n-writes)
	}
}

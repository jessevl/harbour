// @file home_test.go
// @description Tests of GET /api/home: the seed's Monday for the family page (each lane's next item, the dinner, the question), the cap by the person at the screen, roles, the clock and the ETag.
package family_test

import (
	"encoding/json"
	"testing"
)

type nextJSON struct {
	Start   *string
	Summary string
	AllDay  bool
	Until   string
	With    *string
}

type homeJSON struct {
	Date, TZ, Version string
	People            []struct {
		User  string
		Where whereJSON
		Next  *nextJSON
	}
	Timeline []struct {
		Summary, Level string
		Lanes          []string
	}
	Dinner *struct {
		Dish, Cook, Verb string
	}
	Question *struct{ Kind, Text, Date, Action string }
}

func (w *world) home(who, query string) homeJSON {
	w.t.Helper()
	var out homeJSON
	if code := w.call(who, "GET", "/api/home"+query, "", &out); code != 200 {
		w.t.Fatalf("home as %s: %d", who, code)
	}
	return out
}

func (h homeJSON) next(w *world, who string) *nextJSON {
	w.t.Helper()
	for _, p := range h.People {
		if p.User == w.ids[who] {
			return p.Next
		}
	}
	w.t.Fatalf("%s is not among the people", who)
	return nil
}

// The seed's Monday, as an adult sees it at the family laptop: Jelle's Deep work, Nina's Swimming, the dinner.
func TestHomeSeedMonday(t *testing.T) {
	w := newWorld(t)
	h := w.home("jelle", "?date=2026-11-09")
	if h.Date != "2026-11-09" || h.TZ != "Europe/Amsterdam" || h.Version == "" {
		t.Errorf("head = %+v", h)
	}
	if len(h.People) != 5 {
		t.Fatalf("people = %d, want the two adults and three kids", len(h.People))
	}
	if n := h.next(w, "jelle"); n == nil || n.Summary != "Deep work" || n.Start == nil || *n.Start != "2026-11-09T09:00:00+01:00" || n.AllDay || n.With != nil {
		t.Errorf("Jelle next = %+v", n)
	}
	if n := h.next(w, "nina"); n == nil || n.Summary != "Swimming" || n.Start == nil || *n.Start != "2026-11-09T16:30:00+01:00" {
		t.Errorf("Nina next = %+v", n)
	}
	if h.Dinner == nil || h.Dinner.Dish != "Pasta pesto" || h.Dinner.Cook != w.ids["jelle"] || h.Dinner.Verb != "cooks" {
		t.Errorf("dinner = %+v", h.Dinner)
	}
	if h.Question == nil {
		t.Error("an adult at the laptop gets the question of Today")
	}
	if td := w.today("jelle", "2026-11-09"); td.Question == nil || h.Question.Kind != td.Question.Kind || h.Question.Text != td.Question.Text {
		t.Errorf("the question is Today's: home %+v, today %+v", h.Question, td.Question)
	}
}

// Nothing is shown above what the person at the screen sees in their own app, and a kid gets their own lane's items and no question.
func TestHomeIsCappedByThePersonAtTheScreen(t *testing.T) {
	w := newWorld(t)
	// Mila sees Jelle's personal calendar in full, but the family page shows an adult's at titles: the title, nothing more.
	hm := w.home("mila", "?date=2026-11-09")
	for _, e := range hm.Timeline {
		if e.Summary == "Deep work" && e.Level != "titles" {
			t.Errorf("Deep work on the family page as Mila: level %s", e.Level)
		}
	}
	// Nina sees an adult's calendar at busy at most, so the family page at her screen says Busy.
	hn := w.home("nina", "?date=2026-11-09")
	if n := hn.next(w, "jelle"); n == nil || n.Summary != "Busy" {
		t.Errorf("Jelle's next at Nina's screen = %+v, want Busy", n)
	}
	for _, e := range hn.Timeline {
		in := false
		for _, l := range e.Lanes {
			in = in || l == w.ids["nina"]
		}
		if !in || e.Summary == "Deep work" {
			t.Errorf("a kid's family page holds %+v", e)
		}
	}
	if hn.Question != nil {
		t.Errorf("a kid gets no question: %+v", hn.Question)
	}
	if n := hn.next(w, "nina"); n == nil || n.Summary != "Swimming" {
		t.Errorf("Nina's own next = %+v", n)
	}
}

func TestHomeRolesETagAndDates(t *testing.T) {
	w := newWorld(t)
	for who, want := range map[string]int{"jelle": 200, "mila": 200, "nina": 200, "": 401} {
		if code, _, _ := w.do(who, "GET", "/api/home?date=2026-11-09", ""); code != want {
			t.Errorf("home as %q: %d, want %d", who, code, want)
		}
	}
	code, _, hdr := w.do("jelle", "GET", "/api/home?date=2026-11-09", "")
	etag := hdr.Get("ETag")
	if code != 200 || etag == "" {
		t.Fatalf("etag = %q", etag)
	}
	if code, body, _ := w.do("jelle", "GET", "/api/home?date=2026-11-09", "", "If-None-Match", etag); code != 304 || len(body) != 0 {
		t.Errorf("If-None-Match: %d %q", code, body)
	}
	if code, _, _ := w.do("jelle", "GET", "/api/home?date=11-09", ""); code != 400 {
		t.Errorf("a bad date: %d", code)
	}
	// Without a date it is today; the clock stands at Monday 9 November 07:42.
	if h := w.home("jelle", ""); h.Date != "2026-11-09" {
		t.Errorf("today = %s", h.Date)
	}
	var raw map[string]json.RawMessage
	if code := w.call("jelle", "GET", "/api/home?date=2026-11-09", "", &raw); code != 200 {
		t.Fatal(code)
	}
	if _, has := raw["headline"]; has {
		t.Error("the headline is left out of the family page")
	}
}

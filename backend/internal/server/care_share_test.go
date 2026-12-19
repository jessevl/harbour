// @file care_share_test.go
// @description Care on the family page: GET /api/home gives Tim "School till 15:00" and Nina "Swimming with Mila" next to what it gave before; the family page carries no gap, ask, pick-up note, place or handoff above its level.
// Used by: go test (the care rows of the family-page viewer of the visibility matrix, with care_matrix_test.go's markers).
package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type careHome struct {
	People []struct {
		User string
		Next *struct {
			Start   *string
			Summary string
			Until   string
			With    *string
		}
		Where struct {
			Kind, Label string
			Until       *string
		}
	}
	Dinner *struct{ Dish string }
}

func (h careHome) next(w *careWorld, who string) (summary, until, with string, start *string) {
	for _, p := range h.People {
		if p.User == w.ids[who] && p.Next != nil {
			if p.Next.With != nil {
				with = *p.Next.With
			}
			return p.Next.Summary, p.Next.Until, with, p.Next.Start
		}
	}
	return "", "", "", nil
}

func (w *careWorld) home(t *testing.T, who, day string) (string, careHome) {
	t.Helper()
	code, body := w.do(who, "GET", "/api/home?date="+day, "")
	if code != http.StatusOK {
		t.Fatalf("home as %s: %d %s", who, code, body)
	}
	var h careHome
	if err := json.Unmarshal([]byte(body), &h); err != nil {
		t.Fatal(err)
	}
	return body, h
}

func TestHomeHasCareBlocksAndWith(t *testing.T) {
	w := newCareWorld(t)
	_, h := w.home(t, "jelle", "2026-11-09")
	if s, until, with, start := h.next(w, "tim"); s != "School" || until != "15:00" || with != "" || start != nil {
		t.Errorf("Tim next = %q until %q with %q start %v", s, until, with, start)
	}
	if s, _, with, start := h.next(w, "nina"); s != "Swimming" || with != w.ids["mila"] || start == nil || !strings.HasPrefix(*start, "2026-11-09T16:30") {
		t.Errorf("Nina next = %q with %q start %v", s, with, start)
	}
	if s, _, with, start := h.next(w, "jelle"); s != "Deep work" || with != "" || start == nil || !strings.HasPrefix(*start, "2026-11-09T09:00") {
		t.Errorf("Jelle next = %q with %q start %v", s, with, start)
	}
	if h.Dinner == nil || h.Dinner.Dish != "Pasta pesto" {
		t.Errorf("dinner = %+v", h.Dinner)
	}
	for _, p := range h.People {
		if p.User == w.ids["tim"] && (p.Where.Kind != "place" || p.Where.Label != "School" || p.Where.Until == nil || *p.Where.Until != "15:00") {
			t.Errorf("Tim where = %+v", p.Where)
		}
	}
}

// The family page is capped by the person at the screen: a kid's screen shows the kid's own care and nothing of the others.
func TestHomeCareIsCappedByThePersonAtTheScreen(t *testing.T) {
	w := newCareWorld(t)
	_, h := w.home(t, "nina", "2026-11-09")
	if s, _, _, _ := h.next(w, "nina"); s != "Swimming" {
		t.Errorf("Nina's own next = %q", s)
	}
	if s, _, _, _ := h.next(w, "tim"); s == "School" {
		t.Errorf("Tim's care block is on Nina's screen: %q", s)
	}
	for _, p := range h.People {
		if p.User == w.ids["tim"] && p.Where.Label == "School" {
			t.Errorf("Tim's care place is on Nina's screen: %+v", p.Where)
		}
	}
}

// The care rows of the family-page viewer, with markers: the sports day's label reaches the adults and Nina's own screen,
// never Tim's; no screen carries a pick-up note, an ask or a gap.
func TestHomeCareRowsWithMarkers(t *testing.T) {
	w := newCareWorld(t)
	w.markers(t)
	for _, who := range []string{"jelle", "mila", "nina", "tim"} {
		for _, day := range []string{"2026-11-13", "2026-11-20"} {
			body, _ := w.home(t, who, day)
			for _, leak := range []string{markNote, markAsk, markOpa, "/closure/", "Study day", "De Rozenhoek"} {
				if strings.Contains(body, leak) {
					t.Errorf("home on %s as %s carries %q", day, who, leak)
				}
			}
			has := strings.Contains(body, markLabel)
			if want := day == "2026-11-13" && who != "tim"; has != want {
				t.Errorf("home on %s as %s: the sports day's label is present %v, want %v", day, who, has, want)
			}
		}
	}
}

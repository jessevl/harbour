// @file carehome_test.go
// @description Tests of care's part of Today's `where` and the family page's `next` and `with`, over a fake care day: care blocks come first, a timed item beats a block, a leg gives `with`, and without care nothing changes.
package family_test

import (
	"testing"

	"harbour/internal/family"
)

func (w *world) careDay() *family.CareDay {
	return &family.CareDay{
		Blocks: []family.CareBlock{
			{Child: w.ids["tim"], Kind: "school", Title: "School", From: "08:30", To: "15:00"},
			{Child: w.ids["nina"], Kind: "school", Title: "School", From: "08:30", To: "15:00"},
			{Child: w.ids["nina"], Kind: "home", Title: "Home with a parent", From: "15:00", To: "18:00"},
		},
		Legs: []family.CareLeg{
			{Time: "15:00", Kind: "pick", By: w.ids["mila"], Children: []string{w.ids["tim"]}},
			{Time: "16:15", Kind: "pick", By: w.ids["mila"], Children: []string{w.ids["nina"]}},
		},
	}
}

func TestCareBlocksComeFirstInWhereAndFillNext(t *testing.T) {
	w := newWorld(t)
	w.fam.SetCare(fakeCare{day: w.careDay()})
	h := w.home("jelle", "?date=2026-11-09")
	if n := h.next(w, "tim"); n == nil || n.Summary != "School" || n.Until != "15:00" || n.Start != nil || n.AllDay || n.With == nil || *n.With != w.ids["mila"] {
		t.Errorf("Tim next = %+v", n)
	}
	// A timed item beats the block, and a leg near it says who takes the child.
	if n := h.next(w, "nina"); n == nil || n.Summary != "Swimming" || n.With == nil || *n.With != w.ids["mila"] {
		t.Errorf("Nina next = %+v", n)
	}
	if n := h.next(w, "jelle"); n == nil || n.Summary != "Deep work" || n.With != nil {
		t.Errorf("Jelle next = %+v", n)
	}
	for _, p := range h.People {
		if p.User == w.ids["tim"] && (p.Where.Kind != "place" || p.Where.Label != "School" || p.Where.Until == nil || *p.Where.Until != "15:00") {
			t.Errorf("Tim where = %+v", p.Where)
		}
	}
	td := w.today("jelle", "2026-11-09")
	for _, p := range td.People {
		if p.User == w.ids["nina"] && p.Where.Label != "School" {
			t.Errorf("care first in Today's where: %+v", p.Where)
		}
	}
}

func TestWithoutCareNextIsUnchanged(t *testing.T) {
	w := newWorld(t)
	h := w.home("jelle", "?date=2026-11-09")
	if n := h.next(w, "tim"); n != nil && n.Until != "" {
		t.Errorf("Tim next without care = %+v", n)
	}
	if n := h.next(w, "nina"); n == nil || n.With != nil {
		t.Errorf("Nina next without care = %+v", n)
	}
}

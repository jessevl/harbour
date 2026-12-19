// @file viewers_test.go
// @description Tests of the family-page viewer: their built-in levels, the rules written for them, the cap by the person at the screen, and the per-object levels under that cap.
package visibility_test

import (
	"context"
	"testing"

	"harbour/internal/calstore"
	v "harbour/internal/visibility"
)

func levelFor(t *testing.T, w *world, viewer v.Viewer, c *calstore.Collection) v.Level {
	t.Helper()
	l, err := w.svc.CollectionLevel(context.Background(), viewer, c)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestFamilyPageBuiltInLevelsAreCappedByThePersonAtTheScreen(t *testing.T) {
	w := newWorld(t)
	cases := []struct {
		name   string
		under  v.Viewer
		c      *calstore.Collection
		want   v.Level
		member string
	}{
		{"Mila: Family", v.ViewerOf(w.mila), w.family, v.Everything, ""},
		{"Mila: Jelle's personal calendar is titles", v.ViewerOf(w.mila), w.personal, v.Titles, ""},
		{"Mila: Jelle's work calendar is busy", v.ViewerOf(w.mila), w.work, v.Busy, ""},
		{"Mila: Nina's calendar is titles", v.ViewerOf(w.mila), w.kids, v.Titles, ""},
		{"Jelle: his own personal calendar is still titles on the family page", v.ViewerOf(w.jelle), w.personal, v.Titles, ""},
		{"Jelle: his own work calendar is busy", v.ViewerOf(w.jelle), w.work, v.Busy, ""},
		{"Nina: Family", v.ViewerOf(w.nina), w.family, v.Everything, ""},
		{"Nina: an adult's personal calendar is busy at most", v.ViewerOf(w.nina), w.personal, v.Busy, ""},
		{"Nina: her own calendar is titles", v.ViewerOf(w.nina), w.kids, v.Titles, ""},
		{"Tim: Nina's calendar is titles", v.ViewerOf(w.tim), w.kids, v.Titles, ""},
		{"Mila: the Family book is titles", v.ViewerOf(w.mila), w.book, v.Titles, ""},
		{"Mila: Only mine of Mila is not shown", v.ViewerOf(w.mila), w.mila_book, v.Hidden, ""},
	}
	for _, tc := range cases {
		if got := levelFor(t, w, v.FamilyPage(tc.under), tc.c); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	// The uncapped viewer (the rows of Who sees your events) shows the built-in levels themselves.
	if got := levelFor(t, w, v.Viewer{Kind: "family-page"}, w.personal); got != v.Titles {
		t.Errorf("uncapped personal = %s", got)
	}
}

// An object the person at the screen would not see, or the family page's rules hide, is not shown, whatever the other says.
func TestObjectLevelsUnderTheFamilyPage(t *testing.T) {
	w := newWorld(t)
	private := calstore.Index{Class: "PRIVATE"}
	free := calstore.Index{Transp: "TRANSPARENT"}
	plain := calstore.Index{}
	milaAtScreen := v.FamilyPage(v.ViewerOf(w.mila))
	jelleAtScreen := v.FamilyPage(v.ViewerOf(w.jelle))
	for _, tc := range []struct {
		name   string
		viewer v.Viewer
		c      *calstore.Collection
		ix     calstore.Index
		want   v.Level
	}{
		{"plain event on Jelle's calendar, Mila at the screen", milaAtScreen, w.personal, plain, v.Titles},
		{"a private event shows as busy", milaAtScreen, w.personal, private, v.Busy},
		{"a private event shows as busy even for its owner at the screen", jelleAtScreen, w.personal, private, v.Busy},
		{"leave-out hides a free event of a work calendar, even from its owner at the screen", jelleAtScreen, w.work, free, v.Hidden},
		{"a plain work event is busy", jelleAtScreen, w.work, plain, v.Busy},
	} {
		coll := levelFor(t, w, tc.viewer, tc.c)
		if got := w.svc.ObjectLevel(tc.viewer, tc.c, coll, tc.ix); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestCollectionsListedForTheFamilyPage(t *testing.T) {
	w := newWorld(t)
	views, err := w.svc.Collections(context.Background(), v.FamilyPage(v.ViewerOf(w.nina)), "calendar")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]v.Level{}
	for _, view := range views {
		seen[view.Collection.Slug+"/"+view.Collection.Owner] = view.Level
		if !view.ReadOnly {
			t.Errorf("%s: the family page never writes", view.Collection.Slug)
		}
	}
	if seen["family/"] != v.Everything || seen["personal/"+w.jelle.Id] != v.Busy {
		t.Errorf("at Nina's screen: %v", seen)
	}
}

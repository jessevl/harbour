// @file search_when_test.go
// @description Search by time: upcoming, past and all, from and to, pages with a cursor, the last instance of a past hit, and what a kid may find.
package calendar_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
)

type searchPage struct {
	Hits []struct {
		Object obj
		Next   *struct{ Start string }
		Last   *struct{ Start string }
	}
	Next string
}

func (w *world) searchFor(who, query string) searchPage {
	w.t.Helper()
	var p searchPage
	if code := w.call(who, "GET", "/api/calendar/search?"+query, "", &p); code != 200 {
		w.t.Fatalf("search %s: %d", query, code)
	}
	return p
}

func (w *world) addEvent(who, summary, day, rrule string) {
	w.t.Helper()
	extra := ""
	if rrule != "" {
		extra = `, "rrule": "` + rrule + `"`
	}
	body := `{"collection": "` + w.collection("", "family").ID + `", "event": {"summary": "` + summary + `", "start": {"dateTime": "` + day + `T10:00:00"}, "end": {"dateTime": "` + day + `T11:00:00"}` + extra + `}}`
	if code := w.call(who, "POST", "/api/calendar/events", body, nil); code != 201 {
		w.t.Fatalf("create %s: %d", summary, code)
	}
}

func TestSearchWhenSplitsThePastFromWhatIsToCome(t *testing.T) {
	w := newWorld(t) // Monday 9 November 2026
	w.addEvent("jelle", "Zumba last month", "2026-10-05", "")
	w.addEvent("jelle", "Zumba soon", "2026-11-20", "")
	w.addEvent("jelle", "Zumba weekly", "2026-10-07", "FREQ=WEEKLY")
	q := "q=zumba&"

	up := w.searchFor("jelle", q+"when=upcoming")
	if len(up.Hits) != 2 || up.Hits[0].Next == nil || !strings.HasPrefix(up.Hits[0].Next.Start, "2026-11-11") || !strings.HasPrefix(up.Hits[1].Next.Start, "2026-11-20") {
		t.Errorf("upcoming is soonest first, and the old one is not in it: %+v", up.Hits)
	}
	past := w.searchFor("jelle", q+"when=past")
	if len(past.Hits) != 2 || past.Hits[0].Last == nil || !strings.HasPrefix(past.Hits[0].Last.Start, "2026-11-04") || !strings.HasPrefix(past.Hits[1].Last.Start, "2026-10-05") {
		t.Errorf("past is latest first, with each one's last instance: %+v", past.Hits)
	}
	if past.Hits[0].Next != nil {
		t.Errorf("a past hit carries no next: %+v", past.Hits[0])
	}
	all := w.searchFor("jelle", q+"when=all")
	if len(all.Hits) != 3 {
		t.Errorf("all finds the three: %d", len(all.Hits))
	}
	if d := w.searchFor("jelle", q); len(d.Hits) != 3 {
		t.Errorf("the default is all: %d", len(d.Hits))
	}
	// from and to are days; to is the day after the last.
	one := w.searchFor("jelle", q+"when=upcoming&from=2026-11-19&to=2026-11-21")
	if len(one.Hits) != 1 || !strings.HasPrefix(one.Hits[0].Object.Master["summary"].(string), "Zumba soon") {
		t.Errorf("a window of two days holds Zumba soon only: %+v", one.Hits)
	}
	if code := w.call("jelle", "GET", "/api/calendar/search?q=zumba&when=sometime", "", nil); code != 400 {
		t.Errorf("a bad when: %d", code)
	}
	if code := w.call("jelle", "GET", "/api/calendar/search?q=zumba&cursor=x", "", nil); code != 400 {
		t.Errorf("a bad cursor: %d", code)
	}
	if code := w.call("jelle", "GET", "/api/calendar/search?q=zumba&from=2026-11-21&to=2026-11-19", "", nil); code != 400 {
		t.Errorf("to before from: %d", code)
	}
}

func TestSearchPagesWithACursor(t *testing.T) {
	w := newWorld(t)
	for i := 1; i <= 5; i++ {
		w.addEvent("jelle", "Quiz night "+strconv.Itoa(i), "2026-11-"+strconv.Itoa(10+i), "")
	}
	var seen []string
	cursor := ""
	pages := 0
	for {
		p := w.searchFor("jelle", "q=quiz&when=upcoming&limit=2&cursor="+url.QueryEscape(cursor))
		pages++
		for _, h := range p.Hits {
			seen = append(seen, h.Object.Master["summary"].(string))
		}
		if p.Next == "" {
			break
		}
		cursor = p.Next
		if pages > 5 {
			t.Fatal("the cursor never ends")
		}
	}
	if pages != 3 || strings.Join(seen, "|") != "Quiz night 1|Quiz night 2|Quiz night 3|Quiz night 4|Quiz night 5" {
		t.Errorf("pages = %d, seen = %v", pages, seen)
	}
	if p := w.searchFor("jelle", "q=quiz&when=upcoming&limit=2&cursor=99"); len(p.Hits) != 0 || p.Next != "" {
		t.Errorf("past the end: %+v", p)
	}
}

func TestSearchWhenKeepsTheVisibilityMatrix(t *testing.T) {
	w := newWorld(t)
	// Jelle's Deep work is busy to a kid: its title is no business of theirs, whatever the time asked.
	for _, when := range []string{"upcoming", "past", "all"} {
		if p := w.searchFor("nina", "q="+url.QueryEscape("Deep work")+"&when="+when); len(p.Hits) != 0 {
			t.Errorf("a kid finds Jelle's busy event by its title (%s): %d", when, len(p.Hits))
		}
	}
	if p := w.searchFor("jelle", "q="+url.QueryEscape("Deep work")+"&when=upcoming"); len(p.Hits) == 0 {
		t.Error("Jelle finds his own Deep work")
	}
}

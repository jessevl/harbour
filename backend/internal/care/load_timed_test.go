// @file load_timed_test.go
// @description The term calendar read by the care loader counts the whole days a timed event covers, in the household's zone, as term time does: a holiday published midnight to midnight closes its days, an evening closes none.
package care_test

import (
	"context"
	"fmt"
	"testing"

	"harbour/internal/calstore"
)

func TestTimedMidnightToMidnightEventsCloseTheirWholeDays(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	store := calstore.New(w.srv.App)
	fam, err := store.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	ics := func(uid, summary, start, end string) []byte {
		return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261001T000000Z\r\nSUMMARY:" + summary +
			"\r\nDTSTART;TZID=Europe/Amsterdam:" + start + "\r\nDTEND;TZID=Europe/Amsterdam:" + end + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	}
	// Autumn break 19 to 23 October as midnight to midnight; a parents' evening on the 27th covers no whole day.
	for i, e := range [][]byte{
		ics("break-1", "Autumn break", "20261019T000000", "20261024T000000"),
		ics("evening-1", "Parents evening", "20261027T190000", "20261027T210000"),
	} {
		if _, err := store.Put(ctx, fam.ID, fmt.Sprintf("e%d.ics", i), e, calstore.PutOptions{Via: "api"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.srv.App.DB().NewQuery(`UPDATE household SET settings = json_set(settings, '$.termCalendar', {:c})`).Bind(map[string]any{"c": fam.ID}).Execute(); err != nil {
		t.Fatal(err)
	}
	var closed []closedDay
	w.expect(200, "jelle", "GET", "/api/care/places/"+w.place("De Rozenhoek")+"/closed?from=2026-10-01&to=2026-10-31", "", &closed)
	var term []string
	for _, c := range closed {
		if c.Source == "term" {
			term = append(term, c.From+" "+c.To+" "+c.Label)
		}
	}
	if len(term) != 1 || term[0] != "2026-10-19 2026-10-23 Autumn break" {
		t.Errorf("term closed days = %v", term)
	}
}

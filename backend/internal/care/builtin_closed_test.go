// @file builtin_closed_test.go
// @description The household's term calendar set to a built-in school holidays list: a place closed with the term calendar gets the shipped holidays with their names as closed days.
package care_test

import "testing"

func TestTermCalendarAsBuiltinSchoolHolidaysClosesPlaces(t *testing.T) {
	w := newWorld(t)
	if _, err := w.srv.App.DB().NewQuery(`UPDATE household SET settings = json_set(settings, '$.termCalendar', 'builtin:school-nl-midden')`).Execute(); err != nil {
		t.Fatal(err)
	}
	var closed []closedDay
	// Midden's autumn holiday is 17 to 25 October 2026, its spring holiday 20 to 28 February 2027.
	w.expect(200, "jelle", "GET", "/api/care/places/"+w.place("De Rozenhoek")+"/closed?from=2026-10-01&to=2027-03-31", "", &closed)
	var term []string
	for _, c := range closed {
		if c.Source == "term" {
			term = append(term, c.From+" "+c.To+" "+c.Label)
		}
	}
	want := []string{"2026-10-17 2026-10-25 Herfstvakantie", "2026-12-19 2027-01-03 Kerstvakantie", "2027-02-20 2027-02-28 Voorjaarsvakantie"}
	if len(term) != len(want) {
		t.Fatalf("term closed days = %v", term)
	}
	for i := range want {
		if term[i] != want[i] {
			t.Errorf("term closed day %d = %q, want %q", i, term[i], want[i])
		}
	}
}

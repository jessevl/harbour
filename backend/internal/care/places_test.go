// @file places_test.go
// @description Handler tests of places, their closed days and closures: the list for adults and kids, create, change and delete with their errors, where the closed days come from, and a study-day closure opening the seed's gap.
package care_test

import (
	"testing"
)

type placeJSON struct {
	ID, Name, Kind, PickupNote, Mail string
	Closed                           struct {
		TermCalendar bool
		Like         string
		Days         []struct{ From, To, Label string }
	}
	NextClosed *struct{ From, To, Label string }
	ExtraDays  *struct{ From, To, Price string }
}

func TestPlacesList(t *testing.T) {
	w := newWorld(t)
	var places []placeJSON
	w.expect(200, "jelle", "GET", "/api/care/places", "", &places)
	if len(places) != 4 || places[0].Name != "De Rozenhoek" || places[0].PickupNote != "the side gate" || !places[0].Closed.TermCalendar {
		t.Fatalf("places = %+v", places)
	}
	if places[0].NextClosed == nil || places[0].NextClosed.From != "2026-12-19" {
		t.Errorf("De Rozenhoek's next closed = %+v", places[0].NextClosed)
	}
	if places[1].Closed.Like != places[0].ID {
		t.Errorf("the pre-school is not 'like' De Rozenhoek: %+v", places[1].Closed)
	}
	if places[2].ExtraDays == nil || places[2].ExtraDays.Price != "€84 a day" {
		t.Errorf("De Berkhof extra days = %+v", places[2].ExtraDays)
	}

	var kids []map[string]any
	w.expect(200, "nina", "GET", "/api/care/places", "", &kids)
	if len(kids) != 4 {
		t.Fatalf("a kid sees %d places", len(kids))
	}
	for _, k := range kids {
		if len(k) != 5 || k["pickupNote"] == nil || k["mail"] != nil || k["hours"] != nil {
			t.Errorf("a kid's place = %v", k)
		}
	}
	w.expect(401, "", "GET", "/api/care/places", "", nil)
}

func TestPlaceCreatePatchDelete(t *testing.T) {
	w := newWorld(t)
	var p placeJSON
	w.expect(201, "mila", "POST", "/api/care/places", `{"name":"Het Speelhoek 2","kind":"bso","hours":[{"weekdays":[1,2],"from":"15:00","to":"18:00"}],"pickupNote":"ring the bell","closed":{"days":[{"from":"2026-12-24","to":"2026-12-25","label":"Christmas"}]}}`, &p)
	if p.ID == "" || p.Closed.Days[0].Label != "Christmas" {
		t.Fatalf("created = %+v", p)
	}
	w.expect(200, "mila", "PATCH", "/api/care/places/"+p.ID, `{"pickupNote":"the red door","mail":"hallo@speelhoek.example"}`, &p)
	if p.PickupNote != "the red door" || p.Mail != "hallo@speelhoek.example" || p.Name != "Het Speelhoek 2" {
		t.Errorf("patched = %+v", p)
	}

	bad := map[string]string{
		`{"name":"","kind":"bso"}`:   "name",
		`{"name":"X","kind":"home"}`: "kind",
		`{"name":"X","kind":"bso","hours":[{"weekdays":[1],"from":"18:00","to":"15:00"}]}`:      "hours",
		`{"name":"X","kind":"bso","children":["nobody"]}`:                                       "children",
		`{"name":"X","kind":"bso","closed":{"days":[{"from":"2026-12-25","to":"2026-12-24"}]}}`: "closed.days",
		`{"name":"X","kind":"bso","extraDays":{"from":"09:00","to":"08:00","price":"x"}}`:       "extraDays",
		`{"name":"X","kind":"bso","site":"nowhere"}`:                                            "site",
	}
	for body, field := range bad {
		var e struct {
			Data struct{ Fields map[string]string }
		}
		w.expect(400, "jelle", "POST", "/api/care/places", body, &e)
		if e.Data.Fields[field] == "" {
			t.Errorf("%s: no error for %s: %+v", body, field, e.Data)
		}
	}
	var e struct {
		Data struct{ Fields map[string]string }
	}
	w.expect(400, "jelle", "PATCH", "/api/care/places/"+p.ID, `{"closed":{"like":"`+p.ID+`"}}`, &e)
	if e.Data.Fields["closed.like"] == "" {
		t.Errorf("a place like itself: %+v", e.Data)
	}
	w.expect(404, "jelle", "PATCH", "/api/care/places/unknownid0000000", `{}`, nil)

	// Rules keep their place.
	w.expect(409, "jelle", "DELETE", "/api/care/places/"+w.place("De Berkhof"), "", nil)
	w.expect(204, "jelle", "DELETE", "/api/care/places/"+p.ID, "", nil)
	w.expect(404, "jelle", "DELETE", "/api/care/places/"+p.ID, "", nil)

	w.expect(403, "nina", "POST", "/api/care/places", `{"name":"X","kind":"bso"}`, nil)
	w.expect(403, "nina", "DELETE", "/api/care/places/"+p.ID, "", nil)
	w.expect(401, "", "POST", "/api/care/places", `{}`, nil)
}

type closedDay struct{ From, To, Label, Source, Closure string }

func TestPlaceClosedDaysSayWhereTheyComeFrom(t *testing.T) {
	w := newWorld(t)
	reg, pre, berkhof := w.place("De Rozenhoek"), w.place("Pre-school group"), w.place("De Berkhof")
	var closed []closedDay
	w.expect(200, "jelle", "GET", "/api/care/places/"+reg+"/closed?from=2026-10-01&to=2027-01-31", "", &closed)
	if len(closed) != 2 || closed[0].Label != "Autumn break" || closed[0].Source != "term" || closed[1].Label != "Christmas break" {
		t.Errorf("De Rozenhoek closed = %+v", closed)
	}
	w.expect(200, "jelle", "GET", "/api/care/places/"+pre+"/closed?from=2026-10-01&to=2026-12-31", "", &closed)
	if len(closed) != 2 || closed[0].Source != "like" {
		t.Errorf("the pre-school closed = %+v", closed)
	}
	w.expect(200, "jelle", "GET", "/api/care/places/"+berkhof+"/closed?from=2026-12-01&to=2027-01-31", "", &closed)
	if len(closed) != 1 || closed[0].Source != "calendar" || closed[0].Label != "Christmas" {
		t.Errorf("De Berkhof closed = %+v", closed)
	}

	var c struct{ ID string }
	w.expect(201, "jelle", "POST", "/api/care/closures", `{"place":"`+reg+`","from":"2026-11-20","to":"2026-11-20","label":"Study day","allGroups":true,"source":{"message":"<20261109.075800.2201@rozenhoek.example>","finding":"f1"}}`, &c)
	w.expect(200, "jelle", "GET", "/api/care/places/"+reg+"/closed?from=2026-11-01&to=2026-11-30", "", &closed)
	if len(closed) != 1 || closed[0].Source != "closure" || closed[0].Closure != c.ID {
		t.Errorf("closed with a closure = %+v", closed)
	}
	// The pre-school group, like De Rozenhoek, is closed by its study day too.
	w.expect(200, "jelle", "GET", "/api/care/places/"+pre+"/closed?from=2026-11-01&to=2026-11-30", "", &closed)
	if len(closed) != 1 || closed[0].Source != "like" || closed[0].Label != "Study day" || closed[0].From != "2026-11-20" {
		t.Errorf("the pre-school's closed days with its like place's closure = %+v", closed)
	}
	w.expect(404, "jelle", "GET", "/api/care/places/unknownid0000000/closed", "", nil)
	w.expect(400, "jelle", "GET", "/api/care/places/"+reg+"/closed?from=soon", "", nil)
}

func TestClosureIsCreatedAndRemoved(t *testing.T) {
	w := newWorld(t)
	reg := w.place("De Rozenhoek")
	var c struct{ ID string }
	w.expect(201, "jelle", "POST", "/api/care/closures", `{"place":"`+reg+`","from":"2026-11-20","label":"Study day","allGroups":true}`, &c)
	// The closure takes the study day out of the week.
	var day struct {
		Blocks []struct{ Child, Kind string }
	}
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-11-20", "", &day)
	for _, b := range day.Blocks {
		if b.Kind == "school" {
			t.Errorf("school on the study day: %+v", b)
		}
	}

	// Errors, then removing the closure.
	for _, body := range []string{`{"place":"nowhere","from":"2026-11-20"}`, `{"place":"` + reg + `","from":"soon"}`, `{"place":"` + reg + `","from":"2026-11-20","to":"2026-11-19"}`,
		`{"place":"` + reg + `","from":"2026-11-20","times":{"from":"15:00","to":"12:00"}}`} {
		w.expect(400, "jelle", "POST", "/api/care/closures", body, nil)
	}
	w.expect(403, "nina", "POST", "/api/care/closures", `{}`, nil)
	w.expect(204, "jelle", "DELETE", "/api/care/closures/"+c.ID, "", nil)
	w.expect(404, "jelle", "DELETE", "/api/care/closures/"+c.ID, "", nil)
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-11-20", "", &day)
	school := 0
	for _, b := range day.Blocks {
		if b.Kind == "school" {
			school++
		}
	}
	if school == 0 {
		t.Errorf("school is back after the closure goes: %+v", day.Blocks)
	}
}

// @file car_test.go
// @description "Needs the car" and the colour rule of a block: create, PATCH and the range carry the flag; one person gives their colour, several give gray, nobody gives the calendar's.
package calendar_test

import (
	"strings"
	"testing"
)

type carInstance struct {
	Summary, Hue string
	Car          bool
	For          []string
}

func TestCarFlagCreatePatchAndHue(t *testing.T) {
	w := newWorld(t)
	family := w.collection("", "family").ID
	mk := func(summary, forJSON string, car bool) (obj, []carInstance) {
		c := ""
		if car {
			c = `, "car": true`
		}
		body := `{"collection": "` + family + `", "event": {"summary": "` + summary + `", "start": {"dateTime": "2026-11-21T12:00:00"}, "for": ` + forJSON + c + `}}`
		var out struct {
			Object    obj
			Instances []carInstance
		}
		if code := w.call("mila", "POST", "/api/calendar/events", body, &out); code != 201 {
			t.Fatalf("create %s: %d", summary, code)
		}
		return out.Object, out.Instances
	}
	one, oneI := mk("Solo", `["`+w.ids["tim"]+`"]`, true)
	if !oneI[0].Car || one.Master["car"] != true {
		t.Errorf("car not carried: %v %+v", one.Master, oneI)
	}
	if !strings.Contains(w.storedText(one.ID), "X-HARBOUR-CAR:TRUE") {
		t.Error("the stored text lacks X-HARBOUR-CAR")
	}
	_, oneNo := mk("Plain", `["`+w.ids["tim"]+`"]`, false)
	if oneNo[0].Car {
		t.Error("car set on an event that did not ask for it")
	}
	if oneI[0].Hue != oneNo[0].Hue || oneI[0].Hue == "gray" || oneI[0].Hue == "" {
		t.Errorf("one person hue = %q / %q, want that person's colour", oneI[0].Hue, oneNo[0].Hue)
	}
	_, two := mk("Pair", `["`+w.ids["tim"]+`","`+w.ids["jelle"]+`"]`, false)
	if two[0].Hue != "gray" {
		t.Errorf("two people hue = %q, want gray", two[0].Hue)
	}
	_, none := mk("Nobody", `[]`, false)
	if none[0].Hue != "gray" {
		t.Errorf("nobody on Family hue = %q, want gray", none[0].Hue)
	}
	jp := w.collection("jelle", "personal").ID
	var own struct{ Instances []carInstance }
	body := `{"collection": "` + jp + `", "event": {"summary": "Mine", "start": {"dateTime": "2026-11-21T12:00:00"}}}`
	if code := w.call("jelle", "POST", "/api/calendar/events", body, &own); code != 201 || own.Instances[0].Hue != w.collection("jelle", "personal").Hue {
		t.Errorf("nobody on a personal calendar: %d %+v", code, own.Instances)
	}

	// PATCH sets and clears the flag, with the per-property from/to.
	var a patchAnswer
	if code := w.call("mila", "PATCH", "/api/calendar/events/"+one.ID, `{"changes": {"car": {"from": true, "to": false}}}`, &a); code != 200 || len(a.Conflicts) != 0 {
		t.Fatalf("clear: %d %v", code, a.Conflicts)
	}
	if strings.Contains(w.storedText(one.ID), "X-HARBOUR-CAR") || a.Object.Master["car"] == true {
		t.Error("the flag was not cleared")
	}
	if code := w.call("mila", "PATCH", "/api/calendar/events/"+one.ID, `{"changes": {"car": {"from": false, "to": true}}}`, &a); code != 200 || a.Object.Master["car"] != true {
		t.Fatalf("set: %d %v", code, a.Object.Master)
	}
	if code := w.call("mila", "PATCH", "/api/calendar/events/"+one.ID, `{"changes": {"car": {"from": false, "to": false}}}`, &a); code != 200 || len(a.Conflicts) != 1 {
		t.Errorf("stale from: %d conflicts %v, want one", code, a.Conflicts)
	}

	// The range shows the flag on the seeded Gym and the family lunch.
	var r struct{ Instances []carInstance }
	if code := w.call("jelle", "GET", "/api/calendar/range?from=2026-11-09&to=2026-11-16", "", &r); code != 200 {
		t.Fatal(code)
	}
	cars := map[string]bool{}
	for _, in := range r.Instances {
		if in.Car {
			cars[in.Summary] = true
		}
	}
	if !cars["Gym"] || !cars["Lunch at Oma and Opa’s"] || len(cars) != 2 {
		t.Errorf("cars in the seed week = %v", cars)
	}
}

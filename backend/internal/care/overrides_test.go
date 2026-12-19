// @file overrides_test.go
// @description Handler tests of overrides and Swap this day: a sports day that ends early, the clash refusal, removing an override, a swap that moves Pip's daycare Monday to a Tuesday (and back when the swap is deleted), and the swap's refusals.
package care_test

import (
	"testing"
)

type overrideView struct {
	ID, Date, Child, Reason, Pair string
}

func TestOverridesChangeOneDay(t *testing.T) {
	w := newWorld(t)
	tim, school := w.ids["tim"], w.place("De Rozenhoek")
	body := jsonBody(t, obj{
		"date": "2026-11-20", "child": tim, "reason": "event", "replaces": []string{w.rule("tim", 5, "school")},
		"block": obj{"kind": "school", "place": school, "from": "08:30", "to": "11:00", "label": "Sports day", "drop": obj{"time": "08:30", "by": w.ids["jelle"]}},
	})
	var o overrideView
	w.expect(201, "mila", "POST", "/api/care/overrides", body, &o)
	if o.ID == "" || o.Reason != "event" {
		t.Fatalf("override = %+v", o)
	}
	var day struct {
		Blocks []struct{ Child, Kind, To, Label string }
	}
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-11-20", "", &day)
	found := false
	for _, b := range day.Blocks {
		if b.Child == tim && b.Kind == "school" {
			found = b.To == "11:00" && b.Label == "Sports day"
		}
	}
	if !found {
		t.Errorf("the sports day is not on Friday: %+v", day.Blocks)
	}

	// An extra block that overlaps one the child keeps is refused; allowClash overrides.
	clash := jsonBody(t, obj{"date": "2026-11-20", "child": tim, "reason": "extra", "block": obj{"kind": "helper-ours", "people": []string{w.ids["oma"]}, "from": "10:00", "to": "12:00"}})
	var e struct {
		Data struct{ Clashes []struct{ Date string } }
	}
	w.expect(409, "jelle", "POST", "/api/care/overrides", clash, &e)
	if len(e.Data.Clashes) == 0 {
		t.Errorf("no clashes in %+v", e)
	}
	w.expect(201, "jelle", "POST", "/api/care/overrides", jsonBody(t, obj{"date": "2026-11-20", "child": tim, "reason": "extra", "allowClash": true, "block": obj{"kind": "helper-ours", "people": []string{w.ids["oma"]}, "from": "10:00", "to": "12:00"}}), nil)

	for name, bad := range map[string]obj{
		"reason":   {"date": "2026-11-20", "child": tim, "reason": "swap", "block": obj{}},
		"date":     {"date": "friday", "child": tim, "reason": "extra", "block": obj{}},
		"child":    {"date": "2026-11-20", "child": "nobody", "reason": "extra", "block": obj{"kind": "home", "people": []string{w.ids["jelle"]}, "from": "08:00", "to": "09:00"}},
		"block":    {"date": "2026-11-20", "child": tim, "reason": "extra"},
		"block.to": {"date": "2026-11-20", "child": tim, "reason": "extra", "block": obj{"kind": "home", "people": []string{w.ids["jelle"]}, "from": "09:00", "to": "08:00"}},
	} {
		var fe struct {
			Data struct{ Fields map[string]string }
		}
		w.expect(400, "jelle", "POST", "/api/care/overrides", jsonBody(t, bad), &fe)
		if len(fe.Data.Fields) == 0 {
			t.Errorf("%s: no field error", name)
		}
	}
	w.expect(403, "nina", "POST", "/api/care/overrides", clash, nil)
	w.expect(401, "", "POST", "/api/care/overrides", clash, nil)

	w.expect(204, "jelle", "DELETE", "/api/care/overrides/"+o.ID, "", nil)
	w.expect(404, "jelle", "DELETE", "/api/care/overrides/"+o.ID, "", nil)
	w.expect(403, "nina", "DELETE", "/api/care/overrides/"+o.ID, "", nil)
}

// daycareDays lists the dates of Pip's daycare blocks in a week.
func daycareDays(wk weekJSON, child string) []string {
	var out []string
	for _, d := range wk.Days {
		for _, b := range d.Blocks {
			if b.Child == child && b.Kind == "day" {
				out = append(out, d.Date)
			}
		}
	}
	return out
}

func TestSwapMovesTheDay(t *testing.T) {
	w := newWorld(t)
	pip := w.ids["pip"]
	swap := jsonBody(t, obj{
		"child": pip, "rule": w.rule("pip", 1, "day"), "from": "2026-11-16", "to": "2026-11-17",
		"replaces": []string{w.rule("pip", 2, "pre"), w.rule("pip", 2, "helper-ours")},
	})
	var made struct {
		Overrides []overrideView
	}
	w.expect(201, "jelle", "POST", "/api/care/swap", swap, &made)
	if len(made.Overrides) != 2 || made.Overrides[0].Reason != "swap" || made.Overrides[0].Pair != made.Overrides[1].ID || made.Overrides[1].Pair != made.Overrides[0].ID {
		t.Fatalf("overrides = %+v", made.Overrides)
	}
	var wk weekJSON
	w.expect(200, "jelle", "GET", "/api/care/week?from=2026-11-16", "", &wk)
	days := daycareDays(wk, pip)
	if len(days) != 2 || days[0] != "2026-11-17" || days[1] != "2026-11-18" {
		t.Errorf("Pip's daycare days = %v, want Tuesday and Wednesday", days)
	}

	// Deleting one of the pair takes the other with it, and Monday's daycare comes back.
	w.expect(204, "jelle", "DELETE", "/api/care/overrides/"+made.Overrides[0].ID, "", nil)
	if n, _ := w.srv.App.CountRecords("care_overrides"); n != 1 { // the seed's sports day
		t.Errorf("%d overrides after deleting the pair", n)
	}
	w.expect(200, "jelle", "GET", "/api/care/week?from=2026-11-16", "", &wk)
	if days = daycareDays(wk, pip); len(days) != 2 || days[0] != "2026-11-16" || days[1] != "2026-11-18" {
		t.Errorf("Pip's daycare days after undoing = %v, want Monday and Wednesday", days)
	}
}

func TestSwapRefusals(t *testing.T) {
	w := newWorld(t)
	pip, day := w.ids["pip"], w.rule("pip", 1, "day")
	var e struct {
		Data struct{ Clashes []struct{ Date string } }
	}
	// Wednesday already has daycare and the swap replaces nothing there.
	w.expect(409, "jelle", "POST", "/api/care/swap", jsonBody(t, obj{"child": pip, "rule": day, "from": "2026-11-16", "to": "2026-11-18"}), &e)
	if len(e.Data.Clashes) == 0 {
		t.Errorf("no clashes: %+v", e)
	}
	for name, bad := range map[string]obj{
		"same day":    {"child": pip, "rule": day, "from": "2026-11-16", "to": "2026-11-16"},
		"weekend":     {"child": pip, "rule": day, "from": "2026-11-16", "to": "2026-11-21"},
		"rule not on": {"child": pip, "rule": day, "from": "2026-11-17", "to": "2026-11-24"},
		"bad date":    {"child": pip, "rule": day, "from": "monday", "to": "2026-11-24"},
	} {
		w.expect(400, "jelle", "POST", "/api/care/swap", jsonBody(t, bad), nil)
		_ = name
	}
	w.expect(403, "nina", "POST", "/api/care/swap", `{}`, nil)
	w.expect(401, "", "POST", "/api/care/swap", `{}`, nil)
}

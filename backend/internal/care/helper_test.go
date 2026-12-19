// @file helper_test.go
// @description Handler tests of away days (a contact's, an adult's).
package care_test

import (
	"testing"
)

func TestAwayDays(t *testing.T) {
	w := newWorld(t)
	var made struct{ ID string }
	w.expect(201, "jelle", "POST", "/api/care/away", jsonBody(t, obj{"helpers": []string{w.ids["oma"], w.ids["opa"]}, "from": "2026-12-14", "to": "2026-12-18"}), &made)
	if made.ID == "" {
		t.Fatalf("away = %+v", made)
	}
	w.expect(204, "mila", "DELETE", "/api/care/away/"+made.ID, "", nil)
	w.expect(404, "mila", "DELETE", "/api/care/away/"+made.ID, "", nil)

	w.expect(400, "jelle", "POST", "/api/care/away", jsonBody(t, obj{"helpers": []string{w.ids["oma"]}, "from": "2026-12-18", "to": "2026-12-14"}), nil)
	// Kids have no away days; the same person twice is refused.
	w.expect(400, "jelle", "POST", "/api/care/away", jsonBody(t, obj{"people": []string{w.ids["nina"]}, "from": "2026-12-14", "to": "2026-12-18"}), nil)
	w.expect(400, "jelle", "POST", "/api/care/away", jsonBody(t, obj{"people": []string{w.ids["mila"], w.ids["mila"]}, "from": "2026-12-14", "to": "2026-12-18"}), nil)
	w.expect(400, "jelle", "POST", "/api/care/away", jsonBody(t, obj{"helpers": []string{}, "from": "2026-12-14", "to": "2026-12-18"}), nil)
	w.expect(403, "nina", "POST", "/api/care/away", `{}`, nil)
	w.expect(401, "", "POST", "/api/care/away", `{}`, nil)
}

func TestAdultAwayDays(t *testing.T) {
	w := newWorld(t)
	// Mila is away on Tuesday 17 November; Jelle marks it (an adult may mark any adult or contact).
	var made struct {
		ID     string
		People []string
	}
	w.expect(201, "jelle", "POST", "/api/care/away", jsonBody(t, obj{"people": []string{w.ids["mila"]}, "from": "2026-11-17", "to": "2026-11-17"}), &made)
	if made.ID == "" || len(made.People) != 1 || made.People[0] != w.ids["mila"] {
		t.Fatalf("away = %+v", made)
	}
	// The plan lists it on the Away card; the helper card's next stretch stays the helpers' own.
	var plan struct {
		NextAway *struct{ Helpers []string }
		Away     []struct {
			ID       string
			People   []string
			From, To string
		}
	}
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2026-11-09", "", &plan)
	found := false
	for _, a := range plan.Away {
		if a.ID == made.ID && a.From == "2026-11-17" && len(a.People) == 1 && a.People[0] == w.ids["mila"] {
			found = true
		}
	}
	if !found {
		t.Errorf("plan away = %+v", plan.Away)
	}
	if plan.NextAway == nil || len(plan.NextAway.Helpers) == 0 || plan.NextAway.Helpers[0] == w.ids["mila"] {
		t.Errorf("next away = %+v", plan.NextAway)
	}
	// The week says Mila is away that day, to adults and to a kid, not to a helper.
	var week struct {
		Away []struct {
			Date   string
			People []string
		}
	}
	for _, who := range []string{"jelle", "nina"} {
		w.expect(200, who, "GET", "/api/care/week?from=2026-11-16", "", &week)
		if len(week.Away) != 1 || week.Away[0].Date != "2026-11-17" || len(week.Away[0].People) != 1 || week.Away[0].People[0] != w.ids["mila"] {
			t.Errorf("%s: week away = %+v", who, week.Away)
		}
	}
	w.expect(204, "mila", "DELETE", "/api/care/away/"+made.ID, "", nil)
	w.expect(200, "jelle", "GET", "/api/care/week?from=2026-11-16", "", &week)
	if len(week.Away) != 0 {
		t.Errorf("week away after removing = %+v", week.Away)
	}
}

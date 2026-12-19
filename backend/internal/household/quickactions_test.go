// @file quickactions_test.go
// @description Tests a person's quick actions on the household endpoints: unset they are left out (the app's defaults), a person sets and clears their own, nobody (not even an admin) sets another's, only the person sees theirs, the rules (known ids, at most four on hover and each once, one action or none per swipe).
package household_test

import (
	"net/http"
	"testing"
)

func TestQuickActionsArePersonal(t *testing.T) {
	f := newFixture(t)
	mine := "/api/household/people/" + f.adult.Id

	t.Run("unset, the person's entry has none: the app shows its defaults", func(t *testing.T) {
		for _, p := range decode(t, f.do("GET", "/api/household", "adult", ""))["people"].([]any) {
			if _, ok := p.(map[string]any)["quickActions"]; ok {
				t.Errorf("quick actions before any choice: %v", p)
			}
		}
	})

	t.Run("a person sets their own, and reads them back", func(t *testing.T) {
		rec := f.do("PATCH", mine, "adult", `{"quickActions":{"hover":["star","archive"],"swipeRight":"delete","swipeLeft":null}}`)
		wantStatus(t, rec, http.StatusOK)
		q, ok := decode(t, rec)["quickActions"].(map[string]any)
		if !ok {
			t.Fatalf("the answer has no quick actions: %s", rec.Body)
		}
		if hover := q["hover"].([]any); len(hover) != 2 || hover[0] != "star" || hover[1] != "archive" || q["swipeRight"] != "delete" || q["swipeLeft"] != nil {
			t.Errorf("quick actions = %v", q)
		}
	})

	t.Run("only the person sees theirs", func(t *testing.T) {
		for _, who := range []string{"adult", "admin"} {
			for _, p := range decode(t, f.do("GET", "/api/household", who, ""))["people"].([]any) {
				person := p.(map[string]any)
				_, has := person["quickActions"]
				if want := who == "adult" && person["id"] == f.adult.Id; has != want {
					t.Errorf("%s sees quick actions of %v: %v, want %v", who, person["name"], has, want)
				}
			}
		}
	})

	t.Run("nobody sets another person's, not even an admin", func(t *testing.T) {
		wantStatus(t, f.do("PATCH", mine, "admin", `{"quickActions":{"hover":[]}}`), http.StatusForbidden)
		wantStatus(t, f.do("PATCH", "/api/household/people/"+f.admin.Id, "adult", `{"quickActions":null}`), http.StatusForbidden)
	})

	t.Run("the rules", func(t *testing.T) {
		for _, body := range []string{
			`{"quickActions":{"hover":["archive","read","snooze","delete","star"]}}`,
			`{"quickActions":{"hover":["archive","archive"]}}`,
			`{"quickActions":{"hover":["launch"]}}`,
			`{"quickActions":{"swipeLeft":"launch"}}`,
			`{"quickActions":{"swipeLeft":["archive","read"]}}`,
			`{"quickActions":{"hover":[],"extra":1}}`,
			`{"quickActions":"archive"}`,
		} {
			wantStatus(t, f.do("PATCH", mine, "adult", body), http.StatusBadRequest)
		}
		// Nothing of a refused change was kept.
		q := decode(t, f.do("PATCH", mine, "adult", `{"name":"Mila"}`))["quickActions"].(map[string]any)
		if hover := q["hover"].([]any); len(hover) != 2 {
			t.Errorf("a refused change was applied: %v", q)
		}
		// An empty tray and no swipes are a choice too.
		rec := f.do("PATCH", mine, "adult", `{"quickActions":{"hover":[],"swipeRight":null,"swipeLeft":null}}`)
		wantStatus(t, rec, http.StatusOK)
		if q := decode(t, rec)["quickActions"].(map[string]any); len(q["hover"].([]any)) != 0 || q["swipeRight"] != nil {
			t.Errorf("quick actions = %v", q)
		}
	})

	t.Run("null clears the choice, back to the defaults", func(t *testing.T) {
		rec := f.do("PATCH", mine, "adult", `{"quickActions":null}`)
		wantStatus(t, rec, http.StatusOK)
		if q, has := decode(t, rec)["quickActions"]; has {
			t.Errorf("quick actions after a reset: %v", q)
		}
	})

	t.Run("a kid's own (never signed in, a minted token) follows the same rule", func(t *testing.T) {
		wantStatus(t, f.do("PATCH", "/api/household/people/"+f.kid.Id, "kid", `{"quickActions":{"hover":["read"]}}`), http.StatusOK)
	})
}

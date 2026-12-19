// @file weekstart_test.go
// @description The household's first day of the week: Monday by default and for anything unreadable or unknown, Sunday when the settings say so, and the API's names both ways.
package household_test

import (
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
)

func TestWeekStart(t *testing.T) {
	if household.WeekStart(nil) != time.Monday {
		t.Error("no household is Monday")
	}
	col := core.NewBaseCollection("household")
	col.Fields.Add(&core.TextField{Name: "settings"})
	for raw, want := range map[string]time.Weekday{
		"":                         time.Monday,
		"not json":                 time.Monday,
		`{"phoneRegion":"NL"}`:     time.Monday,
		`{"weekStart":"saturday"}`: time.Monday,
		`{"weekStart":"sunday","phoneRegion":"NL"}`: time.Sunday,
		`{"weekStart":"monday"}`:                    time.Monday,
	} {
		h := core.NewRecord(col)
		h.Set("settings", raw)
		if got := household.WeekStart(h); got != want {
			t.Errorf("%q: %v, want %v", raw, got, want)
		}
	}
	for name, want := range map[string]bool{"monday": true, "sunday": true, "saturday": false, "Sunday": false, "": false} {
		d, ok := household.ParseWeekStart(name)
		if ok != want || (ok && household.WeekStartName(d) != name) {
			t.Errorf("%q: %v %v", name, d, ok)
		}
	}
}

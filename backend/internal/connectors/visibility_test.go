// @file visibility_test.go
// @description Visibility of connected calendars through the calendar range, a connector's copy and a live-only collection served from memory, at the levels of the matrix (the owner everything, an adult titles, the kid busy, the helper nothing), and that the range marks a live-only collection reachable or not. The ICS feed's rows (read-only, Mila at busy-place) are in internal/server/visibility_matrix_test.go.
// Used by: go test.
package connectors

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

func TestConnectedCalendarsFollowTheMatrix(t *testing.T) {
	for _, mode := range []string{"copy", "live"} {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t)
			nina := testutil.CreateKid(t, e.app, "nina@example.com")
			cal := calendar.New(e.app, e.store, e.vis)
			e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
			rec := e.connect(mode, "write", "none")
			e.mustSync(rec.Id)
			c := e.coll(rec.Id, "cal1")

			rangeOf := func(who *core.Record) *calendar.RangeResult {
				t.Helper()
				res, err := cal.Range(ctx, visibility.ViewerOf(who), calendar.RangeQuery{From: "2026-11-16", To: "2026-11-23", TZ: "Europe/Amsterdam"})
				if err != nil {
					t.Fatal(err)
				}
				return res
			}
			for _, v := range []struct {
				name           string
				who            *core.Record
				level, summary string
			}{
				{"jelle", e.jelle, "everything", "Dentist"},
				{"mila", e.mila, "titles", "Dentist"},
				{"nina", nina, "busy", "Busy"},
			} {
				res := rangeOf(v.who)
				var got *calendar.InstanceJSON
				for i := range res.Instances {
					if res.Instances[i].Collection == c.ID {
						got = &res.Instances[i]
					}
				}
				if v.level == "" {
					if got != nil {
						t.Errorf("%s sees %+v", v.name, got)
					}
					continue
				}
				if got == nil {
					t.Fatalf("%s sees no instance of the %s calendar", v.name, mode)
				}
				if got.Level != v.level || got.Summary != v.summary {
					t.Errorf("%s: level %q summary %q, want %q %q", v.name, got.Level, got.Summary, v.level, v.summary)
				}
				if mode == "live" {
					for _, rc := range res.Collections {
						if rc.ID == c.ID && (rc.Reachable == nil || !*rc.Reachable) {
							t.Errorf("%s: the live collection is not marked reachable", v.name)
						}
					}
				}
			}

			if mode == "live" {
				first := rangeOf(e.jelle).Version
				e.tp.down = true
				_, _ = e.sync(rec.Id)
				res := rangeOf(e.jelle)
				if res.Version == first {
					t.Error("the range version did not change when the provider went away")
				}
				for _, in := range res.Instances {
					if in.Collection == c.ID {
						t.Error("an unreachable live collection still has events")
					}
				}
				for _, rc := range res.Collections {
					if rc.ID == c.ID && (rc.Reachable == nil || *rc.Reachable) {
						t.Errorf("reachable = %v, want false", rc.Reachable)
					}
				}
			}
		})
	}
}

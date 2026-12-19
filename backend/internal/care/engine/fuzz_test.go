// @file fuzz_test.go
// @description Random households for the engine: rules, overrides, closures, handoffs, marks, away days and asks drawn at
// random, including invalid times, dates, weekdays and ids. No query may panic or run away. A fixed number of seeds runs
// with `go test`; `go test -fuzz FuzzWeek` explores more (30 s in CI).
// Used by: go test, go test -fuzz.
package engine

import (
	"math/rand"
	"testing"
	"time"

	"harbour/internal/care/model"
)

var (
	fuzzTimes   = []model.Time{"00:00", "07:59", "08:00", "08:30", "12:00", "12:30", "15:00", "17:45", "18:00", "23:59", "", "25:61", "8:5"}
	fuzzDates   = []model.Date{"2026-11-02", "2026-11-09", "2026-11-11", "2026-11-13", "2026-12-31", "2027-01-04", "2027-03-28", "2024-02-29", "", "garbage", "0000-00-00"}
	fuzzKinds   = []string{"school", "pre", "day", "bso", "helper-ours", "helper-theirs", "home", "", "nonsense"}
	fuzzPeople  = []string{"jelle", "mila", "nina", "tim", "pip", "rie", "hans", "ghost", ""}
	fuzzPlaces  = []string{"rozenhoek", "preschool", "berkhof", "speelhoek", "ghost", ""}
	fuzzChilds  = []string{"nina", "tim", "pip", "ghost", "jelle"}
	fuzzReasons = []string{"swap", "sick", "cover", "extra", "event", "", "other"}
)

func pick[T any](r *rand.Rand, list []T) T { return list[r.Intn(len(list))] }

func fuzzHandoff(r *rand.Rand) *model.HandoffRef {
	if r.Intn(3) == 0 {
		return nil
	}
	return &model.HandoffRef{Time: pick(r, fuzzTimes), By: model.Who(pick(r, fuzzPeople)), State: pick(r, []string{"", "asked"})}
}

func fuzzHalves(r *rand.Rand) []string {
	switch r.Intn(4) {
	case 0:
		return nil
	case 1:
		return []string{"am"}
	case 2:
		return []string{"pm"}
	}
	return []string{"am", "pm"}
}

func fuzzBlock(r *rand.Rand) *model.BlockSpec {
	if r.Intn(4) == 0 {
		return nil
	}
	return &model.BlockSpec{Kind: pick(r, fuzzKinds), Place: pick(r, fuzzPlaces), People: []string{pick(r, fuzzPeople)}, Halves: fuzzHalves(r), From: pick(r, fuzzTimes), To: pick(r, fuzzTimes), Drop: fuzzHandoff(r), Pick: fuzzHandoff(r)}
}

// randomInputs draws a household on top of the vectors' base people and places.
func randomInputs(r *rand.Rand, base Inputs) *Inputs {
	in := base
	in.Today = pick(r, fuzzDates)
	in.Rules, in.Overrides, in.Closures, in.Handoffs, in.Marks, in.HelperAway, in.Asks, in.Events = nil, nil, nil, nil, nil, nil, nil, nil
	for i, n := 0, r.Intn(40); i < n; i++ {
		in.Rules = append(in.Rules, model.Rule{
			ID: "r" + itoa(i), Child: pick(r, fuzzChilds), Weekday: r.Intn(9), Kind: pick(r, fuzzKinds), Place: pick(r, fuzzPlaces), People: []string{pick(r, fuzzPeople)},
			Halves: fuzzHalves(r), From: pick(r, fuzzTimes), To: pick(r, fuzzTimes), Follows: r.Intn(2) == 0, Weeks: pick(r, []string{"every", "A", "B", "", "C"}),
			Start: pick(r, fuzzDates), End: pick(r, fuzzDates), TermOnly: r.Intn(3) == 0, Drop: fuzzHandoff(r), Pick: fuzzHandoff(r), Draft: r.Intn(8) == 0,
		})
	}
	for i, n := 0, r.Intn(8); i < n; i++ {
		in.Overrides = append(in.Overrides, model.Override{ID: "o" + itoa(i), Date: pick(r, fuzzDates), Child: pick(r, fuzzChilds), Reason: pick(r, fuzzReasons), Replaces: []string{"r" + itoa(r.Intn(40)), "o0"}, Block: fuzzBlock(r), Pair: pick(r, []string{"", "o1", "o0"}), State: pick(r, []string{"", "asked", "set"}), Ask: pick(r, []string{"", "q0"})})
	}
	for i, n := 0, r.Intn(4); i < n; i++ {
		c := model.Closure{ID: "c" + itoa(i), Place: pick(r, fuzzPlaces), From: pick(r, fuzzDates), To: pick(r, fuzzDates), Label: "x"}
		if r.Intn(2) == 0 {
			c.Times = &model.TimeSpan{From: pick(r, fuzzTimes), To: pick(r, fuzzTimes)}
		}
		in.Closures = append(in.Closures, c)
	}
	for i, n := 0, r.Intn(5); i < n; i++ {
		in.Handoffs = append(in.Handoffs, model.StoredHandoff{ID: "x" + itoa(i), Date: pick(r, fuzzDates), Weekday: r.Intn(9), Start: pick(r, fuzzDates), End: pick(r, fuzzDates), Time: pick(r, fuzzTimes), Kind: pick(r, []string{"drop", "pick", ""}), Children: []string{pick(r, fuzzChilds)}, By: model.Who(pick(r, fuzzPeople))})
	}
	for i, n := 0, r.Intn(6); i < n; i++ {
		in.Marks = append(in.Marks, model.Mark{Leg: "r:r" + itoa(r.Intn(40)) + ":" + string(pick(r, fuzzDates)) + ":" + pick(r, []string{"drop", "pick"}), State: pick(r, []string{"asked", "yes", "no", "done", ""}), Person: pick(r, fuzzPeople), PersonSet: r.Intn(2) == 0, Time: pick(r, fuzzTimes)})
	}
	for i, n := 0, r.Intn(3); i < n; i++ {
		in.HelperAway = append(in.HelperAway, model.Away{ID: "a" + itoa(i), Helpers: []string{pick(r, fuzzPeople), pick(r, fuzzPeople)}, From: pick(r, fuzzDates), To: pick(r, fuzzDates)})
	}
	for i, n := 0, r.Intn(3); i < n; i++ {
		in.Asks = append(in.Asks, model.Ask{ID: "q" + itoa(i), From: "jelle", To: []string{pick(r, fuzzPeople)}, Kind: pick(r, []string{"gap", "sick", "rule", "handoff"}), State: pick(r, []string{"asked", "yes", "no"}),
			Proposal: &model.Proposal{Kind: pick(r, fuzzKinds), Blocks: []model.ProposalBlock{{Child: pick(r, fuzzChilds), From: pick(r, fuzzTimes), To: pick(r, fuzzTimes), Drop: fuzzHandoff(r)}}}})
	}
	for i, n := 0, r.Intn(6); i < n; i++ {
		in.Events = append(in.Events, model.BusyEvent{Person: pick(r, fuzzPeople), Date: pick(r, fuzzDates), Start: pick(r, fuzzTimes), End: pick(r, fuzzTimes), Busy: true, Category: pick(r, []string{"online", "office", "out", ""})})
	}
	return &in
}

// exercise runs every query once against the inputs: none may panic.
func exercise(r *rand.Rand, in *Inputs) {
	d := pick(r, fuzzDates)
	Week(in, d)
	dv := Day(in, d)
	Plan(in, d)
	Sick(in, pick(r, fuzzChilds), d, "jelle")
	_, _ = ApplySick(in, model.SickRequest{Child: pick(r, fuzzChilds), Date: d, Stays: model.Stays{Kind: pick(r, []string{"helper", "adult", ""}), Helpers: []string{pick(r, fuzzPeople)}, Person: pick(r, fuzzPeople)}, TellPlace: r.Intn(2) == 0, Move: r.Intn(2) == 0})
	Today(in, d, pick(r, fuzzTimes))
	Preview(in, in.Rules)
	Clashes(in, in.Rules, in.Overrides)
	RuleDates(in, "r0", d, d.AddDays(r.Intn(900)))
	_ = dv
}

func TestRandomHouseholdsDoNotPanic(t *testing.T) {
	base := loadVectors(t).Base
	deadline := time.Now().Add(60 * time.Second)
	for seed := int64(0); seed < 200; seed++ {
		if time.Now().After(deadline) {
			t.Fatalf("200 random households took more than 60 s: something runs away (stopped at seed %d)", seed)
		}
		r := rand.New(rand.NewSource(seed))
		exercise(r, randomInputs(r, base))
	}
}

func FuzzWeek(f *testing.F) {
	for seed := int64(0); seed < 8; seed++ {
		f.Add(seed)
	}
	base := loadVectors(f).Base
	f.Fuzz(func(t *testing.T, seed int64) {
		r := rand.New(rand.NewSource(seed))
		exercise(r, randomInputs(r, base))
	})
}

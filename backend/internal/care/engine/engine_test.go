// @file engine_test.go
// @description Unit tests for the rules of care.md that no vectors case pins: a closure with times, a weekly stored
// handoff with an end, a mark that splits a merged handoff, an away helper's leg becoming "Who?", A and B weeks across a year
// boundary, a rule ending mid-week, a day deleted from the calendar, and the smaller paths of the queries. Inputs start from the vectors' base household.
// Used by: go test.
package engine

import (
	"reflect"
	"testing"

	"harbour/internal/care/model"
)

// fresh is the vectors' base household, decoded anew so a test may change it.
func fresh(t testing.TB) *Inputs {
	t.Helper()
	in := loadVectors(t).Base
	in.Today = "2026-11-09"
	return &in
}

func findBlock(blocks []model.Block, child, kind string) *model.Block {
	for i := range blocks {
		if blocks[i].Child == child && blocks[i].Kind == kind {
			return &blocks[i]
		}
	}
	return nil
}

func TestClosureWithTimesRemovesOnlyOverlappingBlocks(t *testing.T) {
	in := fresh(t)
	in.Closures = append(in.Closures, model.Closure{ID: "c-pm", Place: "rozenhoek", From: "2026-11-10", To: "2026-11-11", Times: &model.TimeSpan{From: "13:00", To: "15:00"}, Label: "Staff meeting"})
	tue, wed := Day(in, "2026-11-10"), Day(in, "2026-11-11")
	if findBlock(tue.Blocks, "nina", "school") != nil {
		t.Errorf("Tuesday's school (08:30 to 15:00) overlaps 13:00 to 15:00 and must go")
	}
	if findBlock(wed.Blocks, "nina", "school") == nil {
		t.Errorf("Wednesday's school (08:30 to 12:30) does not overlap and must stay")
	}
}

func TestALikePlaceInheritsTheClosuresOfThePlaceItIsLike(t *testing.T) {
	in := fresh(t)
	if findBlock(Day(in, "2026-11-10").Blocks, "pip", "pre") == nil {
		t.Fatal("the base household has no pre-school block for Pip on Tuesday")
	}
	// A study day entered for De Rozenhoek closes the pre-school group that is like it; a closure with times only overlapping blocks.
	in.Closures = append(in.Closures, model.Closure{ID: "c-study", Place: "rozenhoek", From: "2026-11-10", To: "2026-11-10", Label: "Study day"})
	in.Closures = append(in.Closures, model.Closure{ID: "c-pm", Place: "rozenhoek", From: "2026-11-12", To: "2026-11-12", Times: &model.TimeSpan{From: "14:00", To: "16:00"}, Label: "Staff meeting"})
	if findBlock(Day(in, "2026-11-10").Blocks, "pip", "pre") != nil {
		t.Errorf("the pre-school block stays on a day its like place is closed by a closure")
	}
	if findBlock(Day(in, "2026-11-12").Blocks, "pip", "pre") == nil {
		t.Errorf("a closure in the afternoon removed the morning pre-school block")
	}
}

func TestWeeklyStoredHandoffWithAnEnd(t *testing.T) {
	in := fresh(t)
	in.Handoffs = append(in.Handoffs, model.StoredHandoff{ID: "x-choir", Weekday: 2, Start: "2026-11-10", End: "2026-11-17", Time: "15:30", Kind: "pick", Children: []string{"nina"}, By: "mila", Event: "choir@harbour"})
	has := func(date model.Date) bool {
		for _, h := range Day(in, date).Handoffs {
			if h.Event == "choir@harbour" {
				if h.By != "mila" || h.Time != "15:30" || !reflect.DeepEqual(h.At, []string{"helper-ours"}) {
					t.Errorf("%s: handoff = %+v", date, h)
				}
				return true
			}
		}
		return false
	}
	for date, want := range map[model.Date]bool{"2026-11-03": false, "2026-11-10": true, "2026-11-17": true, "2026-11-24": false, "2026-11-11": false} {
		if got := has(date); got != want {
			t.Errorf("%s: stored handoff present = %v, want %v", date, got, want)
		}
	}
}

func TestStoredPickUpEndsLaterPickUpsOnlyThatDay(t *testing.T) {
	in := fresh(t)
	mon := Day(in, "2026-11-09")
	for _, h := range mon.Handoffs {
		if h.Time == "17:45" && contains(h.Children, "nina") {
			t.Fatalf("Nina left at 16:15: no 17:45 pick-up for her, got %+v", h)
		}
	}
	// The next Monday has no stored pick-up, so Nina's usual 17:45 pick-up is back.
	found := false
	for _, h := range Day(in, "2026-11-16").Handoffs {
		if h.Time == "17:45" && contains(h.Children, "nina") {
			found = true
		}
	}
	if !found {
		t.Errorf("Nina's usual pick-up is missing on 16 November")
	}
}

func TestMarkChangingAPersonSplitsAMergedHandoff(t *testing.T) {
	in := fresh(t)
	before := Day(in, "2026-11-10").Handoffs
	if before[0].Time != "08:25" || !reflect.DeepEqual(before[0].Children, []string{"nina", "tim", "pip"}) {
		t.Fatalf("setup: first handoff = %+v", before[0])
	}
	in.Marks = append(in.Marks, model.Mark{Leg: "r:nina-2-school:2026-11-10:drop", State: model.MarkYes, Person: "jelle", PersonSet: true})
	after := Day(in, "2026-11-10").Handoffs
	if len(after) != len(before)+1 {
		t.Fatalf("handoffs = %d, want %d: one merged handoff splits in two", len(after), len(before)+1)
	}
	if after[0].By != "jelle" || !reflect.DeepEqual(after[0].Children, []string{"nina"}) || after[0].State != model.HandoffSet {
		t.Errorf("Nina's drop-off = %+v", after[0])
	}
	if after[1].By != "mila" || !reflect.DeepEqual(after[1].Children, []string{"tim", "pip"}) {
		t.Errorf("the others' drop-off = %+v", after[1])
	}
	// Another day's merge is not disturbed.
	if other := Day(in, "2026-11-12").Handoffs[0]; !reflect.DeepEqual(other.Children, []string{"nina", "tim", "pip"}) {
		t.Errorf("12 November's merge changed: %+v", other)
	}
	// Setting the person to "Who?" is a mark with a null person.
	in.Marks = []model.Mark{{Leg: "r:nina-2-school:2026-11-10:drop", State: model.MarkAsked, PersonSet: true}}
	h := Day(in, "2026-11-10").Handoffs[0]
	if h.By != "" || h.State != model.HandoffAsked || !reflect.DeepEqual(h.Children, []string{"nina"}) {
		t.Errorf("Who? handoff = %+v", h)
	}
}

func TestAnAwayHelpersLegBecomesWho(t *testing.T) {
	in := fresh(t)
	// 24 November is in Oma and Opa's holiday: Oma's 15:00 pick-up of Nina and Tim from school has nobody.
	day := Day(in, "2026-11-24")
	var pick *model.Handoff
	for i := range day.Handoffs {
		if day.Handoffs[i].Time == "15:00" {
			pick = &day.Handoffs[i]
		}
	}
	if pick == nil || pick.By != "" || pick.State != model.HandoffOpen || !reflect.DeepEqual(pick.Children, []string{"nina", "tim"}) {
		t.Fatalf("15:00 pick-up = %+v", pick)
	}
	w := Week(in, "2026-11-23")
	if len(w.Status.OpenHandoffs) == 0 {
		t.Errorf("the status line must name the open hand-offs of the holiday week")
	}
	// A leg that is already done stays done.
	in.Marks = append(in.Marks, model.Mark{Leg: "r:nina-2-school:2026-11-24:pick", State: model.MarkDone, At: "15:02", By: "jelle"})
	for _, h := range Day(in, "2026-11-24").Handoffs {
		if h.Time == "15:00" && contains(h.Children, "nina") && h.State == model.HandoffDone && h.DoneBy == "jelle" && h.DoneAt == "15:02" {
			return
		}
	}
	t.Errorf("a done leg must keep its state")
}

func TestABWeeksAcrossAYearBoundary(t *testing.T) {
	in := fresh(t)
	rule := func(id, weeks string) model.Rule {
		return model.Rule{ID: id, Child: "tim", Weekday: 3, Kind: "helper-theirs", People: []string{"rie", "hans"}, Halves: []string{"pm"}, From: "12:30", To: "18:00", Weeks: weeks, Start: "2026-12-14", End: "2027-02-01"}
	}
	in.Rules = append(in.Rules, rule("ab-a", "A"), rule("ab-b", "B"), rule("ab-all", "every"))
	a := RuleDates(in, "ab-a", "2026-12-01", "2027-02-28")
	b := RuleDates(in, "ab-b", "2026-12-01", "2027-02-28")
	if want := []model.Date{"2026-12-16", "2026-12-30", "2027-01-13", "2027-01-27"}; !reflect.DeepEqual(a, want) {
		t.Errorf("A weeks = %v, want %v", a, want)
	}
	if want := []model.Date{"2026-12-23", "2027-01-06", "2027-01-20"}; !reflect.DeepEqual(b, want) {
		t.Errorf("B weeks = %v, want %v", b, want)
	}
	if every := RuleDates(in, "ab-all", "2026-12-01", "2027-02-28"); len(every) != 7 {
		t.Errorf("every week = %v", every)
	}
	if got := RuleDates(in, "nope", "2026-12-01", "2027-02-28"); len(got) != 0 {
		t.Errorf("unknown rule gave %v", got)
	}
	if p := Plan(in, "2026-12-14"); p.Weeks != model.WeeksAB {
		t.Errorf("plan weeks = %q, want ab", p.Weeks)
	} else if m, ok := p.Usual.(map[string]map[string][]model.UsualDay); !ok || len(m["A"]["tim"]) != 5 || len(m["B"]["tim"]) != 5 {
		t.Errorf("plan usual with A and B weeks = %#v", p.Usual)
	}
}

func TestARuleEndingMidWeek(t *testing.T) {
	in := fresh(t)
	for _, wd := range []int{3, 4} {
		in.Rules = append(in.Rules, model.Rule{ID: "ends-" + itoa(wd), Child: "nina", Weekday: wd, Kind: "home", People: []string{"mila"}, Halves: []string{"pm"}, From: "17:00", To: "18:00", Weeks: "every", Start: "2026-11-02", End: "2026-11-11"})
	}
	if got, want := RuleDates(in, "ends-3", "2026-11-02", "2026-11-30"), []model.Date{"2026-11-04", "2026-11-11"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Wednesday rule = %v, want %v", got, want)
	}
	if got, want := RuleDates(in, "ends-4", "2026-11-02", "2026-11-30"), []model.Date{"2026-11-05"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Thursday rule = %v, want %v", got, want)
	}
	if findBlock(Day(in, "2026-11-11").Blocks, "nina", "home") == nil {
		t.Errorf("the rule still runs on its last day")
	}
	if findBlock(Day(in, "2026-11-12").Blocks, "nina", "home") != nil {
		t.Errorf("the Thursday rule ended the day before")
	}
}

// A day deleted from the calendar takes its leg out; the other child's leg of the same handoff stays.
func TestAGoneMarkLeavesTheLegOut(t *testing.T) {
	in := fresh(t)
	in.Marks = append(in.Marks, model.Mark{Leg: "r:nina-4-bso:2026-11-19:pick", State: model.MarkGone})
	for _, h := range Day(in, "2026-11-19").Handoffs {
		if h.Kind == "pick" && h.Time == "17:30" && !reflect.DeepEqual(h.Children, []string{"tim", "pip"}) {
			t.Errorf("Thursday's 17:30 pick-up = %+v, want Tim and Pip only", h)
		}
	}
}

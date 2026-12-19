// @file queries_test.go
// @description Unit tests for sick days, clashes, the preview's asks and the sick options.
// Used by: go test.
package engine

import (
	"errors"
	"reflect"
	"testing"

	"harbour/internal/care/model"
)

func TestSickDayWithoutMoveKeepsOtherPeoplesLegs(t *testing.T) {
	in := fresh(t)
	ch, err := ApplySick(in, model.SickRequest{Child: "pip", Date: "2026-11-11", Stays: model.Stays{Kind: "adult", Person: "mila"}, TellPlace: false, Move: false})
	if err != nil {
		t.Fatal(err)
	}
	if ch.Override.Block.Kind != "home" || ch.Override.Block.People[0] != "mila" || ch.Override.State != "" || ch.Ask != nil || len(ch.Mails) != 0 {
		t.Errorf("changes = %+v", ch)
	}
	// Mila stays: her 17:45 pick-up is hers, Jelle's 08:15 drop-off is kept as a stored handoff.
	if len(ch.Handoffs) != 1 || ch.Handoffs[0].Time != "08:15" || ch.Handoffs[0].By != "jelle" || !reflect.DeepEqual(ch.Handoffs[0].Children, []string{"pip"}) {
		t.Errorf("kept handoffs = %+v", ch.Handoffs)
	}
	if _, err := ApplySick(in, model.SickRequest{Child: "pip", Date: "2026-11-14", Stays: model.Stays{Kind: "adult", Person: "mila"}}); !errors.Is(err, ErrNothingToReplace) {
		t.Errorf("a Saturday has nothing to replace: %v", err)
	}
	if _, err := ApplySick(in, model.SickRequest{Child: "pip", Date: "2026-11-11", Stays: model.Stays{Kind: "adult", Person: "rie"}}); err == nil {
		t.Errorf("a helper is not an adult")
	}
	if _, err := ApplySick(in, model.SickRequest{Child: "pip", Date: "2026-11-11", Stays: model.Stays{Kind: "helper"}}); err == nil {
		t.Errorf("helpers must be named")
	}
}

func TestAnUnansweredSickDayKeepsItsStateUntilYes(t *testing.T) {
	in := fresh(t)
	ch, err := ApplySick(in, model.SickRequest{Child: "pip", Date: "2026-11-11", Stays: model.Stays{Kind: "helper", Helpers: []string{"rie", "hans"}}, TellPlace: true, Move: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.Mails) != 1 || ch.Mails[0].Subject != "Pip is ill on Wednesday 11 November" || ch.Mails[0].To[0] != "planning@berkhof.example" {
		t.Errorf("mails = %+v (today is the 9th, so the subject names the day)", ch.Mails)
	}
	ov := ch.Override
	ov.ID = "o-sick"
	ov.Ask = "q-sick"
	in.Overrides = append(in.Overrides, ov)
	in.Asks = append(in.Asks, model.Ask{ID: "q-sick", From: "jelle", To: []string{"rie", "hans"}, Kind: "sick", Date: "2026-11-11", Child: "pip", State: model.AskAsked})
	if b := findBlock(Day(in, "2026-11-11").Blocks, "pip", "helper-ours"); b == nil || b.State != "asked" {
		t.Fatalf("an unanswered block is asked: %+v", b)
	}
	in.Asks[0].State = model.AskYes
	dv := Day(in, "2026-11-11")
	if b := findBlock(dv.Blocks, "pip", "helper-ours"); b == nil || b.State != "" {
		t.Errorf("after a Yes the block loses its state: %+v", b)
	}
}

func TestClashesOfDraftRulesAndSwaps(t *testing.T) {
	in := fresh(t)
	draft := model.Rule{ID: "d1", Child: "pip", Weekday: 1, Kind: "pre", Place: "preschool", Halves: []string{"am"}, From: "09:00", To: "12:00", Weeks: "every", Start: "2026-11-16", End: "2026-11-30"}
	got := Clashes(in, []model.Rule{draft}, nil)
	if len(got) != 1 || got[0].Rule != "d1" || got[0].With != "pip-1-day" || got[0].Date != "2026-11-16" {
		t.Fatalf("clashes = %+v", got)
	}
	draft.Weekday, draft.Start, draft.End = 2, "2026-12-21", "2027-01-15"
	if got := Clashes(in, []model.Rule{draft}, nil); len(got) != 0 {
		t.Errorf("Tuesday's old pre-school rule ended on 18 December and the helper block starts at 12:00; clashes = %+v", got)
	}
	// A swap onto a day it does not clear clashes; one that replaces the blocks does not.
	swapIn := model.Override{ID: "o-in", Date: "2026-11-17", Child: "pip", Reason: model.ReasonSwap, Pair: "o-out", Replaces: []string{},
		Block: &model.BlockSpec{Kind: "day", Place: "berkhof", From: "08:00", To: "18:00"}}
	if got := Clashes(in, nil, []model.Override{swapIn}); len(got) == 0 || got[0].Rule != "o-in" {
		t.Errorf("a swap onto Tuesday must clash: %+v", got)
	}
	swapIn.Replaces = []string{"pip-2-pre", "pip-2-helper"}
	if got := Clashes(in, nil, []model.Override{swapIn}); len(got) != 0 {
		t.Errorf("a swap that replaces Tuesday's blocks does not clash: %+v", got)
	}
}

func TestPreviewAsksOnlyForLegsAHelperDoesNotHold(t *testing.T) {
	in := fresh(t)
	draft := model.Rule{ID: "d1", Child: "pip", Weekday: 2, Kind: "pre", Place: "preschool", Halves: []string{"am"}, From: "08:30", To: "12:00", Weeks: "every", Start: "2026-11-02", End: "2026-12-18",
		Drop: &model.HandoffRef{Time: "08:25", By: "mila"}, Pick: &model.HandoffRef{Time: "12:00", By: "rie"}}
	// In force on 2 November, pip-2-pre has Oma on that pick-up already: nothing to ask.
	if got := Preview(in, []model.Rule{draft}).Asks; len(got) != 0 {
		t.Errorf("asks = %+v", got)
	}
	if got := Preview(in, nil); len(got.Blocks) != 0 || got.Week != "" {
		t.Errorf("an empty preview = %+v", got)
	}
}

func TestSickOptionsLeaveOutBusyHelpers(t *testing.T) {
	in := fresh(t)
	// On Tuesday Oma and Opa have Pip from 12:00 and a pick-up at 12:00: a child ill from 08:00 can still be taken by them until noon only.
	v := Sick(in, "nina", "2026-11-10", "jelle")
	if len(v.Options) != 3 || v.Options[0].Kind != "helper" || v.Options[0].Facts[0]["time"] != model.Time("12:00") {
		t.Fatalf("options = %+v", v.Options)
	}
	// Away helpers are not offered.
	v = Sick(in, "nina", "2026-11-24", "jelle")
	if len(v.Options) != 2 || v.Options[0].Kind != "adult" || !v.Options[0].Selected {
		t.Errorf("options in the holiday = %+v", v.Options)
	}
}

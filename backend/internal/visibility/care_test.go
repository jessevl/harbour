// @file care_test.go
// @description Tests of RedactCare and RedactCareWeek: adults see everything, a kid only their own blocks and the handoffs they are in (reduced to the kid, with no helpers row), and everyone else nothing.
package visibility

import (
	"testing"

	"harbour/internal/care/model"
	"harbour/internal/household"
)

func careDay() model.DayView {
	return model.DayView{
		Date: "2026-11-11",
		Blocks: []model.Block{
			{Key: "a", Child: "nina", Kind: "school", People: []string{}},
			{Key: "b", Child: "pip", Kind: "helper-ours", People: []string{"oma"}},
			{Key: "c", Child: "tim", Kind: "school", People: []string{}},
		},
		Handoffs: []model.Handoff{
			{Legs: []string{"r:1:2026-11-11:pick"}, Time: "12:30", Kind: "pick", By: "oma", Children: []string{"nina", "tim"}},
			{Legs: []string{"r:2:2026-11-11:pick"}, Time: "17:45", Kind: "pick", By: "mila", Children: []string{"pip"}},
		},
		Helpers: []model.HelperRow{{Helpers: []string{"oma"}, State: "busy"}},
		Panel: map[string]model.PanelEntry{
			"a": {Group: "g5", Leader: "Fenna"},
			"b": {Leader: "Rie"},
		},
	}
}

func viewer(id string, role household.Role) Viewer { return Viewer{Kind: "user", User: id, Role: role} }

func TestRedactCare(t *testing.T) {
	d := careDay()
	if got := RedactCare(viewer("mila", household.RoleAdult), d); len(got.Blocks) != 3 || len(got.Panel) != 2 {
		t.Errorf("an adult lost something: %+v", got)
	}

	kid := RedactCare(viewer("nina", household.RoleKid), d)
	if len(kid.Blocks) != 1 || kid.Blocks[0].Child != "nina" {
		t.Errorf("kid blocks = %+v", kid.Blocks)
	}
	if len(kid.Handoffs) != 1 || len(kid.Handoffs[0].Children) != 1 || kid.Handoffs[0].Children[0] != "nina" || len(kid.Handoffs[0].Legs) != 0 {
		t.Errorf("kid handoffs = %+v", kid.Handoffs)
	}
	if len(kid.Helpers) != 0 || kid.Panel["a"].Group != "g5" || len(kid.Panel) != 1 {
		t.Errorf("a kid sees helpers or another child's panel: %+v", kid)
	}
	// The input is untouched.
	if len(d.Handoffs[0].Children) != 2 || len(d.Panel) != 2 {
		t.Error("RedactCare changed its input")
	}

	for _, role := range []household.Role{""} {
		none := RedactCare(viewer("x", role), d)
		if len(none.Blocks)+len(none.Handoffs)+len(none.Helpers)+len(none.Panel) != 0 {
			t.Errorf("role %q sees %+v", role, none)
		}
	}
	if none := RedactCare(Viewer{Kind: "family-page"}, d); len(none.Blocks) != 0 {
		t.Errorf("the family page sees care without a link: %+v", none)
	}
}

func TestRedactCareWeek(t *testing.T) {
	w := model.Week{
		From: "2026-11-09", To: "2026-11-15", Version: "v",
		Children: []model.WeekChild{{ID: "nina"}, {ID: "tim"}, {ID: "pip"}},
		Days:     []model.Day{{Date: "2026-11-11", Blocks: careDay().Blocks, Handoffs: careDay().Handoffs, Helpers: []model.HelperRow{{State: "busy"}}}},
		Status:   model.Status{Children: 3, CareDays: 14, OpenHandoffs: []model.OpenHandoff{{Date: "2026-11-11", Time: "16:45"}}},
	}
	if got := RedactCareWeek(viewer("jelle", household.RoleAdult), w); len(got.Children) != 3 || got.Status.CareDays != 14 {
		t.Errorf("an adult lost something: %+v", got)
	}
	kid := RedactCareWeek(viewer("tim", household.RoleKid), w)
	if len(kid.Children) != 1 || kid.Children[0].ID != "tim" || kid.Version != "v" || len(kid.Status.OpenHandoffs) != 0 {
		t.Errorf("kid week = %+v", kid)
	}
	if d := kid.Days[0]; len(d.Blocks) != 1 || d.Blocks[0].Child != "tim" || len(d.Helpers) != 0 || len(d.Handoffs) != 1 || d.Handoffs[0].Children[0] != "tim" {
		t.Errorf("kid day = %+v", d)
	}
	if none := RedactCareWeek(viewer("x", ""), w); len(none.Children) != 0 || len(none.Days) != 0 {
		t.Errorf("nobody sees the week: %+v", none)
	}
}

// The family page is capped by the person at the screen.
func TestRedactCareForTheFamilyPage(t *testing.T) {
	d := careDay()
	d.Blocks[0].Reason, d.Blocks[0].Rule = "sick", "ru1e"
	d.Handoffs[0].State = "asked"
	d.Handoffs[0].DoneBy = "oma"

	adult := FamilyPage(viewer("mila", household.RoleAdult))
	got := RedactCare(adult, d)
	if len(got.Blocks) != 3 || len(got.Handoffs) != 2 || len(got.Helpers) != 0 || len(got.Panel) != 0 {
		t.Errorf("the family page under an adult: %+v", got)
	}
	if got.Blocks[0].Reason != "" || got.Blocks[0].Rule != "" || got.Handoffs[0].State != "open" || got.Handoffs[0].DoneBy != "" {
		t.Errorf("the family page shows why a block is there or who was asked: %+v %+v", got.Blocks[0], got.Handoffs[0])
	}
	kid := RedactCare(FamilyPage(viewer("nina", household.RoleKid)), d)
	if len(kid.Blocks) != 1 || kid.Blocks[0].Child != "nina" || len(kid.Handoffs) != 1 || len(kid.Handoffs[0].Children) != 1 {
		t.Errorf("the family page under a kid: %+v", kid)
	}
	if got := RedactCare(FamilyPage(viewer("g", "")), d); len(got.Blocks) != 0 || len(got.Handoffs) != 0 {
		t.Errorf("the family page under nobody: %+v", got)
	}
	if got := RedactCare(Viewer{Kind: KindFamilyPage}, d); len(got.Blocks) != 0 {
		t.Errorf("a family page under nobody: %+v", got)
	}

	w := model.Week{Days: []model.Day{{Date: "2026-11-11", Blocks: d.Blocks, Handoffs: d.Handoffs}}}
	if got := RedactCareWeek(adult, w); len(got.Days) != 1 || len(got.Days[0].Handoffs) != 2 {
		t.Errorf("the family page's week: %+v", got)
	}
}

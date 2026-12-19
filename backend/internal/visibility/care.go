// @file care.go
// @description RedactCare and RedactCareWeek: what each viewer is given of the care week and day (docs/api/care.md, "Visibility"). Adults see everything; a kid their own blocks, the handoffs they are in and the adults' away days; anyone else nothing.
// Used by: internal/care (week and day handlers), internal/family (the family page); care_virtual.go holds the family-page rows.
//
// The functions copy what they keep, so the engine's answer is never changed in place. Other children and the
// helpers row never reach a kid.
package visibility

import (
	"harbour/internal/care/model"
	"harbour/internal/household"
)

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// careBlocks keeps the blocks the viewer may see.
func careBlocks(v Viewer, in []model.Block) []model.Block {
	out := []model.Block{}
	for _, b := range in {
		switch v.Role {
		case household.RoleKid:
			if b.Child == v.User {
				out = append(out, b)
			}
		}
	}
	return out
}

// careHandoffs keeps the handoffs the viewer is in: a kid's, reduced to the kid.
func careHandoffs(v Viewer, in []model.Handoff) []model.Handoff {
	out := []model.Handoff{}
	for _, h := range in {
		switch v.Role {
		case household.RoleKid:
			if contains(h.Children, v.User) {
				h.Children = []string{v.User}
				h.Legs = []string{}
				out = append(out, h)
			}
		}
	}
	return out
}

func seesAllCare(v Viewer) bool { return v.Role == household.RoleAdult }

func seesSomeCare(v Viewer) bool {
	return v.Role == household.RoleKid
}

// RedactCare returns the day as the viewer sees it.
func RedactCare(v Viewer, d model.DayView) model.DayView {
	if isVirtualCare(v) {
		return redactCareDayVirtual(v, d)
	}
	if seesAllCare(v) {
		return d
	}
	out := model.DayView{Date: d.Date, Blocks: []model.Block{}, Handoffs: []model.Handoff{}, Helpers: []model.HelperRow{}, Panel: map[string]model.PanelEntry{}}
	if !seesSomeCare(v) {
		return out
	}
	out.Blocks = careBlocks(v, d.Blocks)
	out.Handoffs = careHandoffs(v, d.Handoffs)
	for _, b := range out.Blocks {
		if e, ok := d.Panel[b.Key]; ok {
			out.Panel[b.Key] = e
		}
	}
	return out
}

// RedactCareWeek returns the week as the viewer sees it.
func RedactCareWeek(v Viewer, w model.Week) model.Week {
	if isVirtualCare(v) {
		return redactCareWeekVirtual(v, w)
	}
	if seesAllCare(v) {
		return w
	}
	out := model.Week{From: w.From, To: w.To, Version: w.Version, Children: []model.WeekChild{}, Days: []model.Day{}, Away: []model.AwayDay{}, Status: model.Status{OpenHandoffs: []model.OpenHandoff{}}}
	if !seesSomeCare(v) {
		return out
	}
	// A kid sees the adults' away days, as the calendar's dinner row says "Jelle away" to them.
	if v.Role == household.RoleKid {
		out.Away = append(out.Away, w.Away...)
	}
	for _, c := range w.Children {
		if v.Role == household.RoleKid && c.ID == v.User {
			out.Children = append(out.Children, c)
			out.Status.Children = 1
		}
	}
	for _, d := range w.Days {
		day := model.Day{Date: d.Date, Blocks: careBlocks(v, d.Blocks), Handoffs: careHandoffs(v, d.Handoffs), Helpers: []model.HelperRow{}}
		out.Days = append(out.Days, day)
	}
	return out
}

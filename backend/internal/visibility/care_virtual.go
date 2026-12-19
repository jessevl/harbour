// @file care_virtual.go
// @description Care for the viewer that is not a person (docs/api/care.md "Visibility"): the family page gets the lower of its own level and the signed-in person's (a day's blocks and handoffs with names, no asks or helpers row).
// Used by: care.go (RedactCare, RedactCareWeek dispatch here for Kind family-page).
//
// The family page sits under the person at the screen, so what a kid may see of care caps it exactly as in
// their own app.
package visibility

import "harbour/internal/care/model"

func isVirtualCare(v Viewer) bool { return v.Kind == KindFamilyPage }

// familyBlock drops what the family page does not show of a block: why it is there and where its rule or event came from.
func familyBlock(b model.Block) model.Block {
	b.Event, b.Rule, b.Override, b.Reason, b.State = "", "", "", "", ""
	return b
}

// familyHandoff drops the event, the ask state and who ticked it off.
func familyHandoff(h model.Handoff) model.Handoff {
	h.Event, h.DoneAt, h.DoneBy = "", "", ""
	if h.State == model.HandoffAsked {
		h.State = model.HandoffOpen
	}
	return h
}

func familyBlocks(in []model.Block) []model.Block {
	out := make([]model.Block, 0, len(in))
	for _, b := range in {
		out = append(out, familyBlock(b))
	}
	return out
}

func familyHandoffs(in []model.Handoff) []model.Handoff {
	out := make([]model.Handoff, 0, len(in))
	for _, h := range in {
		out = append(out, familyHandoff(h))
	}
	return out
}

func emptyDay(date model.Date) model.DayView {
	return model.DayView{Date: date, Blocks: []model.Block{}, Handoffs: []model.Handoff{}, Helpers: []model.HelperRow{}, Panel: map[string]model.PanelEntry{}}
}

func redactCareDayVirtual(v Viewer, d model.DayView) model.DayView {
	out := emptyDay(d.Date)
	if v.Under != nil && !isVirtualCare(*v.Under) {
		inner := RedactCare(*v.Under, d)
		out.Blocks, out.Handoffs = familyBlocks(inner.Blocks), familyHandoffs(inner.Handoffs)
	}
	return out
}

func redactCareWeekVirtual(v Viewer, w model.Week) model.Week {
	out := model.Week{From: w.From, To: w.To, Version: w.Version, Children: []model.WeekChild{}, Days: []model.Day{}, Away: []model.AwayDay{}, Status: model.Status{OpenHandoffs: []model.OpenHandoff{}}}
	if v.Under != nil && !isVirtualCare(*v.Under) {
		inner := RedactCareWeek(*v.Under, w)
		out.Children = inner.Children
		for _, d := range inner.Days {
			out.Days = append(out.Days, model.Day{Date: d.Date, Blocks: familyBlocks(d.Blocks), Handoffs: familyHandoffs(d.Handoffs), Helpers: []model.HelperRow{}})
		}
	}
	return out
}

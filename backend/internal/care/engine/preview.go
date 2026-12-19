// @file preview.go
// @description Add care's live preview and clash detection: what a child's week looks like with draft rules in, which
// half days are taken, how many half days and minutes a week the drafts add, the clashes, and the asks saving will make.
// Draft rules need ids that differ from every other rule's (the handler gives them temporary ones).
// Used by: POST /api/care/preview, and the writes of rules, overrides and swaps (409 with the clashes).
package engine

import (
	"sort"

	"harbour/internal/care/model"
)

// withDrafts is the inputs with the draft rules (made live) and extra overrides added.
func withDrafts(in *Inputs, rules []model.Rule, overrides []model.Override) *Inputs {
	merged := *in
	merged.Rules = append(append([]model.Rule(nil), in.Rules...), rules...)
	for i := len(in.Rules); i < len(merged.Rules); i++ {
		merged.Rules[i].Draft = false
	}
	merged.Overrides = append(append([]model.Override(nil), in.Overrides...), overrides...)
	return &merged
}

// idOf names a block by the rule or override it came from.
func idOf(b *blockRec) string {
	if b.rule != nil {
		return b.rule.ID
	}
	return b.ovID
}

// Clashes finds blocks of one child that overlap on some date once the rules and overrides are added: one clash per pair,
// on its first date. The scan covers each rule from its start (at most a year, as long as the rule runs) and each override's date.
func Clashes(in *Inputs, rules []model.Rule, overrides []model.Override) []model.Clash {
	mx := newIndex(withDrafts(in, rules, overrides))
	fresh := map[string]bool{}
	type target struct {
		child string
		date  model.Date
	}
	var targets []target
	for _, r := range rules {
		fresh[r.ID] = true
		d := r.Start
		for i := 0; i < 7 && d.Weekday() != r.Weekday && d.Valid(); i++ {
			d = d.AddDays(1)
		}
		for n := 0; n < maxScanDays/7+1 && d.Valid() && (r.End == "" || d <= r.End); n++ {
			targets = append(targets, target{r.Child, d})
			d = d.AddDays(7)
		}
	}
	for _, o := range overrides {
		fresh[o.ID] = true
		targets = append(targets, target{o.Child, o.Date})
	}
	sort.SliceStable(targets, func(i, j int) bool { return targets[i].date < targets[j].date })
	out := []model.Clash{}
	seen := map[string]bool{}
	for _, t := range targets {
		bs := mx.childDay(t.child, t.date).blocks
		for i := 0; i < len(bs); i++ {
			for j := i + 1; j < len(bs); j++ {
				a, b := bs[i], bs[j]
				if !(a.b.From.Minutes() < b.b.To.Minutes() && b.b.From.Minutes() < a.b.To.Minutes()) {
					continue
				}
				ia, ib := idOf(a), idOf(b)
				rule, with := ia, ib
				switch {
				case fresh[ia]:
				case fresh[ib]:
					rule, with = ib, ia
				default:
					continue
				}
				if key := rule + "|" + with; !seen[key] {
					seen[key] = true
					out = append(out, model.Clash{Date: t.date, Rule: rule, With: with})
				}
			}
		}
	}
	return out
}

// firstMondayOnOrAfter is the preview week for a start date.
func firstMondayOnOrAfter(d model.Date) model.Date {
	if d.Weekday() == 1 {
		return d
	}
	return d.Monday().AddDays(7)
}

// holdsLeg reports whether a rule of the plan, in force on the date, has the helper on that kind of handoff of the child's weekday.
func (ix *index) holdsLeg(child string, weekday int, kind, helper string, d model.Date) bool {
	for _, r := range ix.rules {
		if r.Child != child || r.Weekday != weekday || !ruleActive(r, d) {
			continue
		}
		ref := r.Drop
		if kind == "pick" {
			ref = r.Pick
		}
		if ref != nil && string(ref.By) == helper {
			return true
		}
	}
	return false
}

// previewAsks are the asks that saving the drafts makes: a drop-off or pick-up given to a helper who does not hold that leg
// in the plan yet, one ask per helper, kind of handoff and time, over the weekdays that share them.
func (ix *index) previewAsks(drafts []model.Rule) []model.PreviewAsk {
	var out []model.PreviewAsk
	for _, r := range drafts {
		for _, kind := range []string{"drop", "pick"} {
			ref := r.Drop
			if kind == "pick" {
				ref = r.Pick
			}
			if ref == nil || ref.By == "" || !ix.isHelper(string(ref.By)) || ix.holdsLeg(r.Child, r.Weekday, kind, string(ref.By), r.Start) {
				continue
			}
			found := false
			for i := range out {
				a := &out[i]
				if a.To[0] == string(ref.By) && a.Handoff == kind && a.Time == ref.Time {
					found = true
					if !containsInt(a.Weekdays, r.Weekday) {
						a.Weekdays = append(a.Weekdays, r.Weekday)
						sort.Ints(a.Weekdays)
					}
					if r.Start < a.From {
						a.From = r.Start
					}
				}
			}
			if !found {
				out = append(out, model.PreviewAsk{To: []string{string(ref.By)}, Kind: "rule", Weekdays: []int{r.Weekday}, Handoff: kind, Time: ref.Time, From: r.Start})
			}
		}
	}
	return out
}

// Preview builds the first week on or after the earliest start of the drafts, for the first draft's child: the blocks with
// the drafts in (marked new), the grid's taken halves before them, the half days and minutes a week they add, the clashes, and the asks.
func Preview(in *Inputs, drafts []model.Rule) model.PreviewView {
	v := model.PreviewView{Blocks: []model.PreviewBlock{}, Taken: []model.TakenDay{}, Clashes: []model.Clash{}, Asks: []model.PreviewAsk{}}
	if len(drafts) == 0 {
		return v
	}
	child, start := drafts[0].Child, drafts[0].Start
	fresh := map[string]bool{}
	for _, r := range drafts {
		fresh[r.ID] = true
		if r.Start < start {
			start = r.Start
		}
	}
	v.Week = firstMondayOnOrAfter(start)
	ix, mx := newIndex(in), newIndex(withDrafts(in, drafts, nil))
	for i := 0; i < 7; i++ {
		d := v.Week.AddDays(i)
		for _, b := range mx.childDay(child, d).blocks {
			isNew := b.rule != nil && fresh[b.rule.ID]
			v.Blocks = append(v.Blocks, model.PreviewBlock{Date: d, Kind: b.b.Kind, From: b.b.From, To: b.b.To, New: isNew})
			if isNew {
				v.HalvesPerWeek += len(b.b.Halves)
				v.MinutesPerWeek += b.b.To.Minutes() - b.b.From.Minutes()
			}
		}
	}
	for _, wd := range ix.weekdays() {
		d := v.Week.AddDays(wd - 1)
		t := model.TakenDay{Weekday: wd}
		for _, r := range ix.rules {
			if r.Child != child || !ruleRuns(r, d) {
				continue
			}
			kind := r.Kind
			if contains(r.Halves, model.HalfAM) && t.AM == nil {
				t.AM = &kind
			}
			if contains(r.Halves, model.HalfPM) && t.PM == nil {
				t.PM = &kind
			}
		}
		v.Taken = append(v.Taken, t)
	}
	v.Clashes = Clashes(in, drafts, nil)
	v.Asks = ix.previewAsks(drafts)
	return v
}

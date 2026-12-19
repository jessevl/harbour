// @file familyview.go
// @description Days: care's answer for the family page, Today's `where` and the sitter page (family.CareToday, share.CareItems): the days from..to as blocks and legs, redacted for the viewer, with the title of each block.
// Used by: internal/family (SetCare), internal/share (SetCare), wired in internal/server.
//
// The engine's day answer goes through visibility.RedactCare first, so the family page gets what it may under the
// person at the screen and a sitter link only child, kind, times and label. The titles are the kinds' labels; a label on
// the block wins; a kind that names its helpers ("Oma at ours") reads generically when the viewer does not see who.
package care

import (
	"context"
	"strings"
	"time"

	"harbour/internal/care/engine"
	"harbour/internal/care/kinds"
	"harbour/internal/care/model"
	"harbour/internal/family"
	"harbour/internal/visibility"
)

// maxViewDays bounds one Days call (a sitter link spans a few days; two months is plenty).
const maxViewDays = 62

// blockTitle is the label of a block: its own, else its kind's, with the helpers' names where the viewer sees them.
func blockTitle(b model.Block, short map[string]string) string {
	if b.Label != "" {
		return b.Label
	}
	k, ok := kinds.Lookup(b.Kind)
	if !ok {
		return b.Kind
	}
	var names []string
	for _, id := range b.People {
		if n := short[id]; n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return strings.NewReplacer("{helpers}", "a helper", "{helper}", "a helper").Replace(k.Label)
	}
	return strings.NewReplacer("{helpers}", andList(names), "{helper}", names[0]).Replace(k.Label)
}

// Days answers for each date from the day of from to the day of to (both in the household's zone, at most maxViewDays).
func (s *Service) Days(ctx context.Context, v visibility.Viewer, from, to time.Time) ([]family.CareDay, error) {
	first, last := model.DateOf(from), model.DateOf(to)
	if last < first {
		return []family.CareDay{}, nil
	}
	if last > first.AddDays(maxViewDays-1) {
		last = first.AddDays(maxViewDays - 1)
	}
	w, err := s.load(ctx, nil, first, last.AddDays(1))
	if err != nil {
		return nil, err
	}
	short := map[string]string{}
	for _, p := range w.In.People {
		short[p.ID] = p.Short
	}
	out := []family.CareDay{}
	for d := first; d <= last; d = d.AddDays(1) {
		dv := visibility.RedactCare(v, engine.Day(w.In, d))
		cd := family.CareDay{Date: string(d), Blocks: []family.CareBlock{}, Legs: []family.CareLeg{}}
		for _, b := range dv.Blocks {
			cd.Blocks = append(cd.Blocks, family.CareBlock{Child: b.Child, Kind: b.Kind, Title: blockTitle(b, short), From: string(b.From), To: string(b.To)})
		}
		for _, h := range dv.Handoffs {
			cd.Legs = append(cd.Legs, family.CareLeg{Time: string(h.Time), Kind: h.Kind, By: string(h.By), Children: h.Children})
		}
		out = append(out, cd)
	}
	return out, nil
}

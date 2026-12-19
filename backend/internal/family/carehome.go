// @file carehome.go
// @description What care tells family about a day (the CareToday seam): the care blocks a child is in, as Today's `where` ("School until 15:00", care first) and the family page's `next`, and the person who takes them (`with`).
// Used by: today.go (where), home.go (next, with); implemented by internal/care (Service.Days).
//
// family keeps no care data. The blocks arrive already redacted for the viewer of the answer (visibility.RedactCare): a
// kid's own, the family page's under the person at the screen, so nothing here is above what that person sees.
package family

import (
	"time"
)

// CareBlock is a child's block of care on a day: Title is the label of the kind ("School", "Oma at ours"), From and To are HH:MM.
type CareBlock struct {
	Child string `json:"child"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// CareLeg is a drop-off or pick-up of a day: Time is HH:MM, By is the person who does it ("" when nobody does yet).
type CareLeg struct {
	Time     string   `json:"time"`
	Kind     string   `json:"kind"` // drop or pick
	By       string   `json:"by"`
	Children []string `json:"children"`
}

// CareDay is one date of care as a viewer sees it.
type CareDay struct {
	Date   string      `json:"date"`
	Blocks []CareBlock `json:"blocks"`
	Legs   []CareLeg   `json:"legs"`
}

// clockOn is HH:MM on the day of ref, in its zone.
func clockOn(ref time.Time, hhmm string) (time.Time, bool) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(ref.Year(), ref.Month(), ref.Day(), t.Hour(), t.Minute(), 0, 0, ref.Location()), true
}

// placed is a block with its times on the day being read.
type placed struct {
	b          CareBlock
	start, end time.Time
}

// childBlocks are the child's blocks of the day that have a place to be at (not "home with a parent"), earliest first.
func childBlocks(d *CareDay, child string, at time.Time) []placed {
	var out []placed
	if d == nil {
		return out
	}
	for _, b := range d.Blocks {
		if b.Child != child || b.Kind == "home" {
			continue
		}
		start, ok1 := clockOn(at, b.From)
		end, ok2 := clockOn(at, b.To)
		if !ok1 || !ok2 {
			continue
		}
		i := len(out)
		out = append(out, placed{b, start, end})
		for ; i > 0 && out[i].start.Before(out[i-1].start); i-- {
			out[i], out[i-1] = out[i-1], out[i]
		}
	}
	return out
}

// careWhere says where care has the child at the instant at: a block in progress, or before 09:00 the first block that
// starts before noon and has not ended (the same rule as Where). Care comes first (family.md Today).
func careWhere(d *CareDay, person string, at time.Time) (Whereabouts, bool) {
	blocks := childBlocks(d, person, at)
	nine, _ := clockOn(at, "09:00")
	noon, _ := clockOn(at, "12:00")
	for _, p := range blocks {
		if !at.Before(p.start) && at.Before(p.end) {
			return Whereabouts{Kind: "place", Label: p.b.Title, Until: &p.b.To}, true
		}
	}
	if at.Before(nine) {
		for _, p := range blocks {
			if p.start.Before(noon) && p.end.After(at) {
				return Whereabouts{Kind: "place", Label: p.b.Title, Until: &p.b.To}, true
			}
		}
	}
	return Whereabouts{}, false
}

// careNext is the child's care block that has not ended at the moment at ("School till 15:00"), with the person who picks them up when it ends.
func careNext(d *CareDay, person string, at time.Time) *Next {
	for _, p := range childBlocks(d, person, at) {
		if p.end.After(at) {
			return &Next{Summary: p.b.Title, Until: p.b.To, With: legBy(d, person, p.end.Add(-30*time.Minute), p.end.Add(30*time.Minute), "pick")}
		}
	}
	return nil
}

// legBy is the person doing the child's first drop or pick (kind "" is either) between from and to, nil when nobody does or there is none.
func legBy(d *CareDay, child string, from, to time.Time, kind string) *string {
	if d == nil {
		return nil
	}
	for _, l := range d.Legs {
		t, ok := clockOn(from, l.Time)
		if !ok || l.By == "" || (kind != "" && l.Kind != kind) || t.Before(from) || t.After(to) || !contains(l.Children, child) {
			continue
		}
		by := l.By
		return &by
	}
	return nil
}

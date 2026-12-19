// @file thread.go
// @description The rollup of a thread (rule 11): every message gives findings; a later finding with the same key supersedes the earlier one; a release by someone outside the household supersedes the reader's car finding of that day.
// Used by: internal/mail (rollup, quick replies).
package extract

import (
	"sort"
	"time"
)

// Thread reads the messages of one thread, oldest first. all holds every finding in message order, the superseded ones
// marked (State superseded, SupersededBy the id of the message that replaced them); rollup holds the findings still
// standing, ordered by start date (then message order).
func Thread(ms []Message, cx Context) (rollup []Finding, all []Finding) {
	h := newHousehold(&cx)
	for _, m := range ms {
		fs, released := analyze(m, &cx, h)
		before := len(all)
		for _, d := range released {
			for k := 0; k < before; k++ {
				if g := &all[k]; g.State != StateSuperseded && isReaderCar(g, cx.Me, d) {
					g.State, g.SupersededBy = StateSuperseded, m.ID
				}
			}
		}
		for _, f := range fs {
			for k := 0; k < before; k++ {
				if g := &all[k]; g.State != StateSuperseded && g.Key == f.Key {
					g.State, g.SupersededBy = StateSuperseded, m.ID
				}
			}
		}
		all = append(all, fs...)
	}
	for _, f := range all {
		if f.State != StateSuperseded {
			rollup = append(rollup, f)
		}
	}
	sort.SliceStable(rollup, func(i, j int) bool { return sortDate(rollup[i]) < sortDate(rollup[j]) })
	return rollup, all
}

func isReaderCar(f *Finding, me string, d time.Time) bool {
	if f.Kind != KindEvent || !f.Event.Car || f.Event.Start[:10] != fmtDay(d) {
		return false
	}
	for _, id := range f.Event.For {
		if id == me {
			return true
		}
	}
	return false
}

// sortDate is the date a finding is ordered by; findings without one come last.
func sortDate(f Finding) string {
	switch f.Kind {
	case KindEvent:
		return f.Event.Start[:10]
	case KindInvite:
		return f.Invite.Start[:min(len(f.Invite.Start), 10)]
	case KindIcs:
		return f.Ics.Events[0].Start[:min(len(f.Ics.Events[0].Start), 10)]
	}
	return "9999-12-31"
}

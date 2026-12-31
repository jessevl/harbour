// @file same.go
// @description One line for one thing: which of two event findings, or of an event finding and an invitation, say the same, so the reader is not offered one plan twice. Within a message an event without an event word of its own gives way to the event at the same time; in a thread a mail's mention of an invitation's time gives way to the invitation.
// Used by: analysis.go (finish), thread.go.
//
// Two events with an event word each at the same time both stay: a letter can name a sports day and a dentist visit
// on one morning. So does an event in which the reader drives or picks up, which says more than that it takes place.
package extract

import "slices"

// sameSlot says two starts can be one plan: the same start, or one of them a day without a time on the other's day.
func sameSlot(a, b string) bool {
	if a == b {
		return true
	}
	return len(a) >= 10 && len(b) >= 10 && a[:10] == b[:10] && (len(a) == 10 || len(b) == 10)
}

// dropRepeats takes out the message's events that repeat another one of it.
func (a *analysis) dropRepeats() {
	gone := map[*located]bool{}
	for i, x := range a.events {
		for _, y := range a.events[i+1:] {
			if gone[x] || gone[y] {
				continue
			}
			if l := repeated(x, y); l != nil {
				gone[l] = true
				kept := x
				if l == x {
					kept = y
				}
				a.takeTime(kept, l)
			}
		}
	}
	if len(gone) == 0 {
		return
	}
	out := func(l *located) bool { return gone[l] }
	a.events = slices.DeleteFunc(a.events, out)
	a.out = slices.DeleteFunc(a.out, out)
}

// takeTime gives a kept event of one day without a time the time of the repeat that goes ("The party is on Saturday
// the 21st. See you Saturday the 21st at 14:00!").
func (a *analysis) takeTime(kept, gone *located) {
	k, g := kept.f.Event, gone.f.Event
	d, ok := parseDay(k.Start)
	if !k.AllDay || g.AllDay || k.Match != nil || !ok || (k.End != nil && *k.End != fmtDay(d.AddDate(0, 0, 1))) {
		return
	}
	k.Start, k.End, k.AllDay = g.Start, g.End, false
	a.match(kept)
	a.score(kept)
}

// repeated is the one of two events of a message that says nothing the other does not, or nil when both stand.
func repeated(x, y *located) *located {
	ex, ey := x.f.Event, y.f.Event
	if ex.Car != ey.Car || !ptrSame(ex.Role, ey.Role) || !ptrSame(ex.RRule, ey.RRule) || !sameSlot(ex.Start, ey.Start) {
		return nil
	}
	if x.f.Key != y.f.Key && x.f.named && y.f.named {
		return nil
	}
	// The one to keep has an event word, then a time, then the higher confidence, then comes first.
	if better(y, x) {
		return x
	}
	return y
}

func better(y, x *located) bool {
	if x.f.named != y.f.named {
		return y.f.named
	}
	if tx, ty := len(x.f.Event.Start) > 10, len(y.f.Event.Start) > 10; tx != ty {
		return ty
	}
	return y.f.Confidence > x.f.Confidence
}

func ptrSame(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// mentions says an event finding only repeats an invitation of its thread: it starts when the invitation does, or it
// is a day without a time and without an event word of its own on the invitation's day.
func mentions(ev, inv *Finding) bool {
	if ev.Kind != KindEvent || inv.Kind != KindInvite || inv.Invite.Method != "REQUEST" || ev.Event.Car || ev.Event.Role != nil || ev.Event.RRule != nil {
		return false
	}
	return ev.Event.Start == inv.Invite.Start || (ev.Event.AllDay && !ev.named && sameSlot(ev.Event.Start, inv.Invite.Start))
}

// Replaces says a later finding of a thread takes the place of an earlier one: the same key, or the same invitation
// (its UID) sent again, for another day too.
func (f *Finding) Replaces(earlier *Finding) bool {
	return f.Key == earlier.Key || (f.Kind == KindInvite && earlier.Kind == KindInvite && f.Invite.UID == earlier.Invite.UID)
}

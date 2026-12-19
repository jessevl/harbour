// @file arrive.go
// @description Rule 7.2: arrive-by times ("Please be there at 09:45" sets the event's arriveBy and makes nothing else) and the deadline dates ("before Friday 6 November"), which no event is made from.
package extract

// deadlines uses up the deadline dates of sentence i: a date after "before" or "by" is no event.
func (a *analysis) deadlines(s *sent) {
	for _, d := range s.dates {
		if d.deadline {
			d.used = true
		}
	}
}

// arriveOnly handles a sentence whose only time is an arrive-by time: it sets the arriveBy of an event and makes nothing
// else, even with a drop-off verb.
func (a *analysis) arriveOnly(i int, s *sent) bool {
	arrive := -1
	for _, t := range s.times {
		switch {
		case t.ignored || t.allDay:
		case t.arrive:
			if arrive < 0 {
				arrive = t.from
			}
		default:
			return false
		}
	}
	if arrive < 0 {
		return false
	}
	ac := arriveCand{sent: i, minute: arrive}
	for _, d := range a.freeDays(s) {
		if ac.date == nil {
			t := d.first()
			ac.date = &t
		}
		d.used = true
	}
	a.arrives = append(a.arrives, ac)
	return true
}

// assignArrive sets arriveBy on the event of the arrive-by sentence's date, else on the message's last plain event.
func (a *analysis) assignArrive() {
	for _, ac := range a.arrives {
		var target *located
		if ac.date != nil {
			for _, l := range a.events {
				if e := l.f.Event; e.Role == nil && len(e.Start) >= 10 && e.Start[:10] == fmtDay(*ac.date) {
					target = l
					break
				}
			}
		}
		if target == nil {
			for k := len(a.events) - 1; k >= 0 && target == nil; k-- {
				if a.events[k].f.Event.Role == nil {
					target = a.events[k]
				}
			}
		}
		if target != nil {
			target.f.Event.ArriveBy = ptr(hhmm(ac.minute))
		}
	}
}

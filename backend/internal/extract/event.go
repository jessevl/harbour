// @file event.go
// @description Rule 7.5: events. A date not used up with a time, an event word or an actor; days of a list, ranges, weekly repeats; titles from event words, the subject or a template; pick-ups and drop-offs; continuation sentences that give an event its times; the car.
//
// The sentence's dates and times are used once: closed days and deadlines mark theirs used before this runs.
package extract

import (
	"strings"
	"time"
)

var byday = [7]string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}

// weekday returns Monday = 0 ... Sunday = 6.
func weekday(t time.Time) int { return (int(t.Weekday()) + 6) % 7 }

// eventsOf makes the events of sentence i.
func (a *analysis) eventsOf(i int, s *sent) {
	ew := s.bestEventWord()
	roles := a.roleClauses(i, ew)
	a.continuation(i, s, roles)
	if len(roles) > 0 {
		a.roleEvents(i, s, roles)
		return
	}
	a.dayEvents(i, s, ew)
}

// actorsOf collects the actors of a sentence's clauses that have an actor verb, and whether one of them drives.
func (a *analysis) actorsOf(i int) (actors []string, drives bool) {
	for _, ci := range a.cl[i] {
		if len(ci.actors) > 0 && ci.v.any() {
			actors = append(actors, ci.actors...)
			drives = drives || ci.v.drive
		}
	}
	return actors, drives
}

func (a *analysis) dayEvents(i int, s *sent, ew *evWord) {
	var plain, weekly []*ditem
	var from *ditem
	for _, d := range a.freeDays(s) {
		switch {
		case d.weekly:
			weekly = append(weekly, d)
		case d.fromDate:
			from = d
		default:
			plain = append(plain, d)
		}
	}
	if from != nil && len(weekly) == 0 {
		var rest []*ditem
		for _, d := range plain {
			if d.bare {
				weekly = append(weekly, d)
			} else {
				rest = append(rest, d)
			}
		}
		plain = rest
		if len(weekly) == 0 {
			plain = append([]*ditem{from}, plain...)
			from = nil
		}
	}
	if len(plain) == 0 && len(weekly) == 0 {
		return
	}
	actors, drives := a.actorsOf(i)
	times := a.freeTimes(s)
	subjectWord := i == a.firstDated && (a.subj.tier1 != nil || a.subj.tier2 != nil)
	if len(times) == 0 && ew == nil && len(actors) == 0 && !subjectWord {
		return
	}
	title, hasWord := a.title(i, s, drives)
	var vals []int
	for _, t := range times {
		vals = append(vals, t.from)
		if t.to >= 0 {
			vals = append(vals, t.to)
		}
	}
	place := a.sentencePlace(s)
	if place == nil {
		place = a.homePlace()
	}
	forIDs := a.forOf(s, actors...)
	var made []*located
	mk := func(start time.Time, last time.Time, wd int, rrule bool) {
		e := &EventData{Title: title, For: forIDs, Car: drives, Place: place}
		if len(vals) > 0 {
			e.Start = wall(start, vals[0])
			if len(vals) > 1 && vals[1] > vals[0] {
				e.End = ptr(wall(start, vals[1]))
			}
		} else {
			e.AllDay = true
			e.Start = fmtDay(start)
			e.End = ptr(fmtDay(last.AddDate(0, 0, 1)))
		}
		if rrule {
			e.RRule = ptr("FREQ=WEEKLY;BYDAY=" + byday[wd])
		}
		l := a.add(i, Finding{Kind: KindEvent, Evidence: s.text, State: StateOffered, Event: e})
		l.hasWord = hasWord
		a.events = append(a.events, l)
		made = append(made, l)
		a.gave[i] = true
	}
	for _, d := range plain {
		d.used = true
		if d.rng {
			mk(d.first(), d.last(), 0, false)
			continue
		}
		for _, x := range d.days {
			mk(x, x, 0, false)
		}
	}
	base := a.refDay
	if from != nil {
		base = from.first()
		from.used = true
	}
	for _, d := range weekly {
		d.used = true
		start := base.AddDate(0, 0, (d.wd-weekday(base)+7)%7)
		mk(start, start, d.wd, true)
	}
	if len(vals) == 0 {
		a.lastNoTime, a.lastNoTimeS = made, i
	}
}

// title picks the title of an event: a tier-1 word in the sentence; one in the subject (first dated sentence, or a drive);
// a tier-2 word in the sentence, then in the subject; the subject cleaned.
func (a *analysis) title(i int, s *sent, drives bool) (string, bool) {
	subjectOK := i == a.firstDated || drives
	if w := s.find(tier1); w != nil {
		return w.Title, true
	}
	if subjectOK && a.subj.tier1 != nil {
		return a.subj.tier1.Title, true
	}
	if w := s.find(tier2); w != nil {
		return w.Title, true
	}
	if subjectOK && a.subj.tier2 != nil {
		return a.subj.tier2.Title, true
	}
	if a.subj.cleaned != "" {
		return a.subj.cleaned, false
	}
	if a.lang == "nl" {
		return "Afspraak", false
	}
	return "Event", false
}

// continuation gives events without a time the times of the next sentence of the paragraph ("We start at 09:00 and finish
// around 14:30."), leaving out the times a pick-up or drop-off clause uses.
func (a *analysis) continuation(i int, s *sent, roles []roleClause) {
	if len(s.dates) > 0 || a.closureAt[i] || a.lastNoTimeS != i-1 || len(a.lastNoTime) == 0 || a.sents[i-1].para != s.para {
		return
	}
	var vals []int
	for _, t := range a.freeTimes(s) {
		inRole := false
		for _, r := range roles {
			if t.start >= r.ci.start && t.end <= r.ci.end {
				inRole = true
			}
		}
		if inRole {
			continue
		}
		vals = append(vals, t.from)
		if t.to >= 0 {
			vals = append(vals, t.to)
		}
	}
	if len(vals) == 0 {
		return
	}
	for _, l := range a.lastNoTime {
		e := l.f.Event
		d, ok := parseDay(e.Start[:10])
		if !ok {
			continue
		}
		e.AllDay = false
		e.Start = wall(d, vals[0])
		e.End = nil
		if len(vals) > 1 && vals[1] > vals[0] {
			e.End = ptr(wall(d, vals[1]))
		}
	}
	a.lastNoTime = nil
}

type roleClause struct {
	ci   clauseInfo
	role string
}

// roleClauses are the clauses that pick someone up or drop them off for the reader or the writer, in a sentence with no
// event word.
func (a *analysis) roleClauses(i int, ew *evWord) []roleClause {
	if ew != nil {
		return nil
	}
	var out []roleClause
	for _, ci := range a.cl[i] {
		if ci.neg || len(ci.actors) == 0 || !(ci.v.pick || ci.v.drop) {
			continue
		}
		role := "dropoff"
		if ci.v.pick {
			role = "pickup"
		}
		out = append(out, roleClause{ci, role})
	}
	return out
}

func (a *analysis) roleEvents(i int, s *sent, roles []roleClause) {
	for _, r := range roles {
		names := a.kidNames(i, r.ci)
		if len(names) == 0 {
			continue
		}
		var d time.Time
		if days := a.freeDays(s); len(days) > 0 {
			d = days[0].first()
			days[0].used = true
		} else if ev := a.lastPlainEvent(); ev != nil {
			d, _ = parseDay(ev.f.Event.Start[:10])
		} else {
			continue
		}
		minute := -1
		for _, t := range a.freeTimes(s) {
			if t.start >= r.ci.start && t.end <= r.ci.end {
				minute = t.from
				break
			}
		}
		e := &EventData{Title: a.roleTitle(r.role, names), For: a.h.sorted(r.ci.actors), Role: ptr(r.role)}
		if minute >= 0 {
			e.Start = wall(d, minute)
		} else {
			e.AllDay = true
			e.Start = fmtDay(d)
			e.End = ptr(fmtDay(d.AddDate(0, 0, 1)))
		}
		if ev := a.eventOn(d); ev != nil {
			e.Place = ev.f.Event.Place
			if minute >= 0 && ev.f.Event.End == nil && !ev.f.Event.AllDay && ev.f.Event.RRule == nil {
				if st, err := time.Parse(wallLayout, ev.f.Event.Start); err == nil && st.Before(d.Add(time.Duration(minute)*time.Minute)) {
					ev.f.Event.End = ptr(wall(d, minute))
				}
			}
		}
		l := a.add(i, Finding{Kind: KindEvent, Evidence: s.text, State: StateOffered, Event: e})
		a.events = append(a.events, l)
		a.gave[i] = true
	}
}

// lastPlainEvent is the latest event of the message that is not a pick-up or drop-off.
func (a *analysis) lastPlainEvent() *located {
	for k := len(a.events) - 1; k >= 0; k-- {
		if a.events[k].f.Event.Role == nil && a.events[k].f.Event.RRule == nil {
			return a.events[k]
		}
	}
	return nil
}

// eventOn is the message's plain event on a day, else its last one.
func (a *analysis) eventOn(d time.Time) *located {
	for _, l := range a.events {
		if e := l.f.Event; e.Role == nil && strings.HasPrefix(e.Start, fmtDay(d)) {
			return l
		}
	}
	return a.lastPlainEvent()
}

// kidNames are the children named in a clause in the order written, else the child a pronoun points back to.
func (a *analysis) kidNames(i int, ci clauseInfo) []string {
	var out []string
	seen := map[string]bool{}
	pronoun := false
	for _, w := range ci.words {
		if id, ok := a.kidOf(w); ok && !seen[id] {
			seen[id] = true
			out = append(out, a.kidDisplay(id))
		}
		pronoun = pronoun || w.kind == wWord && pronounObjects[w.key]
	}
	if len(out) > 0 || !pronoun {
		return out
	}
	if id, ok := a.lastKidBefore(i, ci.start); ok {
		return []string{a.kidDisplay(id)}
	}
	return nil
}

func (a *analysis) kidOf(w word) (string, bool) {
	if w.kind != wWord {
		return "", false
	}
	if id, ok := a.h.kidName[w.key]; ok {
		return id, true
	}
	if strings.HasSuffix(w.normText(), "'s") {
		id, ok := a.h.kidName[strings.TrimSuffix(w.key, "s")]
		return id, ok
	}
	return "", false
}

func (a *analysis) kidDisplay(id string) string {
	for _, p := range a.cx.People {
		if p.ID == id {
			return firstName(p.Name)
		}
	}
	return id
}

// lastKidBefore is the child named last before a byte offset of sentence i, looking back through earlier sentences.
func (a *analysis) lastKidBefore(i, offset int) (string, bool) {
	for k := i; k >= 0; k-- {
		ws := a.sents[k].words
		for j := len(ws) - 1; j >= 0; j-- {
			if k == i && ws[j].start >= offset {
				continue
			}
			if id, ok := a.kidOf(ws[j]); ok {
				return id, true
			}
		}
	}
	return "", false
}

func (a *analysis) roleTitle(role string, names []string) string {
	and := " and "
	if a.lang == "nl" {
		and = " en "
	}
	list := names[0]
	if n := len(names); n > 1 {
		list = strings.Join(names[:n-1], ", ") + and + names[n-1]
	}
	switch {
	case a.lang == "nl" && role == "pickup":
		return list + " ophalen"
	case a.lang == "nl":
		return list + " wegbrengen"
	case role == "pickup":
		return "Pick up " + list
	}
	return "Drop off " + list
}

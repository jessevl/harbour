// match_calendars.go: explicit calendar phrases: "in my calendar", "family calendar", "in mijn agenda", "op de
// familieagenda". The span covers the whole phrase with its preposition. "Family" followed by "calendar" is the calendar,
// not everyone; match_people.go leaves that word alone. Mirrors frontend/src/lib/when/match/calendars.ts.

package when

func calendarAt(e *env, i int) (candidate, bool) {
	j := i
	if calendarPrepositions[e.norm(j)] {
		j++
	}
	my := false
	if calendarDeterminers[e.norm(j)] {
		my = myWords[e.norm(j)]
		j++
	}
	w, next := e.norm(j), e.norm(j+1)
	end, cal := -1, "family"
	switch {
	case familyCalendarOne[w]:
		end = j + 1
	case familyAdjectives[w] && calendarWords[next]:
		end = j + 2
	case personalAdjectives[w] && calendarWords[next]:
		end, cal = j+2, "personal"
	case my && calendarWords[w]:
		end, cal = j+1, "personal"
	}
	if end < 0 {
		return candidate{}, false
	}
	return candidate{kind: "calendar", start: i, end: end, pri: prioCalendar, data: cdata{role: "calendar", calendar: cal}}, true
}

func matchCalendars(e *env) []candidate {
	var out []candidate
	for i := range e.tokens {
		if c, ok := calendarAt(e, i); ok {
			out = append(out, c)
		}
	}
	return out
}

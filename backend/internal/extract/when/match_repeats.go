// match_repeats.go: repeat phrases: "every wed", "every other wed", "every mon and wed", "every last friday", "every day /
// weekday / month / year", "elke woensdag", "om de (twee) week(en) [weekday]", one-word forms (weekly, jaarlijks,
// doordeweeks), "until/tot <date>" and the term-time phrases. A weekday after "om de week" joins the repeat span, and
// "and"/"en" between weekdays joins weekdays, not people. Mirrors frontend/src/lib/when/match/repeats.ts.

package when

func repeatCand(start, end int, freq string, interval int, wds []int, nth int) candidate {
	return candidate{kind: "repeat", start: start, end: end, pri: prioRepeat,
		data: cdata{role: "repeat", freq: freq, interval: interval, wds: wds, nth: nth}}
}

// weekdayList reads "wed", "mon and wed", "mon, wed and fri".
func weekdayList(e *env, i int) (end int, wds []int, ok bool) {
	first, found := weekdays[e.norm(i)]
	if !found {
		return 0, nil, false
	}
	wds = []int{first}
	j := i + 1
	for andWords[e.norm(j)] {
		next, found := weekdays[e.norm(j+1)]
		if !found {
			break
		}
		dup := false
		for _, w := range wds {
			dup = dup || w == next
		}
		if !dup {
			wds = append(wds, next)
		}
		j += 2
	}
	return j, wds, true
}

var workDays = []int{0, 1, 2, 3, 4}

func everyAt(e *env, i int) (candidate, bool) {
	after := e.norm(i + 1)
	if after == "other" {
		if end, wds, ok := weekdayList(e, i+2); ok {
			return repeatCand(i, end, "WEEKLY", 2, wds, 0), true
		}
		if weekWords[e.norm(i+2)] {
			if end, wds, ok := weekdayList(e, i+3); ok {
				return repeatCand(i, end, "WEEKLY", 2, wds, 0), true
			}
			return repeatCand(i, i+3, "WEEKLY", 2, nil, 0), true
		}
		return candidate{}, false
	}
	if nth, ok := ordinalWords[after]; ok {
		if wd, found := weekdays[e.norm(i+2)]; found {
			return repeatCand(i, i+3, "MONTHLY", 1, []int{wd}, nth), true
		}
	}
	if end, wds, ok := weekdayList(e, i+1); ok {
		return repeatCand(i, end, "WEEKLY", 1, wds, 0), true
	}
	if unit, ok := unitAfterEvery[after]; ok {
		var wds []int
		if unit.weekdays {
			wds = workDays
		}
		return repeatCand(i, i+2, unit.freq, 1, wds, 0), true
	}
	if e.kind(i+1) == kNumber && weekWords[e.norm(i+2)] {
		if n := atoi(e.txt(i + 1)); n >= 1 && n <= 99 {
			return repeatCand(i, i+3, "WEEKLY", n, nil, 0), true
		}
	}
	return candidate{}, false
}

// everyOtherAt reads "om de week [weekday]" and "om de twee weken [weekday]".
func everyOtherAt(e *env, i int) (candidate, bool) {
	if e.norm(i) != "om" || e.norm(i+1) != "de" {
		return candidate{}, false
	}
	j := i + 2
	interval := 1
	if !weekWords[e.norm(j)] {
		n := -1
		if e.kind(j) == kNumber {
			n = atoi(e.txt(j))
		} else if v, ok := numberWords[e.norm(j)]; ok {
			n = v
		}
		if n < 2 || n > 99 || !weekWords[e.norm(j+1)] {
			return candidate{}, false
		}
		interval = n
		j++
	}
	if interval == 1 {
		interval = 2
	}
	j++
	if end, wds, ok := weekdayList(e, j); ok {
		return repeatCand(i, end, "WEEKLY", interval, wds, 0), true
	}
	return repeatCand(i, j, "WEEKLY", interval, nil, 0), true
}

func termAt(e *env, i int) (candidate, bool) {
	for _, phrase := range termPhrases {
		match := true
		for k, w := range phrase {
			match = match && e.norm(i+k) == w
		}
		if match {
			return candidate{kind: "repeat", start: i, end: i + len(phrase), pri: prioRepeat, data: cdata{role: "term"}}, true
		}
	}
	return candidate{}, false
}

func matchRepeats(e *env) []candidate {
	var out []candidate
	for i := range e.tokens {
		w := e.norm(i)
		var c candidate
		var ok bool
		if everyWords[w] {
			c, ok = everyAt(e, i)
		} else {
			c, ok = everyOtherAt(e, i)
		}
		if ok {
			out = append(out, c)
		}
		if word, found := repeatWords[w]; found {
			var wds []int
			if word.weekdays {
				wds = workDays
			}
			out = append(out, repeatCand(i, i+1, word.freq, 1, wds, 0))
		}
		if untilWords[w] {
			if d, found := parseDateAt(e, i+1); found {
				out = append(out, candidate{kind: "repeat", start: i, end: d.end, pri: prioRepeat, data: cdata{role: "until", days: d.data.days}})
			}
		}
		if c, ok := termAt(e, i); ok {
			out = append(out, c)
		}
	}
	return out
}

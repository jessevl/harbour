// @file closure.go
// @description A closure sentence ("school is closed on Friday", "alle kinderen zijn om 12.00 uur vrij") makes no finding (closed days come from a place's feed and the plan), but it still keeps its dates and times from becoming events: the dates it names or the sentence before gave, and the times it states, are used up.
//
// Without this guard "On Friday 18 December school closes at 12:00." would offer an event at 12:00. The cue words are
// words.go's closureWords; "vakantie" compounds and "holiday" with a modifier are handled in closureCue.
package extract

import "strings"

// closureCue finds the first closure cue of a sentence: its text as written, and the index of its first word.
func closureCue(s *sent) (string, int, bool) {
	ws := s.words
	for i, w := range ws {
		if w.kind != wWord {
			continue
		}
		end := 0
		var phrases [][]string
		if w.fl&fClosureStart != 0 {
			phrases = closureCuePhrases[w.key]
		}
		for _, p := range phrases {
			if i+len(p) <= len(ws) && matchKeys(ws[i:i+len(p)], p) {
				end = i + len(p)
				break
			}
		}
		if end == 0 && (strings.HasSuffix(w.key, "vakantie") || strings.HasSuffix(w.key, "vakanties")) {
			end = i + 1
		}
		if end == 0 {
			continue
		}
		start := i
		if (w.key == "holiday" || w.key == "holidays") && i > 0 && holidayModifiers[ws[i-1].key] {
			start = i - 1
		}
		if negatedBy(ws, start) {
			continue
		}
		return s.text[ws[start].start:ws[end-1].end], start, true
	}
	return "", 0, false
}

var closureCuePhrases = func() map[string][][]string {
	out := map[string][][]string{}
	for _, p := range closureWords {
		k := strings.Fields(key(strings.ReplaceAll(p, "-", " ")))
		out[k[0]] = append(out[k[0]], k)
	}
	return out
}()

func matchKeys(ws []word, p []string) bool {
	for k := range p {
		if ws[k].kind != wWord || ws[k].key != p[k] {
			return false
		}
	}
	return true
}

// negatedBy reports "na de herfstvakantie": a word like na or tijdens within two words before the cue.
func negatedBy(ws []word, start int) bool {
	for k := start - 1; k >= 0 && k >= start-3; k-- {
		if ws[k].kind == wWord && notClosureBefore[ws[k].key] {
			return true
		}
	}
	return false
}

// closure marks sentence i as a closure when it has a cue and a date (its own, else one the previous sentence of the
// paragraph gave), so that the dates and the times of the sentence make no event.
func (a *analysis) closure(i int, s *sent) {
	if _, _, ok := closureCue(s); !ok {
		return
	}
	dated := false
	for _, d := range a.freeDays(s) {
		d.used, dated = true, true
	}
	if dated || a.prevGave(i, s) >= 0 {
		a.closureAt[i] = true
		a.gave[i] = true
	}
}

// prevGave is the nearest earlier sentence of the same paragraph that gave an event or a closure, or -1.
func (a *analysis) prevGave(i int, s *sent) int {
	for k := i - 1; k >= 0 && a.sents[k].para == s.para; k-- {
		if a.gave[k] {
			return k
		}
	}
	return -1
}

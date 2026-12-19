// @file build.go
// @description Builds the sentences of a message: the date and time matchers run once over the sentences that can hold a date, each sentence gets its spans, children and clauses, and the language is read from the words.
//
// Rules 3 to 5 of the header in extract.go.
package extract

import (
	"strings"

	"harbour/internal/extract/when"
)

// sentenceLanguage is rule 3 over the words already read.
func (a *analysis) sentenceLanguage() string {
	n := 0
	for _, s := range a.sents {
		for _, w := range s.words {
			if w.fl&fDutch != 0 {
				if n++; n >= 3 {
					return "nl"
				}
			}
		}
	}
	return "en"
}

// buildSentences runs the date and time matchers once over the sentences that can hold a date or a time and hands each
// sentence its spans.
func (a *analysis) buildSentences(ss []sentence) {
	raws := make([][]word, len(ss))
	offs := make([]int, len(ss))
	var flat strings.Builder
	for i, s := range ss {
		raws[i] = scanWords(s.text)
		offs[i] = -1
		if mayHoldDate(s.text, raws[i]) {
			offs[i] = flat.Len()
			flat.WriteString(s.text)
			flat.WriteString("\n|\n")
		}
	}
	text := flat.String()
	wc := when.Context{TZ: a.loc, Now: a.ref}
	var dspans []when.DateSpan
	var tspans []when.TimeSpan
	if text != "" {
		dspans, tspans = when.Scan(text, wc)
	}
	di, ti := 0, 0
	for i, s := range ss {
		var ds []when.DateSpan
		var ts []when.TimeSpan
		if lo := offs[i]; lo >= 0 {
			hi := lo + len(s.text)
			for di < len(dspans) && dspans[di].Start < hi {
				if sp := dspans[di]; sp.Start >= lo && sp.End <= hi {
					sp.Start, sp.End = sp.Start-lo, sp.End-lo
					ds = append(ds, sp)
				}
				di++
			}
			for ti < len(tspans) && tspans[ti].Start < hi {
				if sp := tspans[ti]; sp.Start >= lo && sp.End <= hi {
					sp.Start, sp.End = sp.Start-lo, sp.End-lo
					ts = append(ts, sp)
				}
				ti++
			}
		}
		sn := a.prepare(i, s, raws[i], ds, ts)
		sn.kids = a.h.kidsIn(sn.words)
		a.sents = append(a.sents, sn)
		a.cl = append(a.cl, a.analyzeClauses(sn))
	}
}

// dateTriggers are the words besides digits that start a date or a time in extract/when's matchers.
var dateTriggers = func() map[string]bool {
	m := set("today vandaag tonight vanavond tomorrow morgen overmorgen half hele all")
	for w := range weekdayWords {
		m[w] = true
	}
	for w := range monthWords {
		m[w] = true
	}
	return m
}()

// mayHoldDate is a cheap test that lets a sentence skip the date and time matchers: it has a digit or a word they start with.
func mayHoldDate(text string, ws []word) bool {
	for i := 0; i < len(text); i++ {
		if text[i] >= '0' && text[i] <= '9' {
			return true
		}
	}
	for _, w := range ws {
		if w.fl&fDateTrigger != 0 {
			return true
		}
	}
	return false
}

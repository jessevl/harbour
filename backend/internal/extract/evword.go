// @file evword.go
// @description Finds event words (§6.1) in a run of words and cleans a subject into a title. Words match whole, with an optional plural "s"; inside a hyphenated word the whole compound is the title ("Sint-musical").
//
// Used for rule 7.5's title: a tier-1 word in the sentence, then in the subject, then tier 2, then the cleaned subject.
package extract

import (
	"strings"

	"harbour/internal/extract/when"
)

type phrase struct{ words []string }

// phraseSet holds phrases indexed by their first word, longest first within a word.
type phraseSet struct{ byFirst map[string][]phrase }

func compile(list []string) phraseSet {
	ps := phraseSet{byFirst: map[string][]phrase{}}
	for _, p := range list {
		words := strings.Fields(key(strings.ReplaceAll(p, "-", " ")))
		if len(words) == 0 {
			continue
		}
		bucket := append(ps.byFirst[words[0]], phrase{words})
		// longest first so "football match" wins over "match"
		for j := len(bucket) - 1; j > 0 && len(bucket[j].words) > len(bucket[j-1].words); j-- {
			bucket[j], bucket[j-1] = bucket[j-1], bucket[j]
		}
		ps.byFirst[words[0]] = bucket
	}
	return ps
}

var (
	tier1 = compile(tier1Words)
	tier2 = compile(tier2Words)
)

// evWord is an event word found in some text; Title is the word as written with an upper-case first letter.
type evWord struct {
	Title      string
	start, end int // word indexes [start, end)
}

// subword is a word split at hyphens, remembering the word it came from.
type subword struct {
	key    string
	parent int
	start  bool // the key starts a phrase of some word list (with or without a plural s)
}

func subwords(ws []word) []subword {
	out := make([]subword, 0, len(ws))
	for i, w := range ws {
		switch {
		case w.kind != wWord:
			out = append(out, subword{key: "\x00", parent: i})
		case strings.IndexByte(w.key, '-') < 0:
			out = append(out, subword{key: w.key, parent: i, start: w.fl&fPhraseStart != 0})
		default:
			for _, p := range strings.Split(w.key, "-") {
				if p != "" {
					out = append(out, subword{key: p, parent: i, start: phraseStarts[p]})
				}
			}
		}
	}
	return out
}

// sub is the sentence's words split at hyphens, made once. A sentence that holds no phrase start never needs them, so
// that is decided from the words first and the split slice is not built.
func (s *sent) sub() []subword {
	if !s.subDone {
		s.subDone = true
		s.maybe = mayStartPhrase(s.words)
		if s.maybe {
			s.sw = subwords(s.words)
		}
	}
	return s.sw
}

// mayStartPhrase reports whether some word (or some part of a hyphenated word) starts a phrase of the word lists.
func mayStartPhrase(ws []word) bool {
	for _, w := range ws {
		switch {
		case w.kind != wWord:
		case strings.IndexByte(w.key, '-') < 0:
			if w.fl&fPhraseStart != 0 {
				return true
			}
		default:
			for _, p := range strings.Split(w.key, "-") {
				if p != "" && phraseStarts[p] {
					return true
				}
			}
		}
	}
	return false
}

// find looks for a phrase of ps in the sentence; most sentences hold no phrase start at all and cost one scan.
func (s *sent) find(ps phraseSet) *evWord {
	sw := s.sub()
	if !s.maybe {
		return nil
	}
	return findEventWord(sw, s.words, s.text, ps)
}

// phraseStarts holds every first word of every phrase list, with and without a plural s.
var phraseStarts = func() map[string]bool {
	m := map[string]bool{}
	for _, ps := range []phraseSet{tier1, tier2} {
		for k := range ps.byFirst {
			m[k], m[k+"s"] = true, true
		}
	}
	return m
}()

func isPlural(got, want string) bool {
	return len(got) == len(want)+1 && got[len(want)] == 's' && got[:len(want)] == want
}

// findEventWord returns the leftmost phrase of ps in ws. A phrase matches whole words, its last word with an optional
// plural s.
func findEventWord(sw []subword, ws []word, text string, ps phraseSet) *evWord {
	for i := range sw {
		if !sw[i].start {
			continue
		}
		cands := ps.byFirst[sw[i].key]
		if k := sw[i].key; len(k) > 1 && k[len(k)-1] == 's' {
			cands = append(cands[:len(cands):len(cands)], ps.byFirst[k[:len(k)-1]]...)
		}
		for _, p := range cands {
			n := len(p.words)
			if i+n > len(sw) {
				continue
			}
			ok := true
			for k := 0; k < n && ok; k++ {
				got, want := sw[i+k].key, p.words[k]
				ok = got == want || (k == n-1 && isPlural(got, want))
			}
			if !ok {
				continue
			}
			first, last := sw[i].parent, sw[i+n-1].parent
			if first == last && strings.IndexByte(ws[first].txt, '-') >= 0 {
				return &evWord{Title: upperFirst(ws[first].txt), start: first, end: first + 1}
			}
			return &evWord{Title: upperFirst(text[ws[first].start:ws[last].end]), start: first, end: last + 1}
		}
	}
	return nil
}

// bestEventWord prefers tier 1 over tier 2.
func (s *sent) bestEventWord() *evWord {
	if w := s.find(tier1); w != nil {
		return w
	}
	return s.find(tier2)
}

// stripPrefixes returns the subject without reply and forward prefixes.
func stripPrefixes(subject string) string {
	s := strings.TrimSpace(subject)
	for {
		l := strings.ToLower(s)
		cut := false
		for _, p := range []string{"re:", "fw:", "fwd:", "aw:", "wg:", "antw:", "doorst:", "re :", "fwd :"} {
			if strings.HasPrefix(l, p) {
				s = strings.TrimSpace(s[len(p):])
				cut = true
				break
			}
		}
		if !cut {
			return s
		}
	}
}

// subjectInfo is what the rules need from a subject: its words, its event words and a title cleaned of dates.
type subjectInfo struct {
	text    string
	words   []word
	tier1   *evWord
	tier2   *evWord
	cleaned string
}

func (a *analysis) readSubject() subjectInfo {
	s := stripPrefixes(a.m.Subject)
	si := subjectInfo{text: s, words: scanWords(s)}
	sw := subwords(si.words)
	si.tier1 = findEventWord(sw, si.words, s, tier1)
	si.tier2 = findEventWord(sw, si.words, s, tier2)
	si.cleaned = a.cleanTitle(s)
	return si
}

var punctSpace = strings.NewReplacer(" ,", ",", " .", ".", " ;", ";", " :", ":", " !", "!", " ?", "?")

var titleConnectors = set(`on op at om from vanaf by uiterlijk tot until voor for van`)

// cleanTitle removes date and time phrases and the connector before each from a subject.
func (a *analysis) cleanTitle(s string) string {
	type cut struct{ start, end int }
	var cuts []cut
	for _, d := range when.Dates(s, when.Context{TZ: a.loc, Now: a.ref}) {
		cuts = append(cuts, cut{d.Start, d.End})
	}
	for _, t := range when.Times(s) {
		cuts = append(cuts, cut{t.Start, t.End})
	}
	ws := scanWords(s)
	var b strings.Builder
	for i := 0; i < len(ws); i++ {
		w := ws[i]
		in := false
		for _, c := range cuts {
			if w.start >= c.start && w.end <= c.end {
				in = true
			}
		}
		if in {
			continue
		}
		// a connector directly before a cut goes with it
		if w.kind == wWord && titleConnectors[w.key] && i+1 < len(ws) {
			next := ws[i+1]
			skip := false
			for _, c := range cuts {
				if next.start >= c.start && next.end <= c.end {
					skip = true
				}
			}
			if skip {
				continue
			}
		}
		b.WriteByte(' ')
		b.WriteString(w.txt)
	}
	out := punctSpace.Replace(strings.Join(strings.Fields(b.String()), " "))
	out = strings.Trim(out, " .,;:!?-–")
	return upperFirst(out)
}

// @file sent.go
// @description A sentence prepared for the rules: its words, with date and time phrases folded into single tokens, and the date and time items read from them (lists of days, ranges, weekly repeats, deadlines, "week of" dates, times to ignore or to arrive by).
//
// Rules 4 and 5 of the header in extract.go. Dates and times come from extract/when's matchers, run once over the whole
// message (scan.go); this file only interprets what they found.
package extract

import (
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"harbour/internal/extract/when"
)

type wkind uint8

const (
	wWord wkind = iota
	wPunct
	wDate
	wTime
)

// word is one token of a sentence. A date or time phrase is a single token of kind wDate or wTime whose item is the
// index into the sentence's dates or times.
type word struct {
	txt        string
	key        string // folded, apostrophes removed
	start, end int    // byte offsets in the sentence
	kind       wkind
	fl         wflag // classes of the word (wflags.go); zero for punctuation and date tokens
	item       int
}

// normText is the word folded with its apostrophes kept ("anna's", "can't"); the key is the same with them removed.
// Only a few rules read it, so it is made on demand rather than kept in every word.
func (w word) normText() string {
	if w.kind == wDate || w.kind == wTime {
		return "\x00"
	}
	if strings.IndexByte(w.txt, '\'') < 0 {
		return w.key
	}
	return fold(w.txt)
}

// ditem is a date item of a sentence: a day, a list of days, a range of days, or a weekly repeat.
type ditem struct {
	start, end int
	days       []time.Time // the days, ascending; for a range the first and the last
	rng        bool
	weekly     bool
	wd         int // weekday of a weekly item or of a bare weekday, Monday = 0
	bare       bool
	weekOf     bool // "week of 23 November": a week, not a day
	deadline   bool // directly after before, by, until, voor, tot ...
	fromDate   bool // directly after from, vanaf
	past       bool
	used       bool
}

func (d *ditem) first() time.Time { return d.days[0] }
func (d *ditem) last() time.Time  { return d.days[len(d.days)-1] }

// titem is a time item: a clock time or range, with what the words around it say about it.
type titem struct {
	start, end int
	from, to   int
	qual       string
	allDay     bool
	arrive     bool // by, before, "be there at": when to be there
	ignored    bool // "instead of 16:30", a price
}

type sent struct {
	idx, para int
	text      string
	words     []word
	dates     []*ditem
	times     []*titem
	kids      []string
	sw        []subword
	maybe     bool // some word starts a phrase of the word lists
	subDone   bool // maybe and sw are decided
}

// scanWords cuts s into words and single punctuation marks.
func scanWords(s string) []word {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return scanASCII(s)
	}
	out := make([]word, 0, len(s)/5+2)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.IsSpace(r) {
			i += size
			continue
		}
		start := i
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			i += size
			for i < len(s) {
				r2, s2 := utf8.DecodeRuneInString(s[i:])
				if unicode.IsLetter(r2) || unicode.IsDigit(r2) || unicode.Is(unicode.Mn, r2) {
					i += s2
					continue
				}
				if r2 == '\'' || r2 == '-' {
					r3, _ := utf8.DecodeRuneInString(s[i+s2:])
					if unicode.IsLetter(r3) || unicode.IsDigit(r3) {
						i += s2
						continue
					}
					if r2 == '\'' && i > start && s[i-1] == 's' { // parents'
						i += s2
					}
				}
				break
			}
		} else {
			i += size
		}
		txt := s[start:i]
		kind := wWord
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			kind = wPunct
		}
		norm := fold(txt)
		key := stripApostrophes(norm)
		var fl wflag
		if kind == wWord {
			fl = classify(norm, key)
		}
		out = append(out, word{txt: txt, key: key, start: start, end: i, kind: kind, fl: fl})
	}
	return out
}

var weekdayIndex = map[string]int{
	"monday": 0, "mon": 0, "maandag": 0, "tuesday": 1, "tue": 1, "tues": 1, "dinsdag": 1, "wednesday": 2, "wed": 2,
	"woensdag": 2, "woe": 2, "thursday": 3, "thu": 3, "thur": 3, "thurs": 3, "donderdag": 3, "friday": 4, "fri": 4,
	"vrijdag": 4, "saturday": 5, "sat": 5, "zaterdag": 5, "sunday": 6, "sun": 6, "zondag": 6,
}

// weekdayPlural reports whether k is a plural weekday ("wednesdays", "woensdagen") and which.
func weekdayPlural(k string) (int, bool) {
	if strings.HasSuffix(k, "s") && len(k) > 4 {
		if wd, ok := weekdayIndex[k[:len(k)-1]]; ok && len(k) > 5 {
			return wd, true
		}
	}
	if strings.HasSuffix(k, "en") {
		if wd, ok := weekdayIndex[k[:len(k)-2]]; ok && len(k) > 6 {
			return wd, true
		}
	}
	return 0, false
}

var everyWords = set(`every each elke iedere ieder`)

// tail returns the last n folded words of s (punctuation dropped).
func tail(s string, n int) []string {
	if len(s) > 96 {
		s = s[len(s)-96:]
	}
	f := strings.Fields(fold(strings.ToValidUTF8(s, "")))
	if len(f) > n {
		f = f[len(f)-n:]
	}
	for i := range f {
		f[i] = strings.Trim(f[i], ",.;:!?()\"")
	}
	return f
}

func endsWith(ws []string, phrase string) bool {
	p := strings.Fields(phrase)
	if len(p) > len(ws) {
		return false
	}
	ws = ws[len(ws)-len(p):]
	for i := range p {
		if ws[i] != p[i] {
			return false
		}
	}
	return true
}

func endsWithAny(ws []string, phrases []string) bool {
	for _, p := range phrases {
		if endsWith(ws, p) {
			return true
		}
	}
	return false
}

// prepare builds a sentence from its text and the date and time spans found in it (offsets relative to the sentence).
func (a *analysis) prepare(idx int, s sentence, raw []word, ds []when.DateSpan, ts []when.TimeSpan) *sent {
	sn := &sent{idx: idx, para: s.para, text: s.text}
	sn.dates = a.dateItems(s.text, raw, ds)
	sn.times = a.timeItems(s.text, ts)
	sn.words = mergeSpans(raw, sn)
	return sn
}

func (a *analysis) timeItems(text string, spans []when.TimeSpan) []*titem {
	var out []*titem
	for _, sp := range spans {
		it := &titem{start: sp.Start, end: sp.End, from: sp.From, to: sp.To, qual: sp.Qual, allDay: sp.AllDay}
		pre := tail(text[:sp.Start], 3)
		switch {
		case endsWith(pre, "instead of") || endsWith(pre, "in plaats van"):
			it.ignored = true
		case sp.Qual == "by" || sp.Qual == "uiterlijk" || endsWithAny(pre, arriveBefore):
			it.arrive = true
		}
		if sp.Start > 0 {
			if c, _ := utf8.DecodeLastRuneInString(text[:sp.Start]); c == '€' || c == '$' {
				it.ignored = true
			}
		}
		if rest := strings.TrimSpace(text[sp.End:]); len(rest) >= 4 && strings.EqualFold(rest[:4], "euro") {
			it.ignored = true
		}
		out = append(out, it)
	}
	return out
}

// mergeSpans folds every word that overlaps a date or time item into one token.
func mergeSpans(raw []word, sn *sent) []word {
	if len(sn.dates) == 0 && len(sn.times) == 0 {
		return raw
	}
	type span struct {
		start, end int
		kind       wkind
		item       int
	}
	var spans []span
	for i, d := range sn.dates {
		spans = append(spans, span{d.start, d.end, wDate, i})
	}
	for i, t := range sn.times {
		spans = append(spans, span{t.start, t.end, wTime, i})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	out := make([]word, 0, len(raw))
	si := 0
	for i := 0; i < len(raw); i++ {
		for si < len(spans) && spans[si].end <= raw[i].start {
			si++
		}
		if si < len(spans) && raw[i].start < spans[si].end && spans[si].start < raw[i].end {
			sp := spans[si]
			j := i
			for j+1 < len(raw) && raw[j+1].start < sp.end {
				j++
			}
			start, end := min(raw[i].start, sp.start), max(raw[j].end, sp.end)
			out = append(out, word{txt: sn.text[start:end], key: "\x00", start: start, end: end, kind: sp.kind, item: sp.item})
			si++
			i = j
			continue
		}
		out = append(out, raw[i])
	}
	return out
}

func asciiAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// scanScratch holds the working slice of scanASCII, so each sentence allocates its words once at their exact count.
var scanScratch = sync.Pool{New: func() any { s := make([]word, 0, 256); return &s }}

// scanASCII is scanWords for text of ASCII only (the common case), without the Unicode tables; it cuts exactly as the
// general path does.
func scanASCII(s string) []word {
	lower := strings.ToLower(s) // one allocation for the sentence; the words slice it
	scratch := scanScratch.Get().(*[]word)
	out := (*scratch)[:0]
	for i := 0; i < len(s); {
		c := s[i]
		if c == ' ' || c >= '\t' && c <= '\r' {
			i++
			continue
		}
		start := i
		kind := wPunct
		i++
		if asciiAlnum(c) {
			kind = wWord
			for i < len(s) {
				c2 := s[i]
				if asciiAlnum(c2) {
					i++
					continue
				}
				if (c2 == '\'' || c2 == '-') && i+1 < len(s) && asciiAlnum(s[i+1]) {
					i++
					continue
				}
				if c2 == '\'' && s[i-1] == 's' { // parents'
					i++
				}
				break
			}
		}
		norm := lower[start:i]
		key := stripApostrophes(norm)
		var fl wflag
		if kind == wWord {
			fl = classify(norm, key)
		}
		out = append(out, word{txt: s[start:i], key: key, start: start, end: i, kind: kind, fl: fl})
	}
	res := make([]word, len(out))
	copy(res, out)
	*scratch = out
	scanScratch.Put(scratch)
	return res
}

// @file scan.go
// @description Dates and Times expose the date and time matchers of the typed-entry grammar for scanning mail text.
// Used by: Dates and Times serve internal/extract, which reads mail with the same date and time matchers.
package when

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// DateSpan is one date phrase found by Dates. Start and End are byte offsets in the text, End exclusive.
type DateSpan struct {
	Start, End int
	Date       string // YYYY-MM-DD
	Weekday    int    // the weekday named in the phrase, Monday = 0; -1 when none
	Bare       bool   // only a weekday ("Wednesday", "next Wednesday"): the next such day
	DayMonth   bool   // a day and month ("13 November", "20/11", "Friday 13 November")
	Ordinal    bool   // "the 20th"
	Word       string // "today", "tonight" or ""
	Mismatch   bool   // the weekday named disagrees with the day and month
	Rolled     bool   // a day and month already past this year, read as next year
}

// TimeSpan is one clock time or range found by Times. From and To are minutes since midnight; To is -1 without an end.
// Qual is the qualifier word inside the span ("at", "om", "from", "vanaf", "van", "around", "rond", "omstreeks", "by",
// "uiterlijk") in folded form, or "".
type TimeSpan struct {
	Start, End int
	From, To   int
	Qual       string
	AllDay     bool
}

func newScanEnv(text string, c Context) *env {
	loc := c.TZ
	if loc == nil {
		loc = time.UTC
	}
	now := c.Now.In(loc)
	y, m, d := now.Date()
	return &env{text: text, tokens: tokenizeFast(text), ctx: c, today: daysFromCivil(y, int(m), d), nowMin: now.Hour()*60 + now.Minute(), view: noView}
}

// Scan is Dates and Times over one tokenization, for whole messages.
func Scan(text string, c Context) ([]DateSpan, []TimeSpan) {
	e := newScanEnv(text, c)
	return datesIn(e), timesIn(e)
}

// Dates finds the date phrases of text, left to right and without overlap, with the matchers Parse uses. A bare weekday
// directly followed by a dd-mm date ("vrijdag 27-11") is one phrase. Relative words are read against c.Now.
func Dates(text string, c Context) []DateSpan { return datesIn(newScanEnv(text, c)) }

func datesIn(e *env) []DateSpan {
	var out []DateSpan
	for i := 0; i < len(e.tokens); {
		m, ok := parseDateAt(e, i)
		if !ok {
			i++
			continue
		}
		data, end := m.data, m.end
		wd := -1
		if data.bareWd >= 0 {
			wd = data.bareWd
			if e.kind(end) == kDateNum {
				if dm, found := dateNumAt(e, end); found {
					data = dm.data
					data.mismatch = weekdayOf(data.days) != wd
					end = dm.end
				}
			}
		} else if w, found := weekdays[e.norm(i)]; found && e.kind(i) == kWord {
			wd = w
		}
		dayMonth := hasDayMonth(e, i, end)
		out = append(out, DateSpan{
			Start: e.tokens[i].start, End: e.tokens[end-1].end, Date: fmtDate(data.days), Weekday: wd,
			Bare: data.bareWd >= 0 && !dayMonth, DayMonth: dayMonth, Ordinal: data.ordinalDay != 0, Word: data.word,
			Mismatch: data.mismatch, Rolled: dayMonth && rolled(e, i, end, data.days),
		})
		i = end
	}
	return out
}

// hasDayMonth reports whether tokens from..to hold a month name or a dd/mm form.
func hasDayMonth(e *env, from, to int) bool {
	for k := from; k < to; k++ {
		if e.kind(k) == kDateNum {
			return true
		}
		if _, ok := months[e.norm(k)]; ok && e.kind(k) == kWord {
			return true
		}
	}
	return false
}

// rolled reports whether a day-month phrase without a year was moved to next year because it is already past.
func rolled(e *env, from, to, days int) bool {
	for k := from; k < to; k++ {
		if e.kind(k) == kNumber && len(e.txt(k)) == 4 {
			return false
		}
		if e.kind(k) == kDateNum && strings.Count(e.txt(k), "/")+strings.Count(e.txt(k), "-") > 1 {
			return false
		}
	}
	ty, _, _ := civilFromDays(e.today)
	y, _, _ := civilFromDays(days)
	return y > ty
}

// Times finds the clock times and time ranges of text, left to right and without overlap ("09:00", "9.00 uur",
// "from 10:00 to 11:30", "4pm", "at 5"). Durations are not returned.
func Times(text string) []TimeSpan { return timesIn(newScanEnv(text, Context{})) }

func timesIn(e *env) []TimeSpan {
	var out []TimeSpan
	for i := 0; i < len(e.tokens); {
		c, ok := timeAt(e, i)
		if !ok {
			i++
			continue
		}
		span := TimeSpan{Start: e.tokens[c.start].start, End: e.tokens[c.end-1].end, From: c.data.start, To: c.data.end, AllDay: c.data.allDay}
		if _, hasQ := timeQualifiers[e.norm(i)]; hasQ {
			span.Qual = e.norm(i)
		}
		out = append(out, span)
		i = c.end
	}
	return out
}

// isSkipRune is what the tokenizer's pattern leaves between tokens: white space, separators and the byte order mark.
func isSkipRune(r rune) bool {
	switch r {
	case '\t', '\n', '\f', '\r', ' ', '\v', 0xFEFF:
		return true
	}
	return r > 0x7f && unicode.Is(unicode.Z, r)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// digitsAt counts up to max ASCII digits at s[i:].
func digitsAt(s string, i, max int) int {
	n := 0
	for n < max && i+n < len(s) && isDigit(s[i+n]) {
		n++
	}
	return n
}

func lowerAt(s string, i int) byte {
	if i < len(s) {
		return s[i] | 0x20
	}
	return 0
}

// digitToken matches the digit alternatives of tokenPattern in their order and returns the length and kind.
func digitToken(s string, i int) (int, tokKind) {
	d := digitsAt(s, i, 3)
	// 1: dd/mm[/yyyy]
	for n := min(d, 2); n >= 1; n-- {
		p := i + n
		if p < len(s) && (s[p] == '/' || s[p] == '-') {
			for m := min(digitsAt(s, p+1, 3), 2); m >= 1; m-- {
				q := p + 1 + m
				if q < len(s) && (s[q] == '/' || s[q] == '-') && digitsAt(s, q+1, 4) == 4 {
					return q + 5 - i, kDateNum
				}
				return q - i, kDateNum
			}
		}
	}
	// 2: 4pm, 4:45pm
	for n := min(d, 2); n >= 1; n-- {
		p := i + n
		if p+2 < len(s) && (s[p] == ':' || s[p] == '.') && digitsAt(s, p+1, 3) >= 2 {
			if q := p + 3; (lowerAt(s, q) == 'a' || lowerAt(s, q) == 'p') && lowerAt(s, q+1) == 'm' {
				return q + 2 - i, kTime
			}
		}
		if (lowerAt(s, p) == 'a' || lowerAt(s, p) == 'p') && lowerAt(s, p+1) == 'm' {
			return p + 2 - i, kTime
		}
	}
	// 3: 16:45, 16.45
	for n := min(d, 2); n >= 1; n-- {
		p := i + n
		if p < len(s) && (s[p] == ':' || s[p] == '.') && digitsAt(s, p+1, 3) >= 2 {
			return p + 3 - i, kTime
		}
	}
	// 4: 16u
	for n := min(d, 2); n >= 1; n-- {
		if lowerAt(s, i+n) == 'u' {
			return n + 1, kTime
		}
	}
	// 5: 20th
	for n := min(d, 2); n >= 1; n-- {
		p := i + n
		a, b := lowerAt(s, p), lowerAt(s, p+1)
		if (a == 's' && b == 't') || (a == 'n' && b == 'd') || (a == 'r' && b == 'd') || (a == 't' && b == 'h') {
			return n + 2, kOrdinal
		}
	}
	// 6: any number
	n := 0
	for i+n < len(s) && isDigit(s[i+n]) {
		n++
	}
	return n, kNumber
}

// wordToken matches the word alternative: letters and marks, apostrophe groups, then hyphen groups.
func wordToken(s string, i int) int {
	_, size := utf8.DecodeRuneInString(s[i:])
	p := i + size
	for p < len(s) {
		r, sz := utf8.DecodeRuneInString(s[p:])
		if !unicode.IsLetter(r) && !unicode.Is(unicode.M, r) {
			break
		}
		p += sz
	}
	for p < len(s) {
		r, sz := utf8.DecodeRuneInString(s[p:])
		if r != '\'' && r != '’' {
			break
		}
		q := p + sz
		letters := 0
		for q < len(s) {
			l, ls := utf8.DecodeRuneInString(s[q:])
			if !unicode.IsLetter(l) {
				break
			}
			q += ls
			letters++
		}
		if letters == 0 {
			break
		}
		p = q
	}
	for p < len(s) && s[p] == '-' {
		l, ls := utf8.DecodeRuneInString(s[p+1:])
		if p+1 >= len(s) || !unicode.IsLetter(l) {
			break
		}
		q := p + 1 + ls
		for q < len(s) {
			r, sz := utf8.DecodeRuneInString(s[q:])
			if !unicode.IsLetter(r) && !unicode.Is(unicode.M, r) {
				break
			}
			q += sz
		}
		p = q
	}
	return p - i
}

// tokenizeFast cuts text into the same tokens as tokenize, by hand: the pattern is slow on long texts (a 200 KiB mail),
// and Dates and Times are run over whole messages. scan_test.go checks the two against each other.
func tokenizeFast(text string) []token {
	out := make([]token, 0, len(text)/4+1)
	for i := 0; i < len(text); {
		c := text[i]
		var n int
		var kind tokKind
		switch {
		case isDigit(c):
			n, kind = digitToken(text, i)
		case c < utf8.RuneSelf:
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v' {
				i++
				continue
			}
			if c|0x20 >= 'a' && c|0x20 <= 'z' {
				n, kind = wordToken(text, i), kWord
			} else {
				n, kind = 1, kPunct
			}
		default:
			r, size := utf8.DecodeRuneInString(text[i:])
			switch {
			case isSkipRune(r):
				i += size
				continue
			case unicode.IsLetter(r):
				n, kind = wordToken(text, i), kWord
			default:
				n, kind = size, kPunct
			}
		}
		t := text[i : i+n]
		out = append(out, token{text: t, norm: foldFast(t), start: i, end: i + n, kind: kind})
		i += n
	}
	return out
}

// foldFast is fold with a shortcut for plain ASCII, which most tokens are.
func foldFast(t string) string {
	lower := true
	for i := 0; i < len(t); i++ {
		c := t[i]
		if c >= utf8.RuneSelf {
			return fold(t)
		}
		if c >= 'A' && c <= 'Z' {
			lower = false
		}
	}
	if lower {
		return t
	}
	return strings.ToLower(t)
}

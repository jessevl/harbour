// tokenize.go: splits an entry line into tokens with UTF-8 byte offsets (utf16.go converts them to UTF-16 at the end).
// The pattern is the same as frontend/src/lib/when/tokenize.ts, so both sides cut the same pieces: dd/mm dates, clock
// forms, ordinals, numbers, words (with 's possessives and inner hyphens), then any other single character.

package when

import (
	"regexp"
	"strings"
)

type tokKind int

const (
	kWord tokKind = iota
	kNumber
	kTime
	kDateNum
	kOrdinal
	kPunct
)

type token struct {
	text, norm string
	start, end int
	kind       tokKind
}

var tokenKinds = []tokKind{kDateNum, kTime, kTime, kTime, kOrdinal, kNumber, kWord, kPunct}

var tokenPattern = regexp.MustCompile(`(\d{1,2}[/-]\d{1,2}(?:[/-]\d{4})?)|(\d{1,2}(?:[:.]\d{2})?[aApP][mM])|(\d{1,2}[:.]\d{2})|(\d{1,2}[uU])|` +
	`(\d{1,2}(?:[sS][tT]|[nN][dD]|[rR][dD]|[tT][hH]))|(\d+)|` +
	`(\p{L}[\p{L}\p{M}]*(?:['\x{2019}]\p{L}+)*(?:-\p{L}[\p{L}\p{M}]*)*)|([^\s\p{Z}\x{0B}\x{FEFF}])`)

// foldTable maps the accented letters of Dutch and its neighbours to their base letter (NFD with marks removed, in the
// TypeScript twin).
var foldTable = func() map[rune]rune {
	m := map[rune]rune{}
	for base, letters := range map[rune]string{
		'a': "àáâãäåāăą", 'c': "çćĉċč", 'e': "èéêëēĕėęě", 'i': "ìíîïĩīĭįı", 'n': "ñńņň", 'o': "òóôõöøōŏő",
		's': "śŝşš", 'u': "ùúûüũūŭůűų", 'y': "ýÿŷ", 'z': "źżž", 'g': "ĝğġģ", 'l': "ĺļľ", 'r': "ŕŗř", 't': "ţť", 'd': "ď",
	} {
		for _, r := range letters {
			m[r] = base
		}
	}
	return m
}()

func fold(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '’' || r == '‘' || r == 'ʼ':
			b.WriteByte('\'')
		case r >= 0x300 && r <= 0x36f:
			// combining mark: dropped
		default:
			if base, ok := foldTable[r]; ok {
				r = base
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func tokenize(text string) []token {
	all := tokenPattern.FindAllStringSubmatchIndex(text, -1)
	out := make([]token, 0, len(all))
	for _, m := range all {
		group := 1
		for m[2*group] < 0 {
			group++
		}
		out = append(out, token{text: text[m[0]:m[1]], norm: fold(text[m[0]:m[1]]), start: m[0], end: m[1], kind: tokenKinds[group-1]})
	}
	return out
}

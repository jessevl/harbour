// @file fold.go
// @description Text helpers shared by the extraction rules: folding words (lower case, no accents, no apostrophes), the first-word synonyms, civil-date arithmetic on UTC midnights and wall-clock formatting.
//
// Folding mirrors extract/when (accents of Dutch and its neighbours map to their base letter) so a word means the same
// to the date matchers and to the rules around them.
package extract

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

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

// fold lower-cases s and removes accents; apostrophes stay as '.
func fold(s string) string {
	ascii, lower := true, true
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= utf8.RuneSelf {
			ascii = false
			break
		} else if c >= 'A' && c <= 'Z' {
			lower = false
		}
	}
	if ascii {
		if lower {
			return s
		}
		return strings.ToLower(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '’' || r == '‘' || r == 'ʼ':
			b.WriteByte('\'')
		case r >= 0x300 && r <= 0x36f:
		default:
			r = unicode.ToLower(r)
			if base, ok := foldTable[r]; ok {
				r = base
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// key is fold without apostrophes: the form words are compared in.
func key(s string) string { return stripApostrophes(fold(s)) }

func stripApostrophes(folded string) string {
	if strings.IndexByte(folded, '\x27') < 0 {
		return folded
	}
	return strings.ReplaceAll(folded, "'", "")
}

func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 || r == utf8.RuneError || !unicode.IsLetter(r) {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

func isUpper(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r)
}

// synonyms maps the first word of a Dutch event title to the English word its twin starts with, so "Sportdag" and an
// existing "Sports day" are the same thing.
var synonyms = map[string]string{
	"voetbal": "football", "voetbaltraining": "football", "zwemmen": "swimming", "zwemles": "swimming",
	"sportdag": "sports", "tandarts": "dentist", "kapper": "haircut", "dierenarts": "vet", "ouderavond": "parents",
	"schoolreisje": "school", "schoolreis": "school", "feestje": "party", "kinderfeestje": "party",
	"verjaardagsfeestje": "party", "wedstrijd": "match", "toernooi": "tournament",
}

// firstWord is the first word of a title, folded, through the synonyms.
func firstWord(title string) string {
	f := strings.Fields(title)
	if len(f) == 0 {
		return ""
	}
	w := key(f[0])
	if s, ok := synonyms[w]; ok {
		return s
	}
	return w
}

const (
	dateLayout = "2006-01-02"
	wallLayout = "2006-01-02T15:04:05"
)

// day is a civil date held as UTC midnight so date arithmetic needs no zone.
func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse(dateLayout, s)
	return t, err == nil
}

func fmtDay(t time.Time) string { return t.Format(dateLayout) }

// wall is a date plus minutes since midnight as a wall-clock string.
func wall(d time.Time, minutes int) string {
	return d.Add(time.Duration(minutes) * time.Minute).Format(wallLayout)
}

func ptr[T any](v T) *T { return &v }

func hhmm(minutes int) string {
	return time.Date(2000, 1, 1, minutes/60, minutes%60, 0, 0, time.UTC).Format("15:04")
}

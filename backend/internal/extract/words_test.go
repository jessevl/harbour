// words_test.go: every entry of the word lists is lower case and unique, and the lists compile to usable phrases.

package extract

import (
	"strings"
	"testing"
)

func TestWordListsAreLowerCaseAndUnique(t *testing.T) {
	lists := map[string][]string{
		"tier1": tier1Words, "tier2": tier2Words, "closure": closureWords, "deadline": deadlineWords, "arrive before": arriveBefore,
	}
	for name, list := range lists {
		seen := map[string]bool{}
		for _, w := range list {
			if w != strings.ToLower(w) || w != strings.TrimSpace(w) || w == "" {
				t.Errorf("%s: %q is not lower case and trimmed", name, w)
			}
			if seen[w] {
				t.Errorf("%s: %q twice", name, w)
			}
			seen[w] = true
		}
	}
	// an event word is either tier 1 or tier 2, never both
	tier1Set := map[string]bool{}
	for _, w := range tier1Words {
		tier1Set[w] = true
	}
	for _, w := range tier2Words {
		if tier1Set[w] {
			t.Errorf("%q is in both tiers", w)
		}
	}
	for name, set := range map[string]map[string]bool{
		"driveVerbs": driveVerbs, "negations": negations, "placeStops": placeStops,
		"months": monthWords, "weekdays": weekdayWords, "automated": automatedLocalParts,
	} {
		for w := range set {
			if w != strings.ToLower(w) {
				t.Errorf("%s: %q is not lower case", name, w)
			}
		}
	}
	count := func(ps phraseSet) int {
		n := 0
		for _, b := range ps.byFirst {
			n += len(b)
		}
		return n
	}
	if count(tier1) != len(tier1Words) || count(tier2) != len(tier2Words) {
		t.Error("a list did not compile")
	}
}

func TestEventWordsMatchWholeWordsWithOptionalPlural(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"We have a minitoernooi on Saturday", ""},
		{"The tournaments start at nine", "Tournaments"},
		{"Op vrijdag is de Sint-musical", "Sint-musical"},
		{"a parents' evening at 19:30", "Parents' evening"},
		{"swimming lesson on Monday", "Swimming lesson"},
		{"football match and a football", "Football match"},
		{"nothing to see", ""},
	} {
		s := &sent{text: c.text, words: scanWords(c.text)}
		w := s.bestEventWord()
		got := ""
		if w != nil {
			got = w.Title
		}
		if got != c.want {
			t.Errorf("%q: event word %q, want %q", c.text, got, c.want)
		}
	}
}

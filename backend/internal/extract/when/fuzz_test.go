// fuzz_test.go: native fuzzing. Whatever the input, spans stay inside the text, are ordered, do not overlap, and quote
// the input; the parser never panics. The seeds are the vector inputs.

package when

import (
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func FuzzParse(f *testing.F) {
	vecs, ctx := loadVectors(f)
	for _, c := range vecs.Cases {
		f.Add(c.Input)
	}
	f.Add("🎂 Cake Nina sunday\xff at \xc3")
	f.Fuzz(func(t *testing.T, text string) {
		got := Parse(text, ctx)
		var units []uint16
		if utf8.ValidString(text) {
			units = utf16.Encode([]rune(text))
		}
		prev := 0
		for _, s := range got.Spans {
			if s.Start < prev || s.End <= s.Start {
				t.Fatalf("span out of order or empty: %+v after %d in %q", s, prev, text)
			}
			if units != nil {
				if s.End > len(units) {
					t.Fatalf("span past the end: %+v in %q", s, text)
				}
				if string(utf16.Decode(units[s.Start:s.End])) != s.Text {
					t.Fatalf("span text %q is not the input slice in %q", s.Text, text)
				}
			}
			prev = s.End
		}
	})
}

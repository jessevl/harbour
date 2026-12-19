// fuzz_test.go: FuzzFind (no panic, every evidence is a sentence of the cleaned input, no finding for a day before the message).

package extract

import (
	"strings"
	"sync"
	"testing"
)

var (
	vectorsOnce sync.Once
	vectorsData vectorFile
)

func cachedVectors(tb testing.TB) vectorFile {
	vectorsOnce.Do(func() { vectorsData = loadVectors(tb) })
	return vectorsData
}

// collapse is the text evidence is cut from: cleaned, with runs of white space as one space.
func collapse(s string) string { return strings.Join(strings.Fields(cleanText(s)), " ") }

func FuzzFind(f *testing.F) {
	v := cachedVectors(f)
	for _, c := range v.Cases {
		for _, m := range c.Messages {
			f.Add(m.Subject, m.Text, uint8(len(m.From.Address)))
		}
	}
	f.Add("", "On the 31st of 2 and 30 februari at 25:99 from to until -- \n> \n- \n", uint8(1))
	f.Add("Re: Re: Fwd:", "Op woensdagen en 11 en 25 november om 9.00 uur vanaf tot en met", uint8(2))
	senders := []string{"info@rozenhoek.example", "mila@example.org", "jelle@example.org", "wil@example.org", "amber@example.org", "x@y.example"}
	f.Fuzz(func(t *testing.T, subject, text string, who uint8) {
		cx := v.Context
		m := msg("m1", senders[int(who)%len(senders)], "2026-11-09T08:12:00+01:00", subject, text)
		m.To = []string{"jelle@example.org", "wil@example.org"}
		fs := Find(m, cx)
		_, _ = Thread([]Message{m, m}, cx)
		clean := collapse(text)
		ref := "2026-11-09"
		for _, f := range fs {
			if f.Evidence != "" && !strings.Contains(clean, f.Evidence) {
				t.Fatalf("evidence %q is not in the cleaned text %q", f.Evidence, clean)
			}
			if f.Confidence < 0.6 || f.Confidence > 1 {
				t.Fatalf("confidence %v", f.Confidence)
			}
			var dates []string
			switch f.Kind {
			case KindEvent:
				if len(f.Event.Start) < 10 {
					t.Fatalf("start %q", f.Event.Start)
				}
				dates = append(dates, f.Event.Start[:10])
			}
			for _, d := range dates {
				if d < ref {
					t.Fatalf("%s finding for %s, before %s: %+v", f.Kind, d, ref, f)
				}
			}
		}
	})
}

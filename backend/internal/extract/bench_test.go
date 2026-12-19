// bench_test.go: the benchmarks and their budgets: the school letter under 2 ms, a 200 KiB newsletter under 20 ms, and the worst case of 200 KiB of announcements.

package extract

import (
	"strings"
	"testing"
)

// BenchmarkFindH2Letter is the budget row "the school letter": under 2 ms.
func BenchmarkFindH2Letter(b *testing.B) {
	v := cachedVectors(b)
	var m Message
	for _, c := range v.Cases {
		if c.Name == "h2-sports-day" {
			m = c.Messages[0]
		}
	}
	if m.ID == "" {
		b.Fatal("no h2 letter")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(Find(m, v.Context)) != 1 {
			b.Fatal("the letter does not give its three findings")
		}
	}
}

// newsletterProse is school news without dates: the bulk of a long newsletter.
const newsletterProse = "This month the children in group 4 have been reading about the sea, and they made a big drawing of a whale that now hangs in the hall. " +
	"The parents who help in the library said it was very busy. Please remember that the playground is shared with the neighbours, so we ask everyone to keep the noise down after school. " +
	"The school garden has new tomato plants and the children water them every day. Thank you to everyone who brought compost, soil and old tools. We are also looking for a few spare buckets.\n\n" +
	"Het was een drukke maand op school. De kinderen van groep 7 hebben een werkstuk gemaakt over de ruimte, en de kinderen uit de onderbouw hebben liedjes geleerd voor de ouders. " +
	"Wij zijn blij met alle hulp van de ouders in de bibliotheek en op het schoolplein. Het team wil iedereen hartelijk bedanken voor de goede samenwerking.\n\n"

// newsletterDated is one paragraph of announcements: dates, times, places, bring lists and sign-ups.
const newsletterDated = "On Friday 20 November group 5 has its sports day at Sports park West. We start at 09:00 and finish around 14:30. Children need a packed lunch, a water bottle and a spare pair of socks. " +
	"The library is open on Wednesdays from 10:00 to 11:30, and the school is closed on Monday 21 December. Please sign up before Friday 27 November if you can help. " +
	"Er is een ouderavond op woensdag 25 november om 19.30 uur en de studiedag is op vrijdag 4 december. Wilt u uw kind uiterlijk 8.45 uur brengen?\n\n"

// newsletter is 200 KiB of prose blocks with one paragraph of announcements after each proseBlocks of them.
func newsletter(proseBlocks int) string {
	var b strings.Builder
	b.WriteString("Dear parents,\n\n")
	for b.Len() < 200<<10 {
		for i := 0; i < proseBlocks; i++ {
			b.WriteString(newsletterProse)
		}
		b.WriteString(newsletterDated)
	}
	return b.String()[:200<<10]
}

func benchmarkNewsletter(b *testing.B, proseBlocks int) {
	cx := cachedVectors(b).Context
	text := newsletter(proseBlocks)
	m := msg("m1", "info@rozenhoek.example", "2026-11-09T08:12:00+01:00", "Newsletter November", text)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(Find(m, cx)) == 0 {
			b.Fatal("nothing found")
		}
	}
}

// BenchmarkFindNewsletter200K is the budget row "a 200 KiB newsletter": under 20 ms. One paragraph of announcements to
// four of prose, from a sender that is not automated, so every sentence is read.
func BenchmarkFindNewsletter200K(b *testing.B) { benchmarkNewsletter(b, 4) }

// BenchmarkFindDense200K is the worst case: announcements in every paragraph.
func BenchmarkFindDense200K(b *testing.B) { benchmarkNewsletter(b, 0) }

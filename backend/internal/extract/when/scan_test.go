// scan_test.go: table tests of Dates and Times, and a check of the hand-written tokenizer behind them against the pattern Parse uses.

package when

import (
	"strings"
	"testing"
	"time"
)

// TestTokenizeFastMatchesPattern checks the hand-written tokenizer behind Dates and Times against the pattern Parse uses,
// on the pieces dates and times are made of, shuffled.
func TestTokenizeFastMatchesPattern(t *testing.T) {
	pieces := []string{"1", "12", "123", "1234", "20", ":", ".", "/", "-", "'", "\u2019", " ", "  ", "\t", "\n", "\u00a0", "\ufeff", "\v", "u", "U", "p", "m",
		"pm", "AM", "a", "st", "nd", "rd", "th", "TH", "s", "é", "e\u0301", "\u0301", "Nina", "O'Neil", "Sint-musical", "x-", "-y", "uur", "kwart", "uit",
		"ß", "日本", "_", "€", "\x00", "\xff", "\u2028", "9.30", "9:30pm", "27-11", "20/11/2026", "13th", "at", "om", "half", "vijf"}
	state := uint64(0x9e3779b97f4a7c15)
	next := func() int {
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		return int(state >> 33)
	}
	for n := 0; n < 40000; n++ {
		var b strings.Builder
		for k := next()%9 + 1; k > 0; k-- {
			b.WriteString(pieces[next()%len(pieces)])
		}
		s := b.String()
		want, got := tokenize(s), tokenizeFast(s)
		if len(want) != len(got) {
			t.Fatalf("%q: %d tokens, pattern gives %d\n got  %v\n want %v", s, len(got), len(want), got, want)
		}
		for i := range want {
			if want[i] != got[i] {
				t.Fatalf("%q: token %d is %+v, pattern gives %+v", s, i, got[i], want[i])
			}
		}
	}
}

func TestDatesAndTimes(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	ctx := Context{TZ: loc, Now: time.Date(2026, 11, 16, 9, 0, 0, 0, loc)}
	text := "Op vrijdag 27-11 en vrijdag 13 november, next Wednesday, the 18th, 20/11 en 3 januari. Om 9.00 uur, from 10:00 to 11:30, 4pm, at 5, all day."
	var got []string
	for _, d := range Dates(text, ctx) {
		got = append(got, text[d.Start:d.End]+"="+d.Date)
	}
	want := []string{"vrijdag 27-11=2026-11-27", "vrijdag 13 november=2027-11-13", "next Wednesday=2026-11-25", "the 18th=2026-11-18", "20/11=2026-11-20", "3 januari=2027-01-03"}
	if strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Errorf("dates\n got  %q\n want %q", got, want)
	}
	ds := Dates(text, ctx)
	if !ds[1].Rolled || !ds[1].Mismatch || ds[1].Weekday != 4 || !ds[0].DayMonth || ds[0].Mismatch || ds[2].Bare != true || ds[2].Weekday != 2 || !ds[3].Ordinal {
		t.Errorf("flags: %+v", ds)
	}
	var times []string
	for _, s := range Times(text) {
		times = append(times, text[s.Start:s.End])
	}
	wantTimes := []string{"Om 9.00", "from 10:00 to 11:30", "4pm", "at 5", "all day"}
	if strings.Join(times, "; ") != strings.Join(wantTimes, "; ") {
		t.Errorf("times\n got  %q\n want %q", times, wantTimes)
	}
	ts := Times(text)
	if ts[0].From != 540 || ts[0].To != -1 || ts[0].Qual != "om" || ts[1].From != 600 || ts[1].To != 690 || ts[1].Qual != "from" || ts[3].From != 17*60 || !ts[4].AllDay {
		t.Errorf("time fields: %+v", ts)
	}
}

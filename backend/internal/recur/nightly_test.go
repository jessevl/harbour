//go:build nightly

// @file nightly_test.go
// @description Twenty years of daily, weekly, monthly and yearly rules in three zones, each instance checked against an independent time.Date-plus-fix reference.
// Used by: go test -tags nightly (the nightly workflow).
package recur

import (
	"fmt"
	"testing"
	"time"

	"harbour/internal/contentline"
)

// refResolve is the reference: Go's time.Date, fixed up for the two DST edges (one-hour changes in all three zones).
func refResolve(y int, mo time.Month, d, h, mi int, loc *time.Location) time.Time {
	t := time.Date(y, mo, d, h, mi, 0, 0, loc)
	if t.Hour() != h || t.Minute() != mi || t.Day() != d { // a gap: the RFC wants the offset before it, which reads one hour later on the clock
		for _, c := range []time.Time{t, t.Add(time.Hour), t.Add(-time.Hour)} {
			if c.Hour() == (h+1)%24 && c.Minute() == mi && c.Day() == d {
				return c
			}
		}
	}
	if e := t.Add(-time.Hour); e.Hour() == h && e.Minute() == mi && e.Day() == d { // an overlap: the first occurrence
		return e
	}
	return t
}

type civil struct {
	y int
	m time.Month
	d int
}

func nthSunday(y int, m time.Month, n int) civil { // n < 0 counts from the end
	if n > 0 {
		first := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
		d := 1 + (7-int(first.Weekday()))%7 + (n-1)*7
		return civil{y, m, d}
	}
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
	return civil{y, m, last.Day() - int(last.Weekday())}
}

func TestTwentyYears(t *testing.T) {
	const first, last = 2026, 2046
	type kind struct {
		name, rule string
		dates      func(firstSunday civil) []civil
	}
	kinds := []kind{
		{"daily", "FREQ=DAILY", func(s civil) []civil {
			var out []civil
			for d := time.Date(s.y, s.m, s.d, 0, 0, 0, 0, time.UTC); d.Year() <= last; d = d.AddDate(0, 0, 1) {
				out = append(out, civil{d.Year(), d.Month(), d.Day()})
			}
			return out
		}},
		{"weekly Sunday", "FREQ=WEEKLY;BYDAY=SU", func(s civil) []civil {
			var out []civil
			for d := time.Date(s.y, s.m, s.d, 0, 0, 0, 0, time.UTC); d.Year() <= last; d = d.AddDate(0, 0, 7) {
				out = append(out, civil{d.Year(), d.Month(), d.Day()})
			}
			return out
		}},
		{"monthly first Sunday", "FREQ=MONTHLY;BYDAY=1SU", func(civil) []civil {
			var out []civil
			for y := first; y <= last; y++ {
				for m := time.January; m <= time.December; m++ {
					if c := nthSunday(y, m, 1); y > first || m >= time.January {
						out = append(out, c)
					}
				}
			}
			return out
		}},
		{"yearly last Sunday of March", "FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU", func(civil) []civil {
			var out []civil
			for y := first; y <= last; y++ {
				out = append(out, nthSunday(y, time.March, -1))
			}
			return out
		}},
		{"yearly first Sunday of November", "FREQ=YEARLY;BYMONTH=11;BYDAY=1SU", func(civil) []civil {
			var out []civil
			for y := first; y <= last; y++ {
				out = append(out, nthSunday(y, time.November, 1))
			}
			return out
		}},
		{"yearly first Sunday of April and October", "FREQ=YEARLY;BYMONTH=4,10;BYDAY=1SU", func(civil) []civil {
			var out []civil
			for y := first; y <= last; y++ {
				out = append(out, nthSunday(y, time.April, 1), nthSunday(y, time.October, 1))
			}
			return out
		}},
	}
	// The first Sunday of January 2026 is the 4th.
	start := civil{2026, time.January, 4}
	for _, zone := range []string{"Europe/Amsterdam", "America/New_York", "Australia/Sydney"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		for _, hm := range [][2]int{{1, 30}, {2, 30}, {3, 0}} {
			for _, k := range kinds {
				name := fmt.Sprintf("%s %s %02d:%02d", zone, k.name, hm[0], hm[1])
				t.Run(name, func(t *testing.T) {
					body := fmt.Sprintf("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:n\r\nDTSTART;TZID=%s:%04d%02d%02dT%02d%02d00\r\nDURATION:PT30M\r\nRRULE:%s\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
						zone, start.y, start.m, start.d, hm[0], hm[1], k.rule)
					root, err := contentline.Parse([]byte(body))
					if err != nil {
						t.Fatal(err)
					}
					got, err := Expand(root, Options{
						From: time.Date(2026, 1, 1, 0, 0, 0, 0, loc), To: time.Date(last+1, 1, 1, 0, 0, 0, 0, loc),
						Display: loc, MaxInstances: 20000,
					})
					if err != nil {
						t.Fatal(err)
					}
					var want []time.Time
					for _, c := range k.dates(start) {
						want = append(want, refResolve(c.y, c.m, c.d, hm[0], hm[1], loc))
					}
					for len(want) > 0 && want[0].Before(refResolve(start.y, start.m, start.d, hm[0], hm[1], loc)) {
						want = want[1:]
					}
					// DTSTART is always the first instance, even when it does not match the rule.
					if first := refResolve(start.y, start.m, start.d, hm[0], hm[1], loc); len(want) == 0 || !want[0].Equal(first) {
						want = append([]time.Time{first}, want...)
					}
					if len(got) != len(want) {
						t.Fatalf("got %d instances, want %d", len(got), len(want))
					}
					for i := range want {
						if !got[i].Start.Equal(want[i]) {
							t.Fatalf("instance %d: got %s, want %s", i, got[i].Start.Format(time.RFC3339), want[i].Format(time.RFC3339))
						}
					}
				})
			}
		}
	}
}

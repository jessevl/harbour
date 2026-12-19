// @file bench_test.go
// @description Benchmark of the seed week (23 events) and a check that expansion does not allocate per instance.
// Used by: go test -bench (budget: under 5 ms for the week).
package recur

import (
	"fmt"
	"testing"
	"time"

	"harbour/internal/contentline"
)

// weekFixture is a household week of the size and mix of the seed week: 23 objects, weekly football and swim, school
// runs on workdays, a monthly meeting, all-day items, one-off appointments and series with moved or cancelled days.
func weekFixture(t testing.TB) []*contentline.Component {
	z := "TZID=Europe/Amsterdam"
	var bodies []string
	add := func(format string, args ...any) {
		bodies = append(bodies, fmt.Sprintf("BEGIN:VEVENT\nUID:e%d\nDTSTAMP:20261101T090000Z\n", len(bodies))+fmt.Sprintf(format, args...)+"\nEND:VEVENT")
	}
	days := []string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}
	for i := 0; i < 7; i++ { // weekly series, one per weekday, started in 2025
		add("DTSTART;%s:2025090%dT164500\nDTEND;%s:2025090%dT181500\nRRULE:FREQ=WEEKLY;BYDAY=%s\nSUMMARY:Practice %d", z, i+1, z, i+1, days[i], i)
	}
	for i := 0; i < 3; i++ { // school runs, workdays
		add("DTSTART;%s:20250901T08%02d00\nDTEND;%s:20250901T09%02d00\nRRULE:FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR\nSUMMARY:School run %d", z, i*10, z, i*10, i)
	}
	add("DTSTART;%s:20250106T193000\nDTEND;%s:20250106T210000\nRRULE:FREQ=MONTHLY;BYDAY=1MO\nSUMMARY:Board", z, z)
	add("DTSTART;%s:20250105T100000\nDTEND;%s:20250105T110000\nRRULE:FREQ=DAILY;INTERVAL=2\nSUMMARY:Plants", z, z)
	add("DTSTART:20250901T070000Z\nDTEND:20250901T073000Z\nRRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE\nSUMMARY:UTC stand-up")
	for i := 0; i < 3; i++ { // all-day items
		add("DTSTART;VALUE=DATE:2026110%d\nDTEND;VALUE=DATE:2026110%d\nSUMMARY:Day %d", 2+i, 3+i, i)
	}
	for i := 0; i < 5; i++ { // one-offs
		add("DTSTART;%s:2026110%dT140000\nDTEND;%s:2026110%dT150000\nSUMMARY:Appointment %d", z, 3+i, z, 3+i, i)
	}
	add("DTSTART;%s:20250903T164500\nDTEND;%s:20250903T181500\nRRULE:FREQ=WEEKLY;BYDAY=WE\nEXDATE;%s:20261104T164500\nSUMMARY:Football with a day off", z, z, z)
	// A series with a moved day, as phones write them: master and override in one object.
	add("DTSTART;%s:20250903T164500\nDTEND;%s:20250903T181500\nRRULE:FREQ=WEEKLY;BYDAY=WE\nSUMMARY:Football with a move", z, z)
	if len(bodies) != 23 {
		t.Fatalf("fixture has %d events, want 23", len(bodies))
	}
	var out []*contentline.Component
	for i, b := range bodies {
		if i == len(bodies)-1 {
			b += "\nBEGIN:VEVENT\nUID:e" + fmt.Sprint(i) + "\nDTSTAMP:20261101T090000Z\nRECURRENCE-ID;" + z + ":20261104T164500\nDTSTART;" + z + ":20261105T170000\nDTEND;" + z + ":20261105T183000\nSUMMARY:Moved\nEND:VEVENT"
		}
		out = append(out, ics(t, b))
	}
	return out
}

func expandWeek(roots []*contentline.Component, opt Options) (n int) {
	for _, r := range roots {
		got, err := Expand(r, opt)
		if err != nil {
			panic(err)
		}
		n += len(got)
	}
	return n
}

func TestWeekFixture(t *testing.T) {
	ams := loc(t, "Europe/Amsterdam")
	roots := weekFixture(t)
	opt := Options{From: time.Date(2026, 11, 2, 0, 0, 0, 0, ams), To: time.Date(2026, 11, 9, 0, 0, 0, 0, ams), Display: ams}
	if n := expandWeek(roots, opt); n < 30 {
		t.Errorf("the week has %d instances, expected a busy week", n)
	}
	start := time.Now()
	expandWeek(roots, opt)
	if d := time.Since(start); d > 5*time.Millisecond {
		t.Logf("one week took %v (budget 5 ms; the benchmark is the check)", d)
	}
}

func BenchmarkExpandWeek(b *testing.B) {
	ams := loc(b, "Europe/Amsterdam")
	roots := weekFixture(b)
	opt := Options{From: time.Date(2026, 11, 2, 0, 0, 0, 0, ams), To: time.Date(2026, 11, 9, 0, 0, 0, 0, ams), Display: ams}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		expandWeek(roots, opt)
	}
}

// TestNoPerInstanceAllocations expands a daily rule over 14 and over 700 days: fifty times the instances must not
// cost fifty times the allocations (the result slice grows by doubling and rrule-go rebuilds per year, nothing more).
func TestNoPerInstanceAllocations(t *testing.T) {
	ams := loc(t, "Europe/Amsterdam")
	root := ics(t, "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20260101T090000\nDURATION:PT1H\nRRULE:FREQ=DAILY\nEND:VEVENT")
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, ams)
	run := func(days int) float64 {
		opt := Options{From: from, To: from.AddDate(0, 0, days), Display: ams, MaxInstances: 5000}
		return testing.AllocsPerRun(5, func() {
			if _, err := Expand(root, opt); err != nil {
				t.Fatal(err)
			}
		})
	}
	short, long := run(14), run(700)
	t.Logf("allocations: %v for 14 days, %v for 700 days", short, long)
	if long-short > 50 {
		t.Errorf("allocations grow with instances: %v vs %v", short, long)
	}
}

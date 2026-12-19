// @file bench_test.go
// @description Benchmarks of the hot queries on the seed household (the vectors' base): the seed week must build in under 2 ms. The tests next to them fail when a budget is exceeded by a wide margin.
// Used by: go test -bench, make bench.
package engine

import (
	"testing"
	"time"

	"harbour/internal/care/model"
)

func seed(tb testing.TB) *Inputs {
	in := fresh(tb)
	in.Closures = append(in.Closures, model.Closure{ID: "c-study-day", Place: "rozenhoek", From: "2026-11-20", To: "2026-11-20", Label: "Study day"})
	return in
}

func BenchmarkWeekSeed(b *testing.B) {
	in := seed(b)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Week(in, "2026-11-09")
	}
}

// TestBudgets guards the budgets with a margin for slow machines (5x): a regression to 10 ms and 50 ms still fails.
func TestBudgets(t *testing.T) {
	in := seed(t)
	measure := func(f func()) time.Duration {
		best := time.Hour
		for i := 0; i < 5; i++ {
			start := time.Now()
			f()
			if d := time.Since(start); d < best {
				best = d
			}
		}
		return best
	}
	if d := measure(func() { Week(in, "2026-11-09") }); d > 10*time.Millisecond {
		t.Errorf("Week on the seed took %v, budget 2 ms", d)
	}
}

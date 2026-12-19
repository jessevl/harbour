// @file main_test.go
// @description TestMain with a memory guard for the DAV tests: a goroutine samples the heap every 50 ms and, above 1 GiB, dumps every goroutine stack to stderr and exits with status 3.
// Used by: go test (plain and -tags davint).
//
// Why it stays: an unbounded loop in a handler or in the harness once grew a test process to 18 GB and took the
// machine down. The guard turns that into a failed run with the stacks that show the loop.
package dav

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"testing"
	"time"
)

const heapLimit = 1 << 30

func TestMain(m *testing.M) {
	go func() {
		var ms runtime.MemStats
		for range time.Tick(50 * time.Millisecond) {
			runtime.ReadMemStats(&ms)
			if ms.HeapAlloc > heapLimit {
				fmt.Fprintf(os.Stderr, "dav tests: heap is %d MiB, over the guard; goroutines:\n", ms.HeapAlloc>>20)
				_ = pprof.Lookup("goroutine").WriteTo(os.Stderr, 2)
				os.Exit(3)
			}
		}
	}()
	os.Exit(m.Run())
}

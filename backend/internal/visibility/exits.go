// @file exits.go
// @description The registry of exits: every route or channel that returns calendar or contact data declares itself, and the visibility matrix test fails for a declared exit without rows.
// Used by: internal/calendar, internal/contacts, internal/dav, internal/calstore/live (they call Exit when they register), internal/server (visibility_matrix_test.go).
//
// An exit is named like a route ("GET /api/calendar/range", "DAV REPORT sync-collection") or a realtime topic
// ("REALTIME calendar/{id}"). The registry is process-wide and only grows.
package visibility

import (
	"sort"
	"sync"
)

var (
	exitMu sync.Mutex
	exits  = map[string]bool{}
)

// Exit declares that the named route returns calendar or contact data and passes it through visibility.
func Exit(route string) {
	exitMu.Lock()
	exits[route] = true
	exitMu.Unlock()
}

// Exits returns every declared exit, sorted.
func Exits() []string {
	exitMu.Lock()
	defer exitMu.Unlock()
	out := make([]string, 0, len(exits))
	for r := range exits {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

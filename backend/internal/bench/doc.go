// @file doc.go
// @description Benchmarks of the hot server paths on the seeded household: the Care calendar over CalDAV (multiget, sync-collection, PROPFIND of the home and of the collection, calendar-query), the Care week's and the home page's 200 and 304. The benchmarks are in bench_test.go.
// Used by: `make bench` (go test -bench ./internal/...).
package bench

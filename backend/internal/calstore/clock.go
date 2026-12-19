// @file clock.go
// @description The clock for rows the store writes, replaceable in tests.
package calstore

import "time"

// timeNow is the clock for rows the store writes.
var timeNow = time.Now

// @file 003_rate_limits.go
// @description Migration 003: the table `rate_limits` that keeps the in-process rate limiters across a restart.
// Used by: the migration runner, internal/server (RateLimiter.Persist). Idempotent; there is no down migration.
//
// One row per limiter bucket and key: the start of the oldest event still inside the window and the number of events
// since. A restart reloads each row as `count` events at `windowStart`, which can only release a client early, never
// block it longer than the window.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunRateLimits, nil)
}

// RunRateLimits applies migration 003; it is idempotent (the test runs it twice).
func RunRateLimits(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE TABLE IF NOT EXISTS rate_limits (
		bucket      TEXT NOT NULL,
		key         TEXT NOT NULL,
		windowStart INTEGER NOT NULL,
		count       INTEGER NOT NULL,
		PRIMARY KEY (bucket, key)
	) WITHOUT ROWID`).Execute(); err != nil {
		return fmt.Errorf("create rate_limits: %w", err)
	}
	return nil
}

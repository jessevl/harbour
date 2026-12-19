// @file ratelimit.go
// @description The rate limiters, from Frameer's Go kit (ratelimit): sliding windows keyed by a string (client IP),
// kept in the rate_limits table (migration 003) across restarts and written on shutdown.
// Used by: auth rate limiting middleware, the public feed route (routes.go), server.go (flush on terminate).
package server

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/jessevl/frameer/go/ratelimit"
)

// RateLimiter allows at most limit events per key within any window.
type RateLimiter = ratelimit.Limiter

// NewRateLimiter creates a limiter that allows limit events per key per window, in memory only (tests).
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return ratelimit.New(limit, window)
}

// persistentLimiter makes a limiter whose windows survive restarts and registers it for flushLimiters.
func persistentLimiter(app core.App, bucket string, limit int, window time.Duration) (*RateLimiter, error) {
	return ratelimit.Persistent(app, bucket, ratelimit.New(limit, window))
}

// flushLimiters writes the pending windows of every limiter of app; the terminate hook calls it.
func flushLimiters(app core.App) { ratelimit.FlushAll(app) }

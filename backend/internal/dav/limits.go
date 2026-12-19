// @file limits.go
// @description The DAV limiters: a token bucket per device password (HARBOUR_DAV_RATE a second, four seconds deep), and sliding windows of failed sign-ins, 20 a minute per client address and user name and 100 a minute per client address. All are kept in the `rate_limits` table across restarts.
// Used by: auth.go, server.go (Flush on shutdown).
//
// The table rows are the ones the server's own limiters use (migration 003): a bucket name, a key, the start of the
// window and a count. For the token bucket `windowStart` is when the tokens were last counted and `count` the whole
// tokens left; for the failure windows it is the oldest failure inside the minute and the number of failures. A reload
// can therefore only release a client early, never hold one longer than the window.
//
// Failures are counted per address and user name, so one device with an old password blocks only that person's
// sign-ins from that address: behind home NAT, or a proxy whose client address Harbour is not told, every phone of the
// house shares one address. The looser window per address stops one address from trying many user names.
package dav

import (
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	bucketTokens       = "dav-tokens"
	bucketFailures     = "dav-failures"      // per client address
	bucketUserFailures = "dav-failures-user" // per client address and user name

	// DefaultRate is HARBOUR_DAV_RATE when the variable is not set.
	DefaultRate = 200

	burstSeconds    = 4
	failuresPerMin  = 20  // per address and user name
	addrFailsPerMin = 100 // per address, whatever the user name
	maxUserKeyLen   = 320 // the longest e-mail address; a longer name is cut to this
	failureWindow   = time.Minute
	flushEvery      = 5 * time.Second
	maxTrackedKeys  = 50_000
	retryAfterFloor = time.Second
)

type bucket struct {
	tokens float64
	last   time.Time
}

type limits struct {
	app  core.App
	now  func() time.Time
	rate float64

	mu         sync.Mutex
	buckets    map[string]*bucket
	fails      map[string][]time.Time // by address
	userFails  map[string][]time.Time // by userKey
	dirty      bool
	flushing   bool
	lastFlush  time.Time
	writeMu    sync.Mutex
	persistent bool
}

// newLimits makes the limiters and loads what an earlier run stored. app may be nil (no persistence).
func newLimits(app core.App, rate int) (*limits, error) {
	if rate <= 0 {
		rate = DefaultRate
	}
	l := &limits{app: app, now: time.Now, rate: float64(rate), buckets: map[string]*bucket{}, fails: map[string][]time.Time{}, userFails: map[string][]time.Time{}}
	if app == nil {
		return l, nil
	}
	var rows []struct {
		Bucket      string `db:"bucket"`
		Key         string `db:"key"`
		WindowStart int64  `db:"windowStart"`
		Count       int    `db:"count"`
	}
	if err := app.DB().NewQuery("SELECT bucket, key, windowStart, count FROM rate_limits WHERE bucket IN ({:a}, {:b}, {:c})").
		Bind(dbx.Params{"a": bucketTokens, "b": bucketFailures, "c": bucketUserFailures}).All(&rows); err != nil {
		return nil, fmt.Errorf("load dav limits: %w", err)
	}
	now := l.now()
	for _, r := range rows {
		at := time.UnixMilli(r.WindowStart)
		switch r.Bucket {
		case bucketTokens:
			l.buckets[r.Key] = &bucket{tokens: math.Min(float64(r.Count), l.capacity()), last: at}
		case bucketFailures, bucketUserFailures:
			if now.Sub(at) >= failureWindow || r.Count <= 0 {
				continue
			}
			window, limit := l.fails, addrFailsPerMin
			if r.Bucket == bucketUserFailures {
				window, limit = l.userFails, failuresPerMin
			}
			ev := make([]time.Time, min(r.Count, limit))
			for i := range ev {
				ev[i] = at
			}
			window[r.Key] = ev
		}
	}
	l.persistent, l.lastFlush = true, now
	return l, nil
}

func (l *limits) capacity() float64 { return l.rate * burstSeconds }

// take spends one token of the device's bucket. When there is none it says how long to wait.
func (l *limits) take(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[key]
	if b == nil {
		if len(l.buckets) >= maxTrackedKeys {
			l.sweepLocked(now)
		}
		b = &bucket{tokens: l.capacity(), last: now}
		l.buckets[key] = b
	}
	if el := now.Sub(b.last).Seconds(); el > 0 {
		b.tokens = math.Min(l.capacity(), b.tokens+el*l.rate)
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		l.markDirtyLocked(now)
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
	return false, max(wait, retryAfterFloor)
}

// userKey is the key of an address and a user name in the per-user window: the name is compared without case and
// spaces, as Verify compares it.
func userKey(ip, user string) string {
	user = strings.ToLower(strings.TrimSpace(user))
	if len(user) > maxUserKeyLen {
		user = user[:maxUserKeyLen]
	}
	return ip + " " + user
}

// blocked reports whether the address has used up its failed sign-ins, as a whole or for this user name (hasUser is
// false for a request without credentials), and when it is released.
func (l *limits) blocked(ip, user string, hasUser bool) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if wait, full := l.fullLocked(l.fails, ip, addrFailsPerMin, now); full {
		return true, wait
	}
	if !hasUser {
		return false, 0
	}
	if wait, full := l.fullLocked(l.userFails, userKey(ip, user), failuresPerMin, now); full {
		return true, wait
	}
	return false, 0
}

// fullLocked prunes the key's window and reports whether it holds limit failures, with the wait until the oldest leaves.
func (l *limits) fullLocked(window map[string][]time.Time, key string, limit int, now time.Time) (time.Duration, bool) {
	ev := pruneEvents(window[key], now)
	if len(ev) == 0 {
		delete(window, key)
		return 0, false
	}
	window[key] = ev
	if len(ev) < limit {
		return 0, false
	}
	return max(failureWindow-now.Sub(ev[0]), retryAfterFloor), true
}

// fail records a failed sign-in from the address with this user name.
func (l *limits) fail(ip, user string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.fails)+len(l.userFails) >= maxTrackedKeys {
		l.sweepLocked(now)
	}
	l.fails[ip] = append(pruneEvents(l.fails[ip], now), now)
	k := userKey(ip, user)
	l.userFails[k] = append(pruneEvents(l.userFails[k], now), now)
	l.markDirtyLocked(now)
}

func pruneEvents(ev []time.Time, now time.Time) []time.Time {
	kept := ev[:0]
	for _, t := range ev {
		if now.Sub(t) < failureWindow {
			kept = append(kept, t)
		}
	}
	return kept
}

func (l *limits) sweepLocked(now time.Time) {
	for _, window := range []map[string][]time.Time{l.fails, l.userFails} {
		for k, ev := range window {
			if len(pruneEvents(ev, now)) == 0 {
				delete(window, k)
			}
		}
	}
	for k, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.rate >= l.capacity() {
			delete(l.buckets, k)
		}
	}
}

func (l *limits) markDirtyLocked(now time.Time) {
	if !l.persistent {
		return
	}
	l.dirty = true
	if l.flushing || now.Sub(l.lastFlush) < flushEvery {
		return
	}
	l.flushing, l.lastFlush = true, now
	go func() {
		if err := l.Flush(); err != nil {
			log.Printf("[dav] %v", err)
		}
		l.mu.Lock()
		l.flushing = false
		l.mu.Unlock()
	}()
}

type limitRow struct {
	bucket, key string
	start       int64
	count       int
}

// Flush writes the limiters if anything changed since the last write.
func (l *limits) Flush() error {
	l.mu.Lock()
	if !l.persistent || !l.dirty {
		l.mu.Unlock()
		return nil
	}
	now := l.now()
	var rows []limitRow
	for k, b := range l.buckets {
		tokens := math.Min(l.capacity(), b.tokens+now.Sub(b.last).Seconds()*l.rate)
		if tokens >= l.capacity() {
			continue // a full bucket is the default
		}
		rows = append(rows, limitRow{bucketTokens, k, now.UnixMilli(), int(tokens)})
	}
	for name, window := range map[string]map[string][]time.Time{bucketFailures: l.fails, bucketUserFailures: l.userFails} {
		for k, ev := range window {
			if ev = pruneEvents(ev, now); len(ev) > 0 {
				window[k] = ev
				rows = append(rows, limitRow{name, k, ev[0].UnixMilli(), len(ev)})
			} else {
				delete(window, k)
			}
		}
	}
	l.dirty = false
	app := l.app
	l.mu.Unlock()

	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	err := app.RunInTransaction(func(tx core.App) error {
		if _, err := tx.DB().NewQuery("DELETE FROM rate_limits WHERE bucket IN ({:a}, {:b}, {:c})").
			Bind(dbx.Params{"a": bucketTokens, "b": bucketFailures, "c": bucketUserFailures}).Execute(); err != nil {
			return err
		}
		for _, r := range rows {
			if _, err := tx.DB().NewQuery("INSERT INTO rate_limits (bucket, key, windowStart, count) VALUES ({:b}, {:k}, {:s}, {:c})").
				Bind(dbx.Params{"b": r.bucket, "k": r.key, "s": r.start, "c": r.count}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		l.mu.Lock()
		l.dirty = true
		l.mu.Unlock()
		return fmt.Errorf("save dav limits: %w", err)
	}
	return nil
}

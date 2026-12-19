// @file cache.go
// @description The logo cache on disk, under the data directory (pb_data/logos/), not in mail storage: one file per
// organisation domain, `<domain>.logo` with the picture's bytes or an empty `<domain>.miss`, aged by the file's time
// (a logo is kept 7 days, a miss 1 day) so it survives restarts. The whole directory stays under a small cap; the
// oldest files go first. Domain names are checked before they become file names (ValidDomain), so no path escapes.
// Used by: service.go.
package logos

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	hitTTL     = 7 * 24 * time.Hour
	missTTL    = 24 * time.Hour
	cacheBytes = 16 << 20 // the whole directory
	cacheFiles = 5000     // misses are empty, so they are counted too
)

// cache is the directory of logos.
type cache struct {
	dir string
	now func() time.Time
	mu  sync.Mutex // one prune at a time
}

// state is what the cache knows of a domain.
type state int

const (
	unknown state = iota
	found
	missing
)

// get returns the cached answer of a domain while it is fresh.
func (c *cache) get(domain string) (Logo, state) {
	if fi, err := os.Stat(c.path(domain, ".logo")); err == nil && c.now().Sub(fi.ModTime()) < hitTTL {
		b, err := os.ReadFile(c.path(domain, ".logo"))
		if typ := Sniff(b); err == nil && typ != "" {
			return Logo{Data: b, Type: typ}, found
		}
	}
	if fi, err := os.Stat(c.path(domain, ".miss")); err == nil && c.now().Sub(fi.ModTime()) < missTTL {
		return Logo{}, missing
	}
	return Logo{}, unknown
}

// put records a domain's answer: the logo, or a miss when l has no bytes.
func (c *cache) put(domain string, l Logo) error {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return fmt.Errorf("logo cache: %w", err)
	}
	keep, drop := c.path(domain, ".miss"), c.path(domain, ".logo")
	if len(l.Data) > 0 {
		keep, drop = drop, keep
	}
	tmp := keep + ".tmp"
	if err := os.WriteFile(tmp, l.Data, 0o600); err != nil {
		return fmt.Errorf("logo cache: %w", err)
	}
	// The file's time is the cache's clock, so a test clock ages it the same way.
	now := c.now()
	_ = os.Chtimes(tmp, now, now)
	if err := os.Rename(tmp, keep); err != nil {
		return fmt.Errorf("logo cache: %w", err)
	}
	if err := os.Remove(drop); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("logo cache: %w", err)
	}
	c.prune()
	return nil
}

// prune removes the oldest files while the directory is over its caps.
func (c *cache) prune() {
	c.mu.Lock()
	defer c.mu.Unlock()
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	type file struct {
		name string
		size int64
		at   time.Time
	}
	var files []file
	var total int64
	for _, e := range entries {
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		files = append(files, file{e.Name(), fi.Size(), fi.ModTime()})
		total += fi.Size()
	}
	sort.Slice(files, func(i, j int) bool { return files[i].at.Before(files[j].at) })
	for i := 0; i < len(files) && (total > cacheBytes || len(files)-i > cacheFiles); i++ {
		if os.Remove(filepath.Join(c.dir, files[i].name)) == nil {
			total -= files[i].size
		}
	}
}

func (c *cache) path(domain, ext string) string { return filepath.Join(c.dir, domain+ext) }

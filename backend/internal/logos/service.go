// @file service.go
// @description The logos of organisation senders: the answer from the disk cache when it is fresh, else one
// lookup per domain however many rows ask at once (the others wait for it), at most a few lookups at a time across
// the server. The lookup runs on its own clock, so a reader who leaves does not cut it short; its answer, a logo or a
// miss, is cached either way.
// Used by: internal/mail (the logo route), internal/server (wiring the real or the fake lookup).
package logos

import (
	"context"
	"path/filepath"
	"sync"
	"time"
)

// DirName is the cache's directory under the data directory.
const DirName = "logos"

const (
	defaultConcurrent = 4
	lookupBudget      = 30 * time.Second // one domain, all its steps
)

// Lookup finds the logo of a domain; ErrNoLogo (or any error) is a miss.
type Lookup func(ctx context.Context, domain string) (Logo, error)

// Options configure a Service.
type Options struct {
	// DataDir is the app's data directory; the cache lives in DataDir/logos.
	DataDir string
	// Lookup finds logos; nil uses the real finder (NewFinder().Find).
	Lookup Lookup
	// Concurrent is how many lookups run at once (default 4).
	Concurrent int
	// Now is the clock of the cache (tests age it); nil is time.Now.
	Now func() time.Time
}

// Service answers logos.
type Service struct {
	cache  *cache
	lookup Lookup
	slots  chan struct{}

	mu    sync.Mutex
	calls map[string]*call
}

type call struct {
	done chan struct{}
	logo Logo
	ok   bool
}

// New makes the service.
func New(opts Options) *Service {
	if opts.Lookup == nil {
		opts.Lookup = NewFinder().Find
	}
	if opts.Concurrent <= 0 {
		opts.Concurrent = defaultConcurrent
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Service{
		cache:  &cache{dir: filepath.Join(opts.DataDir, DirName), now: opts.Now},
		lookup: opts.Lookup,
		slots:  make(chan struct{}, opts.Concurrent),
		calls:  map[string]*call{},
	}
}

// Get returns the logo of a registrable domain, or false when it has none (or is not one Harbour asks about).
func (s *Service) Get(ctx context.Context, domain string) (Logo, bool) {
	if !ValidDomain(domain) {
		return Logo{}, false
	}
	switch l, st := s.cache.get(domain); st {
	case found:
		return l, true
	case missing:
		return Logo{}, false
	}
	s.mu.Lock()
	c, running := s.calls[domain]
	if !running {
		// Look again under the lock: a lookup may have cached the answer and gone between the first look and here.
		switch l, st := s.cache.get(domain); st {
		case found:
			s.mu.Unlock()
			return l, true
		case missing:
			s.mu.Unlock()
			return Logo{}, false
		}
		c = &call{done: make(chan struct{})}
		s.calls[domain] = c
		go s.run(domain, c)
	}
	s.mu.Unlock()
	select {
	case <-c.done:
		return c.logo, c.ok
	case <-ctx.Done():
		return Logo{}, false
	}
}

// run looks one domain up and caches what it found.
func (s *Service) run(domain string, c *call) {
	defer func() {
		s.mu.Lock()
		delete(s.calls, domain)
		s.mu.Unlock()
		close(c.done)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), lookupBudget)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return // not cached: the server was too busy, the next reader tries again
	}
	l, err := s.lookup(ctx, domain)
	if l.Type = Sniff(l.Data); err != nil || l.Type == "" {
		l = Logo{}
	}
	c.logo, c.ok = l, len(l.Data) > 0
	_ = s.cache.put(domain, l) // a cache that cannot be written only means the next reader looks again
}

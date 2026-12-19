// @file service_test.go
// @description Tests the service: one lookup per domain however many ask at once, the disk cache (a logo kept 7 days,
// a miss 1 day, both surviving a restart), the cap on the directory, and the fake lookup.
package logos

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func TestServiceCachesHitsAndMisses(t *testing.T) {
	dir := t.TempDir()
	clk := &clock{t: time.Now()}
	var calls atomic.Int32
	lookup := func(_ context.Context, d string) (Logo, error) {
		calls.Add(1)
		if d == "bol.com" {
			return Logo{Data: []byte(svgLogo)}, nil
		}
		return Logo{}, ErrNoLogo
	}
	s := New(Options{DataDir: dir, Lookup: lookup, Now: clk.now})
	ctx := context.Background()
	if l, ok := s.Get(ctx, "bol.com"); !ok || l.Type != "image/svg+xml" {
		t.Fatalf("logo expected, got %v", ok)
	}
	if _, ok := s.Get(ctx, "ah.nl"); ok {
		t.Fatal("ah.nl has none")
	}
	if _, err := os.Stat(filepath.Join(dir, DirName, "bol.com.logo")); err != nil {
		t.Fatalf("the logo is on disk: %v", err)
	}

	// A restart reads the same directory: no new lookups while the answers are fresh.
	s = New(Options{DataDir: dir, Lookup: lookup, Now: clk.now})
	s.Get(ctx, "bol.com")
	s.Get(ctx, "ah.nl")
	if n := calls.Load(); n != 2 {
		t.Fatalf("%d lookups, want 2 (cached)", n)
	}

	// After a day the miss is asked again; the logo stays until its week is over.
	clk.add(25 * time.Hour)
	s.Get(ctx, "bol.com")
	s.Get(ctx, "ah.nl")
	if n := calls.Load(); n != 3 {
		t.Fatalf("%d lookups, want 3 (the miss expired)", n)
	}
	clk.add(7 * 24 * time.Hour)
	s.Get(ctx, "bol.com")
	if n := calls.Load(); n != 4 {
		t.Fatalf("%d lookups after a week", n)
	}
}

func TestServiceOneLookupPerDomain(t *testing.T) {
	release, started := make(chan struct{}), make(chan struct{}, 8)
	var calls atomic.Int32
	s := New(Options{DataDir: t.TempDir(), Lookup: func(context.Context, string) (Logo, error) {
		calls.Add(1)
		started <- struct{}{}
		<-release
		return Logo{Data: pngOf(t, 64)}, nil
	}})
	var wg sync.WaitGroup
	var got atomic.Int32
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ok := s.Get(context.Background(), "bol.com"); ok {
				got.Add(1)
			}
		}()
	}
	// Readers that come after the lookup finished read the cache; none starts a second one.
	<-started
	close(release)
	wg.Wait()
	if calls.Load() != 1 || got.Load() != 8 {
		t.Fatalf("%d lookups for %d readers, want 1 for 8", calls.Load(), got.Load())
	}
}

func TestServiceReaderWhoLeaves(t *testing.T) {
	release := make(chan struct{})
	s := New(Options{DataDir: t.TempDir(), Lookup: func(context.Context, string) (Logo, error) {
		<-release
		return Logo{Data: pngOf(t, 64)}, nil
	}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := s.Get(ctx, "bol.com"); ok {
		t.Fatal("a reader who left gets nothing")
	}
	close(release)
	// The lookup still finishes and is cached for the next reader.
	if _, ok := s.Get(context.Background(), "bol.com"); !ok {
		t.Fatal("the next reader gets the logo")
	}
}

func TestServiceRefusesInvalidDomains(t *testing.T) {
	s := New(Options{DataDir: t.TempDir(), Lookup: func(context.Context, string) (Logo, error) {
		t.Fatal("no lookup for an invalid domain")
		return Logo{}, nil
	}})
	for _, d := range []string{"../x", "gmail.com", "news.bol.com", ""} {
		if _, ok := s.Get(context.Background(), d); ok {
			t.Errorf("%q", d)
		}
	}
}

func TestServiceRefusesWhatIsNoPicture(t *testing.T) {
	s := New(Options{DataDir: t.TempDir(), Lookup: func(context.Context, string) (Logo, error) {
		return Logo{Data: []byte("<html>"), Type: "image/png"}, nil
	}})
	if _, ok := s.Get(context.Background(), "bol.com"); ok {
		t.Fatal("bytes that sniff as no picture are a miss whatever the lookup says")
	}
}

func TestCachePrunesOldestOverCap(t *testing.T) {
	dir := t.TempDir()
	clk := &clock{t: time.Now()}
	c := &cache{dir: dir, now: clk.now}
	big := append(pngOf(t, 64), make([]byte, cacheBytes/3)...)
	for _, d := range []string{"a.com", "b.com", "c.com", "d.com"} {
		if err := c.put(d, Logo{Data: big}); err != nil {
			t.Fatal(err)
		}
		clk.add(time.Minute)
	}
	if _, st := c.get("a.com"); st != unknown {
		t.Error("the oldest logo goes when the directory is over its cap")
	}
	if _, st := c.get("d.com"); st != found {
		t.Error("the newest stays")
	}
}

func TestFakeLookup(t *testing.T) {
	f := FakeLookup()
	for _, d := range []string{"rozenhoek.example", "vvparkland.example", "energie.example"} {
		if l, err := f(context.Background(), d); err != nil || l.Type == "" {
			t.Errorf("%s has a bundled logo: %v", d, err)
		}
	}
	if _, err := f(context.Background(), "bol.com"); err == nil {
		t.Error("everything else misses")
	}
}

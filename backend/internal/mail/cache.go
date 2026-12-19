// @file cache.go
// @description The mail cache (docs/api/mail.md, "The mail cache"): whole messages sealed with the household key (context `mailcache:<message id>`) in <data dir>/mailcache/<first 2 of id>/<id>.bin, a ledger in `mail_cache` (size and last use), the hashed words of each body, and least-recently-used eviction under a cap. It is never authoritative: every caller must cope with a miss by fetching from the provider.
// Used by: worker.go (fetch ahead), search.go, actions.go (a moved or deleted message takes its entry), routes_cache.go, read.go (opening a message).
//
// Files are written to a temporary name and renamed, so a crash leaves no half file. A body's text never reaches the
// database: only keyed hashes of its words (bodyterms.go), and the 200-character snippet.
package mail

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// touchEvery is how often a read updates an entry's last use.
const touchEvery = time.Minute

// Cache is the sealed mail cache of one app.
type Cache struct {
	s *Service

	evictMu sync.Mutex
	touched sync.Map // message id -> time.Time of the last ledger update
}

func newCache(s *Service) *Cache { return &Cache{s: s} }

// Cache returns the service's mail cache.
func (s *Service) Cache() *Cache { return s.cache }

func (c *Cache) dir() string { return filepath.Join(c.s.app.DataDir(), cacheDirName) }

func cacheContext(id string) string { return "mailcache:" + id }

// path is the file of a message; the id is a PocketBase id (letters and digits), never a path.
func (c *Cache) path(id string) string {
	prefix := id
	if len(prefix) > 2 {
		prefix = prefix[:2]
	}
	return filepath.Join(c.dir(), prefix, id+".bin")
}

// Cap is the cache's size limit in bytes.
func (c *Cache) Cap() int64 {
	if n := c.s.deps.Config.CacheBytes; n > 0 {
		return n
	}
	gb := c.s.deps.Config.CacheGB
	if gb <= 0 {
		gb = 2
	}
	return int64(gb * (1 << 30))
}

func ledgerTime(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05.000Z") }

// Put seals and stores a message, records it in the ledger, writes its word hashes and evicts if the cache is over its
// cap. text is the message's readable text (bodyText), for the hashes.
func (c *Cache) Put(messageID string, raw []byte, text string) error {
	box, err := c.s.box()
	if err != nil {
		return err
	}
	sealed, err := box.Seal(raw, cacheContext(messageID))
	if err != nil {
		return fmt.Errorf("seal message %s: %w", messageID, err)
	}
	path := c.path(messageID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("make cache directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("create cache file: %w", err)
	}
	_, werr := tmp.Write(sealed)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write cache file %s: %w", messageID, fmt.Errorf("%v %v", werr, cerr))
	}
	if err := renameRetry(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("store cache file %s: %w", messageID, err)
	}
	now := ledgerTime(time.Now())
	_, err = c.s.app.DB().NewQuery(`INSERT INTO mail_cache (id, message, file, size, lastUsedAt, created, updated)
		VALUES ({:id}, {:m}, {:f}, {:s}, {:now}, {:now}, {:now})
		ON CONFLICT(message) DO UPDATE SET file = excluded.file, size = excluded.size, lastUsedAt = excluded.lastUsedAt, updated = excluded.updated`).
		Bind(dbx.Params{"id": core.GenerateDefaultRandomId(), "m": messageID, "f": filepath.Base(path), "s": len(sealed), "now": now}).Execute()
	if err != nil {
		return fmt.Errorf("record cache entry %s: %w", messageID, err)
	}
	c.touched.Store(messageID, time.Now())
	if err := c.s.writeTerms(messageID, text); err != nil {
		return err
	}
	return c.Evict()
}

// Get returns a cached message. A missing, unreadable or unopenable entry is a miss (and is cleaned up), never an error.
func (c *Cache) Get(messageID string) ([]byte, bool) {
	sealed, err := os.ReadFile(c.path(messageID))
	if err != nil {
		return nil, false
	}
	box, err := c.s.box()
	if err != nil {
		return nil, false
	}
	raw, err := box.Open(sealed, cacheContext(messageID))
	if err != nil {
		c.Delete(messageID)
		return nil, false
	}
	if last, ok := c.touched.Load(messageID); !ok || time.Since(last.(time.Time)) > touchEvery {
		c.touched.Store(messageID, time.Now())
		_, _ = c.s.app.DB().NewQuery("UPDATE mail_cache SET lastUsedAt = {:t} WHERE message = {:m}").
			Bind(dbx.Params{"t": ledgerTime(time.Now()), "m": messageID}).Execute()
	}
	return raw, true
}

// Has reports whether a message has an entry in the ledger.
func (c *Cache) Has(messageID string) bool {
	var n int
	err := c.s.app.DB().NewQuery("SELECT COUNT(*) FROM mail_cache WHERE message = {:m}").Bind(dbx.Params{"m": messageID}).Row(&n)
	return err == nil && n > 0
}

// Delete removes messages' entries: file, ledger row and word hashes.
func (c *Cache) Delete(messageIDs ...string) {
	for _, id := range messageIDs {
		_ = os.Remove(c.path(id))
		c.touched.Delete(id)
		p := dbx.Params{"m": id}
		_, _ = c.s.app.DB().NewQuery("DELETE FROM mail_cache WHERE message = {:m}").Bind(p).Execute()
		_, _ = c.s.app.DB().NewQuery("DELETE FROM mail_body_terms WHERE message = {:m}").Bind(p).Execute()
	}
}

// Stats is what Settings › People and storage shows.
type Stats struct {
	Bytes     int64  `json:"bytes"`
	Cap       int64  `json:"cap"`
	Messages  int    `json:"messages"`
	OldestUse string `json:"oldestUse"`
}

// Stats reports the cache's size.
func (c *Cache) Stats() (Stats, error) {
	var row struct {
		Bytes  int64  `db:"bytes"`
		N      int    `db:"n"`
		Oldest string `db:"oldest"`
	}
	err := c.s.app.DB().NewQuery("SELECT COALESCE(SUM(size), 0) AS bytes, COUNT(*) AS n, COALESCE(MIN(lastUsedAt), '') AS oldest FROM mail_cache").One(&row)
	if err != nil {
		return Stats{}, fmt.Errorf("read cache size: %w", err)
	}
	return Stats{Bytes: row.Bytes, Cap: c.Cap(), Messages: row.N, OldestUse: row.Oldest}, nil
}

// Evict removes the least recently used entries while the cache is over its cap, and sweeps files the ledger does not
// know (left by an account that was deleted).
func (c *Cache) Evict() error {
	c.evictMu.Lock()
	defer c.evictMu.Unlock()
	for {
		st, err := c.Stats()
		if err != nil {
			return err
		}
		if st.Bytes <= st.Cap {
			return nil
		}
		var ids []string
		if err := c.s.app.DB().NewQuery("SELECT message FROM mail_cache ORDER BY lastUsedAt ASC LIMIT 50").Column(&ids); err != nil {
			return fmt.Errorf("list least recently used: %w", err)
		}
		if len(ids) == 0 {
			return nil
		}
		over := st.Bytes - st.Cap
		for _, id := range ids {
			var size int64
			_ = c.s.app.DB().NewQuery("SELECT size FROM mail_cache WHERE message = {:m}").Bind(dbx.Params{"m": id}).Row(&size)
			c.Delete(id)
			over -= size
			if over <= 0 {
				break
			}
		}
	}
}

// Sweep removes files without a ledger row and ledger rows without a file.
func (c *Cache) Sweep() error {
	known := map[string]bool{}
	var ids []string
	if err := c.s.app.DB().NewQuery("SELECT message FROM mail_cache").Column(&ids); err != nil {
		return fmt.Errorf("list cache ledger: %w", err)
	}
	for _, id := range ids {
		known[id] = true
		if _, err := os.Stat(c.path(id)); err != nil {
			c.Delete(id)
		}
	}
	return filepath.WalkDir(c.dir(), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == draftsDirName && filepath.Dir(p) == c.dir() {
				return filepath.SkipDir // draft attachments not moved out yet (draft_files.go) are not cache entries
			}
			return nil
		}
		if filepath.Ext(p) != ".bin" {
			return nil
		}
		if id := d.Name()[:len(d.Name())-4]; !known[id] {
			_ = os.Remove(p)
		}
		return nil
	})
}

// Empty deletes every sealed message, the ledger and the word hashes. Draft attachments live outside the cache
// (draft_files.go); an old mailcache/drafts/ whose move at start failed is left alone too.
func (c *Cache) Empty() error {
	entries, err := os.ReadDir(c.dir())
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read cache directory: %w", err)
	}
	for _, e := range entries {
		if e.Name() == draftsDirName {
			continue
		}
		if err := removeAllRetry(filepath.Join(c.dir(), e.Name())); err != nil {
			return fmt.Errorf("remove %s: %w", e.Name(), err)
		}
	}
	for _, q := range []string{"DELETE FROM mail_cache", "DELETE FROM mail_body_terms"} {
		if _, err := c.s.app.DB().NewQuery(q).Execute(); err != nil {
			return fmt.Errorf("empty cache: %w", err)
		}
	}
	c.touched.Clear()
	return nil
}

// renameRetry renames over an existing file. Windows refuses (access denied, sharing violation) while another
// goroutine has the target open for reading, so it tries a few times with a short pause; elsewhere the first try wins.
func renameRetry(from, to string) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(time.Duration(5+5*i) * time.Millisecond)
	}
	return err
}

// removeAllRetry removes a directory tree; Windows refuses while a reader has a file open, so it tries again briefly.
func removeAllRetry(path string) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = os.RemoveAll(path); err == nil {
			return nil
		}
		time.Sleep(time.Duration(5+5*i) * time.Millisecond)
	}
	return err
}

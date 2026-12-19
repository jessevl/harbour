// @file cache_test.go
// @description Tests the sealed mail cache: no plain marker in any file under mailcache/ or anywhere else in the data directory (database and write-ahead log included), a file that opens only under its own message id, least-recently-used eviction at a 1 MiB cap, emptying, refetch on open after the cache is gone, and the sweep of orphaned files.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const bodyMarker = "ZQXJ-body-marker-4417"

func TestCacheIsSealedAndBoundToItsMessage(t *testing.T) {
	h := newHarness(t, Config{})
	c := h.svc.cache
	raw := []byte("Subject: x\r\n\r\nthe secret " + bodyMarker + "\r\n")
	if err := c.Put("msgaaaaaaaaaaaa", raw, "the secret "+bodyMarker); err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile(c.path("msgaaaaaaaaaaaa"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(file, []byte(bodyMarker)) || bytes.Contains(file, []byte("secret")) {
		t.Error("the cache file holds plain text")
	}
	got, ok := c.Get("msgaaaaaaaaaaaa")
	if !ok || !bytes.Equal(got, raw) {
		t.Fatal("the entry does not open")
	}
	// The same file under another message id does not open (context binding).
	other := c.path("msgbbbbbbbbbbbb")
	_ = os.MkdirAll(filepath.Dir(other), 0o700)
	if err := os.WriteFile(other, file, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Get("msgbbbbbbbbbbbb"); ok {
		t.Error("a sealed file opened under another message id")
	}
	if !c.Has("msgaaaaaaaaaaaa") || c.Has("msgbbbbbbbbbbbb") {
		t.Error("ledger")
	}
}

func TestCacheEvictsLeastRecentlyUsedAtTheCap(t *testing.T) {
	h := newHarness(t, Config{CacheBytes: 1 << 20})
	c := h.svc.cache
	blob := make([]byte, 300<<10)
	_, _ = rand.Read(blob)
	ids := []string{"msg1aaaaaaaaaaa", "msg2aaaaaaaaaaa", "msg3aaaaaaaaaaa", "msg4aaaaaaaaaaa", "msg5aaaaaaaaaaa"}
	for i, id := range ids {
		if err := c.Put(id, blob, ""); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Millisecond)
		if i == 2 {
			// Use the first entry again: it is now the most recently used of the three.
			c.touched.Delete(ids[0])
			if _, ok := c.Get(ids[0]); !ok {
				t.Fatal("entry 1 lost too early")
			}
			time.Sleep(3 * time.Millisecond)
		}
	}
	st, err := c.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if st.Bytes > 1<<20 || st.Cap != 1<<20 {
		t.Errorf("cache holds %d bytes over a cap of %d", st.Bytes, st.Cap)
	}
	if !c.Has(ids[4]) || !c.Has(ids[0]) {
		t.Error("the newest and the recently used entries must survive")
	}
	if c.Has(ids[1]) {
		t.Error("the least recently used entry survived")
	}
	if _, err := os.Stat(c.path(ids[1])); err == nil {
		t.Error("the evicted file is still on disk")
	}
}

func TestCacheEmptyKeepsDraftsAndSweepRemovesOrphans(t *testing.T) {
	h := newHarness(t, Config{})
	c := h.svc.cache
	if err := c.Put("msg1aaaaaaaaaaa", []byte("x"), "hello world"); err != nil {
		t.Fatal(err)
	}
	drafts := h.svc.draftDir("d1")
	_ = os.MkdirAll(drafts, 0o700)
	_ = os.WriteFile(filepath.Join(drafts, "attachment.bin"), []byte("draft"), 0o600)
	orphan := c.path("orphanaaaaaaaaa")
	_ = os.MkdirAll(filepath.Dir(orphan), 0o700)
	_ = os.WriteFile(orphan, []byte("junk"), 0o600)
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); err == nil {
		t.Error("the orphan survived the sweep")
	}
	if _, err := os.Stat(filepath.Join(drafts, "attachment.bin")); err != nil {
		t.Error("the sweep removed a draft's attachment")
	}
	if err := c.Empty(); err != nil {
		t.Fatal(err)
	}
	st, _ := c.Stats()
	var terms int
	_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_body_terms").Row(&terms)
	if st.Messages != 0 || st.Bytes != 0 || terms != 0 || c.Has("msg1aaaaaaaaaaa") {
		t.Errorf("after Empty: %+v, %d terms", st, terms)
	}
	if _, err := os.Stat(filepath.Join(drafts, "attachment.bin")); err != nil {
		t.Error("Empty removed a draft's attachment")
	}
}

func TestOpeningAMessageRefetchesAfterTheCacheIsGone(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.deliver(mailSpec{from: "koos@x.test", subject: "Cached", id: "c@x.test", body: "Body with " + bodyMarker})
	h.start()
	h.waitIndexed(1)
	m := h.message("Cached")
	h.eventually(3*time.Second, "the body in the cache", func() bool { return h.svc.cache.Has(m.Id) })
	h.waitFirstSync()
	if err := h.svc.cache.Empty(); err != nil {
		t.Fatal(err)
	}
	if h.svc.cache.Has(m.Id) {
		t.Fatal("still cached")
	}
	// Everything but the body still works: the row, its thread, its place in the Inbox.
	if th := h.threadBySubject("Cached"); !th.GetBool("inbox") {
		t.Error("the thread left the Inbox")
	}
	raw, err := h.svc.MessageRaw(context.Background(), m)
	if err != nil || !bytes.Contains(raw, []byte(bodyMarker)) {
		t.Fatalf("refetch: %v", err)
	}
	if !h.svc.cache.Has(m.Id) {
		t.Error("the fetched message was not cached again")
	}
	h.box.SetFailing(errors.New("provider down"))
	h.svc.cache.Delete(m.Id)
	if _, err := h.svc.MessageRaw(context.Background(), m); err == nil {
		t.Error("a failed fetch must be an error (the API answers 502)")
	}
	h.box.SetFailing(nil)
}

func TestNoPlainBodyTextOutsideTheSealedCache(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	long := strings.Repeat("filler words to push the marker past the snippet. ", 8)
	h.deliver(mailSpec{from: "koos@x.test", subject: "Marked", id: "m@x.test", body: long + "and then " + bodyMarker + " uniqueword"})
	h.start()
	h.waitIndexed(1)
	m := h.message("Marked")
	// The cache records the body, then writes its word hashes: wait for both, so the scan and the search below see the
	// finished entry.
	h.eventually(3*time.Second, "the body and its words in the cache", func() bool {
		if !h.svc.cache.Has(m.Id) {
			return false
		}
		ids, err := h.svc.messagesWithWords("uniqueword", 10)
		return err == nil && len(ids) > 0
	})
	if strings.Contains(h.message("Marked").GetString("snippet"), "and then") {
		t.Fatal("the marker is inside the 200-character snippet; lengthen the filler")
	}
	// Scan every file of the data directory for the marker and for a body word.
	var found []string
	err := filepath.WalkDir(h.app.DataDir(), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		if bytes.Contains(b, []byte(bodyMarker)) || bytes.Contains(b, []byte("uniqueword")) {
			found = append(found, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Errorf("body text found in plain in: %s", strings.Join(found, ", "))
	}
	// The word hashes still find it.
	ids, err := h.svc.messagesWithWords("uniqueword", 10)
	if err != nil || len(ids) != 1 || ids[0] != m.Id {
		t.Errorf("body search = %v %v", ids, err)
	}
	if ids, _ := h.svc.messagesWithWords("uniquew", 10); len(ids) != 0 {
		t.Error("body search matched a prefix; it matches whole words")
	}
}

func TestTokenize(t *testing.T) {
	got := tokenize("Café ÉLAN, the x 2026-11-13 and the 'Sinterklaas' plan — a")
	want := map[string]bool{"cafe": true, "elan": true, "the": true, "2026": true, "11": true, "13": true, "and": true, "sinterklaas": true, "plan": true}
	if len(got) != len(want) {
		t.Fatalf("tokens = %v", got)
	}
	for _, w := range got {
		if !want[w] {
			t.Errorf("unexpected token %q in %v", w, got)
		}
	}
}

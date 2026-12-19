// @file backup_test.go
// @description Tests that PocketBase's own backup leaves the whole mail cache out but keeps the database, secret.key and a draft's attachments (in drafts/, outside the cache), and that starting after a restore (ledger rows, no files) clears the dead rows.
// Used by: go test.
package mail

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupLeavesOutTheMailCache(t *testing.T) {
	h := newHarness(t, Config{})
	c := h.svc.cache
	if err := c.Put("msg1aaaaaaaaaaa", []byte("x"), "hello world"); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(c.dir(), "marker.sealed")
	_ = os.WriteFile(stray, []byte("cached"), 0o600)
	draft := filepath.Join(h.svc.draftDir("d1"), "attachment.bin")
	_ = os.MkdirAll(filepath.Dir(draft), 0o700)
	_ = os.WriteFile(draft, []byte("draft"), 0o600)
	key := filepath.Join(h.app.DataDir(), "secret.key")
	_ = os.WriteFile(key, []byte("k"), 0o600)

	if err := h.app.CreateBackup(context.Background(), "t.zip"); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(filepath.Join(h.app.DataDir(), "backups", "t.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got := map[string]bool{}
	for _, f := range zr.File {
		got[f.Name] = true
		if strings.HasPrefix(f.Name, "mailcache/") {
			t.Errorf("the backup holds cache entry %s", f.Name)
		}
	}
	for _, want := range []string{"data.db", "secret.key", "drafts/d1/attachment.bin"} {
		if !got[want] {
			t.Errorf("the backup lacks %s", want)
		}
	}
}

func TestStartAfterRestoreDropsLedgerRowsWithoutFiles(t *testing.T) {
	h := newHarness(t, Config{})
	c := h.svc.cache
	if err := c.Put("msg1aaaaaaaaaaa", []byte("x"), "hello world"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(c.dir()); err != nil { // what a restore from a backup leaves
		t.Fatal(err)
	}
	if !c.Has("msg1aaaaaaaaaaa") {
		t.Fatal("the ledger row should still be there before start")
	}
	if _, ok := c.Get("msg1aaaaaaaaaaa"); ok {
		t.Error("a miss was served as a hit")
	}
	sup, err := h.svc.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer sup.Stop()
	var terms int
	_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_body_terms").Row(&terms)
	if c.Has("msg1aaaaaaaaaaa") || terms != 0 {
		t.Errorf("dead ledger remains: has=%v terms=%d", c.Has("msg1aaaaaaaaaaa"), terms)
	}
}

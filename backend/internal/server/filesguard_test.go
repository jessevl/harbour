// @file filesguard_test.go
// @description The mail cache marker as wired: first start writes it, a restore (ledger rows, empty folder) gets a fresh marker, another instance's marker stops the start.
package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harbour/internal/testutil"
)

func TestCheckFilesMarker(t *testing.T) {
	app := testutil.NewApp(t)
	if err := checkFilesMarker(app); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(app.DataDir(), "mailcache")
	if _, err := os.Stat(filepath.Join(dir, ".harbour-files")); err != nil {
		t.Fatal(err)
	}
	if err := checkFilesMarker(app); err != nil {
		t.Fatalf("second start: %v", err)
	}
	// The cache is gone (restore): an empty folder, and the ledger still lists a file.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB().NewQuery(`INSERT INTO mail_cache (id, message, file, size, lastUsedAt, created, updated)
		VALUES ('c1', 'm1', 'm1.bin', 1, '2026-01-01 00:00:00.000Z', '2026-01-01 00:00:00.000Z', '2026-01-01 00:00:00.000Z')`).Execute(); err != nil {
		t.Fatal(err)
	}
	if err := checkFilesMarker(app); err != nil {
		t.Fatalf("a missing cache must not stop the start: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".harbour-files")); err != nil {
		t.Fatal("no fresh marker")
	}
	// Another instance's marker does stop it.
	if err := os.WriteFile(filepath.Join(dir, ".harbour-files"), []byte("other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkFilesMarker(app); err == nil || !strings.Contains(err.Error(), "another instance") {
		t.Fatalf("err = %v", err)
	}
}

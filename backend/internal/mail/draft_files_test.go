// @file draft_files_test.go
// @description Tests that draft attachments live in <data dir>/drafts/, outside the mail cache: a new one is written
// there, a backup carries it (the whole mail cache is left out, as Yard's file backup does) and a restored Harbour sends
// it; emptying the cache leaves it; and Start moves the attachments of before (mailcache/drafts/) once, finishing a move
// that was cut off, dropping half-written files, and doing nothing the second time.
// Used by: go test.
package mail

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDraftAttachmentsLiveOutsideTheCacheAndSurviveABackup(t *testing.T) {
	a := newHarness(t, Config{})
	p := a.person(a.jelle)
	d := a.draftWith("With file", "See attached", wil)
	ref, err := a.svc.AddAttachment(p, d.ID, "map.pdf", "application/pdf", []byte("route to the pool"), false)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(a.app.DataDir(), "drafts", d.ID, ref.ID+".bin")
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the attachment is not in drafts/: %v", err)
	}
	if entries, _ := os.ReadDir(a.svc.cache.dir()); len(entries) != 0 {
		t.Errorf("the mail cache holds %d entries for a draft", len(entries))
	}
	if err := a.svc.emptyCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("emptying the mail cache removed a draft's attachment")
	}

	if err := a.app.CreateBackup(context.Background(), "drafts.zip"); err != nil {
		t.Fatal(err)
	}
	b := restoredHarness(t, a, filepath.Join(a.app.DataDir(), "backups", "drafts.zip"))
	restored := mustDraft(t, b, d.ID)
	if len(restored.Attachments) != 1 || restored.Attachments[0].ID != ref.ID {
		t.Fatalf("restored draft attachments: %+v", restored.Attachments)
	}
	got, err := b.svc.readAttachment(d.ID, restored.Attachments[0])
	if err != nil || string(got) != "route to the pool" {
		t.Fatalf("the restored attachment: %q %v", got, err)
	}
	built, err := b.svc.buildMessage(restored, b.acc, true)
	if err != nil || !strings.Contains(string(built.Raw), "map.pdf") {
		t.Errorf("the restored draft does not build with its attachment: %v", err)
	}
}

func TestStartMovesDraftAttachmentsOutOfTheCache(t *testing.T) {
	h := newHarness(t, Config{})
	old := filepath.Join(h.svc.cache.dir(), "drafts")
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(old, "d1", "att1.bin"), "one")
	write(filepath.Join(old, "d1", ".att9.tmp"), "half")
	write(filepath.Join(old, "d2", "att2.bin"), "two")
	// A move cut off after the file was in place but before its source was removed.
	write(filepath.Join(old, "d3", "att3.bin"), "three")
	write(filepath.Join(h.svc.draftDir("d3"), "att3.bin"), "three")
	if err := h.svc.cache.Put("msg1aaaaaaaaaaa", []byte("x"), "hello"); err != nil {
		t.Fatal(err)
	}

	h.start()
	for id, want := range map[string]string{"d1/att1.bin": "one", "d2/att2.bin": "two", "d3/att3.bin": "three"} {
		got, err := os.ReadFile(filepath.Join(h.app.DataDir(), "drafts", id))
		if err != nil || string(got) != want {
			t.Errorf("%s after the move: %q %v", id, got, err)
		}
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("mailcache/drafts is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.app.DataDir(), "drafts", "d1", ".att9.tmp")); !os.IsNotExist(err) {
		t.Error("a half-written attachment was moved")
	}
	if !h.svc.cache.Has("msg1aaaaaaaaaaa") {
		t.Error("the move touched the mail cache")
	}
	if err := h.svc.moveLegacyDraftFiles(); err != nil {
		t.Errorf("a second move: %v", err)
	}
}

// The copy the move makes when the cache is on another disk (a rename across disks fails): whole, or not there.
func TestCopyFileReplacesAnUnfinishedCopy(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.bin"), filepath.Join(dir, "out", "a.bin")
	_ = os.WriteFile(src, []byte("sealed bytes"), 0o600)
	_ = os.MkdirAll(filepath.Dir(dst), 0o700)
	_ = os.WriteFile(dst+".moving", []byte("sealed bytes and some more from before"), 0o600)
	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "sealed bytes" {
		t.Errorf("copy = %q %v", got, err)
	}
	if _, err := os.Stat(dst + ".moving"); !os.IsNotExist(err) {
		t.Error("the temporary file stayed")
	}
	if _, err := os.Stat(src); err != nil {
		t.Error("copyFile removed its source; moveFile does that after it")
	}
}

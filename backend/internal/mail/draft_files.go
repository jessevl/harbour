// @file draft_files.go
// @description Where a draft's attachments live: sealed files in <data dir>/drafts/<draft id>/, outside the mail cache.
// The cache is disposable (emptied from Settings, left out of every backup, perhaps on a separate Files disk); a
// draft's attachments exist nowhere else, so they sit beside data.db and every backup carries them, Yard's file backup
// (which leaves out all of mailcache/) included. Files that an older server left in
// mailcache/drafts/ are moved here at the start.
// Used by: draft_sync.go (read, write, remove), supervisor.go (Start runs the move).
package mail

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// draftsDirName is the attachments' directory under the data directory.
const draftsDirName = "drafts"

func (s *Service) draftDir(id string) string {
	return filepath.Join(s.app.DataDir(), draftsDirName, id)
}

// legacyDraftsDir is where the attachments were before: mailcache/drafts/.
func (s *Service) legacyDraftsDir() string { return filepath.Join(s.cache.dir(), draftsDirName) }

// moveLegacyDraftFiles moves every attachment from mailcache/drafts/ to drafts/ and then removes the old directory.
// Each file moves on its own: a rename, or (the cache on another disk) a copy under a temporary name, synced and renamed
// into place, then the source removed. A file already in place is only removed at the source, so a move cut off at any
// point finishes at the next start, and without an old directory there is nothing to do.
func (s *Service) moveLegacyDraftFiles() error {
	old := s.legacyDraftsDir()
	if _, err := os.Stat(old); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	root := filepath.Join(s.app.DataDir(), draftsDirName)
	err := filepath.WalkDir(old, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") && strings.HasSuffix(d.Name(), ".tmp") {
			return os.Remove(p) // a write that never finished (writeAttachment)
		}
		rel, err := filepath.Rel(old, p)
		if err != nil {
			return err
		}
		return moveFile(p, filepath.Join(root, rel))
	})
	if err != nil {
		return fmt.Errorf("move draft attachments: %w", err)
	}
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("remove %s: %w", old, err)
	}
	return nil
}

// moveFile moves src to dst, by a rename when both are on one disk, else by copyFile.
func moveFile(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return os.Remove(src) // in place already: only the source was left
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	return os.Remove(src)
}

// copyFile copies src to dst through dst.moving, synced before it is renamed into place, so dst is whole or absent.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".moving"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("copy %s: %w", filepath.Base(src), err)
	}
	return nil
}

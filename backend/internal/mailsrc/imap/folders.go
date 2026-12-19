// @file folders.go
// @description Folders: LIST with SPECIAL-USE attributes, the role of a folder by attribute and then by name (English and Dutch), and making, renaming and deleting folders.
// Used by: imap.go (Source), internal/mail (roles of a new account's folders through mailsrc.Folder.Role).
package imap

import (
	"context"
	"fmt"
	"path"
	"strings"

	goimap "github.com/emersion/go-imap/v2"

	"harbour/internal/mailsrc"
)

// RoleOf says what a folder is for: its SPECIAL-USE attribute when it has one, else its name (docs/api/mail.md).
func RoleOf(mailboxPath string, attrs []goimap.MailboxAttr) string {
	for _, a := range attrs {
		switch a {
		case goimap.MailboxAttrArchive:
			return mailsrc.RoleArchive
		case goimap.MailboxAttrSent:
			return mailsrc.RoleSent
		case goimap.MailboxAttrDrafts:
			return mailsrc.RoleDrafts
		case goimap.MailboxAttrTrash:
			return mailsrc.RoleTrash
		case goimap.MailboxAttrJunk:
			return mailsrc.RoleJunk
		}
	}
	if strings.EqualFold(mailboxPath, "INBOX") {
		return mailsrc.RoleInbox
	}
	return mailsrc.RoleByName(path.Base(strings.ReplaceAll(mailboxPath, ".", "/")))
}

// Folders lists the selectable folders with their roles, UIDVALIDITY, UIDNEXT, message count and HIGHESTMODSEQ.
func (s *Source) Folders(ctx context.Context) ([]mailsrc.Folder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	var opts *goimap.ListOptions
	if caps := s.c.Caps(); caps.Has(goimap.CapSpecialUse) || caps.Has(goimap.CapListExtended) || caps.Has(goimap.CapIMAP4rev2) {
		opts = &goimap.ListOptions{ReturnSpecialUse: caps.Has(goimap.CapSpecialUse) || caps.Has(goimap.CapIMAP4rev2)}
		if !opts.ReturnSpecialUse {
			opts = nil
		}
	}
	list, err := s.c.List("", "*", opts).Collect()
	if err != nil {
		return nil, wrap(ctx, "list folders", err)
	}
	var out []mailsrc.Folder
	for _, l := range list {
		if hasAttr(l.Attrs, goimap.MailboxAttrNoSelect) || hasAttr(l.Attrs, goimap.MailboxAttrNonExistent) {
			continue
		}
		if l.Delim != 0 {
			s.delim = string(l.Delim)
		}
		f := mailsrc.Folder{ID: l.Mailbox, Path: l.Mailbox, Name: leafName(l.Mailbox, l.Delim), Role: RoleOf(l.Mailbox, l.Attrs)}
		st, err := s.c.Status(l.Mailbox, &goimap.StatusOptions{NumMessages: true, UIDNext: true, UIDValidity: true, HighestModSeq: s.c.Caps().Has(goimap.CapCondStore)}).Wait()
		if err != nil {
			return nil, wrap(ctx, "status "+l.Mailbox, err)
		}
		f.UIDValidity, f.UIDNext, f.HighestModseq = st.UIDValidity, uint32(st.UIDNext), st.HighestModSeq
		if st.NumMessages != nil {
			f.Total = int(*st.NumMessages)
		}
		out = append(out, f)
	}
	return out, nil
}

func hasAttr(attrs []goimap.MailboxAttr, want goimap.MailboxAttr) bool {
	for _, a := range attrs {
		if strings.EqualFold(string(a), string(want)) {
			return true
		}
	}
	return false
}

func leafName(p string, delim rune) string {
	if delim != 0 {
		if i := strings.LastIndex(p, string(delim)); i >= 0 {
			return p[i+1:]
		}
	}
	return p
}

// CreateFolder makes a folder under parent ("" for the top level) and returns it.
func (s *Source) CreateFolder(ctx context.Context, name, parent string) (mailsrc.Folder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	full := name
	if parent != "" {
		full = parent + s.delim + name
	}
	if err := s.c.Create(full, nil).Wait(); err != nil {
		return mailsrc.Folder{}, wrap(ctx, "create folder", err)
	}
	st, err := s.c.Status(full, &goimap.StatusOptions{NumMessages: true, UIDNext: true, UIDValidity: true}).Wait()
	if err != nil {
		return mailsrc.Folder{}, wrap(ctx, "status "+full, err)
	}
	return mailsrc.Folder{ID: full, Path: full, Name: name, Role: mailsrc.RoleByName(name), UIDValidity: st.UIDValidity, UIDNext: uint32(st.UIDNext)}, nil
}

// RenameFolder renames a folder in place (IMAP RENAME, which also renames the folders under it) and returns it.
func (s *Source) RenameFolder(ctx context.Context, f mailsrc.Folder, name string) (mailsrc.Folder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	full := name
	if i := strings.LastIndex(f.Path, s.delim); s.delim != "" && i >= 0 {
		full = f.Path[:i+len(s.delim)] + name
	}
	if err := s.c.Rename(f.Path, full, nil).Wait(); err != nil {
		return mailsrc.Folder{}, wrap(ctx, "rename folder", err)
	}
	st, err := s.c.Status(full, &goimap.StatusOptions{NumMessages: true, UIDNext: true, UIDValidity: true}).Wait()
	if err != nil {
		return mailsrc.Folder{}, wrap(ctx, "status "+full, err)
	}
	return mailsrc.Folder{ID: full, Path: full, Name: name, Role: f.Role, UIDValidity: st.UIDValidity, UIDNext: uint32(st.UIDNext)}, nil
}

// DeleteFolder removes a folder and its messages (IMAP DELETE).
func (s *Source) DeleteFolder(ctx context.Context, f mailsrc.Folder) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()
	if err := s.c.Delete(f.Path).Wait(); err != nil {
		return wrap(ctx, "delete folder", err)
	}
	return nil
}

// errStale is returned for an id from another UIDVALIDITY than the folder has now.
func errStale(id string) error {
	return fmt.Errorf("%w: message %s is from an earlier version of the folder", mailsrc.ErrProtocol, id)
}

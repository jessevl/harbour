// @file folders.go
// @description Mailbox/get and Mailbox/set: the folders of the account with their roles and paths, and creating, renaming and deleting a folder.
// Used by: jmap.go (Source).
package jmap

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"harbour/internal/mailsrc"
)

type mailbox struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ParentID    string `json:"parentId"`
	Role        string `json:"role"`
	SortOrder   int    `json:"sortOrder"`
	TotalEmails int    `json:"totalEmails"`
}

// roles maps JMAP's mailbox roles (RFC 8621 §2) to Harbour's. The others (all, important, flagged, ...) are plain folders.
var roles = map[string]string{
	"inbox": mailsrc.RoleInbox, "archive": mailsrc.RoleArchive, "sent": mailsrc.RoleSent,
	"drafts": mailsrc.RoleDrafts, "trash": mailsrc.RoleTrash, "junk": mailsrc.RoleJunk, "snoozed": mailsrc.RoleSnoozed,
}

// loadMailboxes asks for every mailbox and caches the list.
func (s *Source) loadMailboxes(ctx context.Context) ([]mailbox, error) {
	b := newBatch(capMail)
	id := b.add("Mailbox/get", s.args("ids", nil, "properties", []string{"name", "parentId", "role", "sortOrder", "totalEmails"}))
	ans, err := s.do(ctx, b)
	if err != nil {
		return nil, err
	}
	var out struct {
		List []mailbox `json:"list"`
	}
	if err := ans.decode(id, &out); err != nil {
		return nil, fmt.Errorf("list mailboxes: %w", err)
	}
	s.mu.Lock()
	s.boxes = out.List
	s.mu.Unlock()
	return out.List, nil
}

// pathOf builds "Parent/Child" from the parent links; a cycle (a broken server) stops at 20 levels.
func pathOf(boxes []mailbox, m mailbox) string {
	byID := make(map[string]mailbox, len(boxes))
	for _, b := range boxes {
		byID[b.ID] = b
	}
	parts := []string{m.Name}
	for p, n := m.ParentID, 0; p != "" && n < 20; n++ {
		pm, ok := byID[p]
		if !ok {
			break
		}
		parts = append(parts, pm.Name)
		p = pm.ParentID
	}
	slices.Reverse(parts)
	return strings.Join(parts, "/")
}

func folderOf(boxes []mailbox, m mailbox) mailsrc.Folder {
	return mailsrc.Folder{ID: m.ID, Path: pathOf(boxes, m), Name: m.Name, Role: roleOf(boxes, m), Total: m.TotalEmails}
}

// roleOf is the server's role for the mailbox; a mailbox without one gets the role its name says (English and Dutch, as
// for IMAP) unless the server already named another mailbox for that role, so a server without roles still shows its
// Sent, Drafts and Trash.
func roleOf(boxes []mailbox, m mailbox) string {
	if m.Role != "" {
		return roles[m.Role]
	}
	role := mailsrc.RoleByName(m.Name)
	if role == "" && m.ParentID == "" && strings.EqualFold(m.Name, "inbox") {
		role = mailsrc.RoleInbox
	}
	if role == "" {
		return ""
	}
	for _, b := range boxes {
		if b.Role != "" && roles[b.Role] == role {
			return ""
		}
	}
	return role
}

// Folders lists the mailboxes, in the server's sort order.
func (s *Source) Folders(ctx context.Context) ([]mailsrc.Folder, error) {
	boxes, err := s.loadMailboxes(ctx)
	if err != nil {
		return nil, err
	}
	sorted := slices.Clone(boxes)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].SortOrder < sorted[j].SortOrder })
	out := make([]mailsrc.Folder, len(sorted))
	for i, m := range sorted {
		out[i] = folderOf(boxes, m)
	}
	return out, nil
}

// CreateFolder makes a mailbox, under the folder at path `parent` when it is not "".
func (s *Source) CreateFolder(ctx context.Context, name, parent string) (mailsrc.Folder, error) {
	boxes, err := s.loadMailboxes(ctx)
	if err != nil {
		return mailsrc.Folder{}, err
	}
	props := map[string]any{"name": name, "parentId": nil}
	if parent != "" {
		i := slices.IndexFunc(boxes, func(m mailbox) bool { return pathOf(boxes, m) == parent })
		if i < 0 {
			return mailsrc.Folder{}, fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, parent)
		}
		props["parentId"] = boxes[i].ID
	}
	b := newBatch(capMail)
	id := b.add("Mailbox/set", s.args("create", map[string]any{"n1": props}))
	ans, err := s.do(ctx, b)
	if err != nil {
		return mailsrc.Folder{}, err
	}
	var out setResult
	if err := ans.decode(id, &out); err != nil {
		return mailsrc.Folder{}, fmt.Errorf("create folder %s: %w", name, err)
	}
	if e, bad := out.NotCreated["n1"]; bad {
		return mailsrc.Folder{}, fmt.Errorf("create folder %s: %w", name, e.err())
	}
	made := mailbox{ID: out.Created["n1"].ID, Name: name}
	if pid, _ := props["parentId"].(string); pid != "" {
		made.ParentID = pid
	}
	boxes, err = s.loadMailboxes(ctx)
	if err != nil {
		return mailsrc.Folder{}, err
	}
	for _, m := range boxes {
		if m.ID == made.ID {
			return folderOf(boxes, m), nil
		}
	}
	return folderOf(append(boxes, made), made), nil
}

// setResult is the common answer of a /set method.
type setResult struct {
	Created map[string]struct {
		ID string `json:"id"`
	} `json:"created"`
	Updated      map[string]any      `json:"updated"`
	Destroyed    []string            `json:"destroyed"`
	NotCreated   map[string]setError `json:"notCreated"`
	NotUpdated   map[string]setError `json:"notUpdated"`
	NotDestroyed map[string]setError `json:"notDestroyed"`
}

type setError struct {
	Type              string   `json:"type"`
	Description       string   `json:"description"`
	InvalidRecipients []string `json:"invalidRecipients"`
}

func (e setError) err() error {
	if e.Description != "" {
		return fmt.Errorf("%w: %s: %s", mailsrc.ErrProtocol, e.Type, e.Description)
	}
	return fmt.Errorf("%w: %s", mailsrc.ErrProtocol, e.Type)
}

// RenameFolder gives a mailbox a new name (Mailbox/set update); its id, parent and emails stay.
func (s *Source) RenameFolder(ctx context.Context, f mailsrc.Folder, name string) (mailsrc.Folder, error) {
	b := newBatch(capMail)
	id := b.add("Mailbox/set", s.args("update", map[string]any{f.ID: map[string]any{"name": name}}))
	ans, err := s.do(ctx, b)
	if err != nil {
		return mailsrc.Folder{}, err
	}
	var out setResult
	if err := ans.decode(id, &out); err != nil {
		return mailsrc.Folder{}, fmt.Errorf("rename folder %s: %w", f.Path, err)
	}
	if e, bad := out.NotUpdated[f.ID]; bad {
		return mailsrc.Folder{}, fmt.Errorf("rename folder %s: %w", f.Path, e.err())
	}
	boxes, err := s.loadMailboxes(ctx)
	if err != nil {
		return mailsrc.Folder{}, err
	}
	for _, m := range boxes {
		if m.ID == f.ID {
			return folderOf(boxes, m), nil
		}
	}
	return mailsrc.Folder{}, fmt.Errorf("%w: renamed folder %s is gone", mailsrc.ErrProtocol, f.Path)
}

// DeleteFolder destroys a mailbox with its emails (Mailbox/set destroy with onDestroyRemoveEmails): an email that is
// also in another mailbox only leaves this one.
func (s *Source) DeleteFolder(ctx context.Context, f mailsrc.Folder) error {
	b := newBatch(capMail)
	id := b.add("Mailbox/set", s.args("destroy", []string{f.ID}, "onDestroyRemoveEmails", true))
	ans, err := s.do(ctx, b)
	if err != nil {
		return err
	}
	var out setResult
	if err := ans.decode(id, &out); err != nil {
		return fmt.Errorf("delete folder %s: %w", f.Path, err)
	}
	if e, bad := out.NotDestroyed[f.ID]; bad {
		return fmt.Errorf("delete folder %s: %w", f.Path, e.err())
	}
	if _, err := s.loadMailboxes(ctx); err != nil {
		return err
	}
	return nil
}

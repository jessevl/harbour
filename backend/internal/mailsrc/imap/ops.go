// @file ops.go
// @description The changing and reading operations of the IMAP Source: Fetch (BODY.PEEK[], so \Seen is not set), SetFlags, Move (UID MOVE, else COPY + \Deleted + UID EXPUNGE), Append, Delete and Search.
// Used by: imap.go (Source), internal/mail (thread actions, the mail cache, search).
package imap

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	goimap "github.com/emersion/go-imap/v2"

	"harbour/internal/mailsrc"
)

const searchMax = 200 // results per folder of one provider search

// uidSet turns message ids into a UID set, refusing ids of another UIDVALIDITY.
func uidSet(f mailsrc.Folder, sel *goimap.SelectData, ids []string) (goimap.UIDSet, error) {
	var set goimap.UIDSet
	for _, id := range ids {
		uv, uid, err := ParseID(id)
		if err != nil {
			return set, err
		}
		if uv != sel.UIDValidity {
			return set, errStale(id)
		}
		set.AddNum(uid)
	}
	return set, nil
}

// Fetch returns the whole message without marking it read.
func (s *Source) Fetch(ctx context.Context, f mailsrc.Folder, id string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	sel, err := s.selectFolder(f, false)
	if err != nil {
		return nil, wrap(ctx, "select "+f.Path, err)
	}
	set, err := uidSet(f, sel, []string{id})
	if err != nil {
		return nil, err
	}
	section := &goimap.FetchItemBodySection{Peek: true}
	msgs, err := s.c.Fetch(set, &goimap.FetchOptions{UID: true, BodySection: []*goimap.FetchItemBodySection{section}}).Collect()
	if err != nil {
		return nil, wrap(ctx, "fetch message", err)
	}
	if len(msgs) == 0 {
		return nil, fmt.Errorf("fetch message %s: %w: it is no longer in %s", id, mailsrc.ErrProtocol, f.Name)
	}
	return msgs[0].FindBodySection(section), nil
}

// SetFlags sets and clears flags on messages of f.
func (s *Source) SetFlags(ctx context.Context, f mailsrc.Folder, ids []string, set, clear mailsrc.Flags) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	sel, err := s.selectFolder(f, true)
	if err != nil {
		return wrap(ctx, "select "+f.Path, err)
	}
	uids, err := uidSet(f, sel, ids)
	if err != nil {
		return err
	}
	for _, op := range []struct {
		op    goimap.StoreFlagsOp
		flags []goimap.Flag
	}{{goimap.StoreFlagsAdd, flagList(set)}, {goimap.StoreFlagsDel, flagList(clear)}} {
		if len(op.flags) == 0 {
			continue
		}
		if err := s.c.Store(uids, &goimap.StoreFlags{Op: op.op, Silent: true, Flags: op.flags}, nil).Close(); err != nil {
			return wrap(ctx, "store flags", err)
		}
	}
	return nil
}

// Move moves messages to another folder and returns old id to new id where the server says (UIDPLUS).
func (s *Source) Move(ctx context.Context, from mailsrc.Folder, ids []string, to mailsrc.Folder) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	sel, err := s.selectFolder(from, true)
	if err != nil {
		return nil, wrap(ctx, "select "+from.Path, err)
	}
	uids, err := uidSet(from, sel, ids)
	if err != nil {
		return nil, err
	}
	data, err := s.c.Move(uids, to.Path).Wait()
	if err != nil {
		return nil, wrap(ctx, "move", err)
	}
	out := map[string]string{}
	if data == nil || data.SourceUIDs == nil || data.DestUIDs == nil {
		return out, nil
	}
	src, ok1 := data.SourceUIDs.(goimap.UIDSet)
	dst, ok2 := data.DestUIDs.(goimap.UIDSet)
	if !ok1 || !ok2 {
		return out, nil
	}
	sn, _ := src.Nums()
	dn, _ := dst.Nums()
	if len(sn) == len(dn) {
		for i := range sn {
			out[ID(sel.UIDValidity, sn[i])] = ID(data.UIDValidity, dn[i])
		}
	}
	return out, nil
}

// Append adds a message to f with flags and returns its id (empty when the server gives no UIDPLUS data).
func (s *Source) Append(ctx context.Context, f mailsrc.Folder, raw []byte, flags mailsrc.Flags) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	cmd := s.c.Append(f.Path, int64(len(raw)), &goimap.AppendOptions{Flags: flagList(flags)})
	if _, err := io.Copy(cmd, bytes.NewReader(raw)); err != nil {
		_ = cmd.Close()
		return "", wrap(ctx, "append", err)
	}
	if err := cmd.Close(); err != nil {
		return "", wrap(ctx, "append", err)
	}
	data, err := cmd.Wait()
	if err != nil {
		return "", wrap(ctx, "append", err)
	}
	if data.UID == 0 {
		return "", nil
	}
	return ID(data.UIDValidity, data.UID), nil
}

// Delete removes messages for good: \Deleted, then UID EXPUNGE (UIDPLUS) or EXPUNGE.
func (s *Source) Delete(ctx context.Context, f mailsrc.Folder, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	sel, err := s.selectFolder(f, true)
	if err != nil {
		return wrap(ctx, "select "+f.Path, err)
	}
	uids, err := uidSet(f, sel, ids)
	if err != nil {
		return err
	}
	if err := s.c.Store(uids, &goimap.StoreFlags{Op: goimap.StoreFlagsAdd, Silent: true, Flags: []goimap.Flag{goimap.FlagDeleted}}, nil).Close(); err != nil {
		return wrap(ctx, "mark deleted", err)
	}
	if s.c.Caps().Has(goimap.CapUIDPlus) {
		err = s.c.UIDExpunge(uids).Close()
	} else {
		err = s.c.Expunge().Close()
	}
	return wrap(ctx, "expunge", err)
}

// MarkAllSeen sets \Seen on every unread message of the folder: UID SEARCH UNSEEN, then one STORE.
func (s *Source) MarkAllSeen(ctx context.Context, f mailsrc.Folder) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	if _, err := s.selectFolder(f, true); err != nil {
		return wrap(ctx, "select "+f.Path, err)
	}
	data, err := s.c.UIDSearch(&goimap.SearchCriteria{NotFlag: []goimap.Flag{goimap.FlagSeen}}, nil).Wait()
	if err != nil {
		return wrap(ctx, "search unread in "+f.Path, err)
	}
	uids := data.AllUIDs()
	if len(uids) == 0 {
		return nil
	}
	return wrap(ctx, "store seen", s.c.Store(goimap.UIDSetNum(uids...), &goimap.StoreFlags{Op: goimap.StoreFlagsAdd, Silent: true, Flags: []goimap.Flag{goimap.FlagSeen}}, nil).Close())
}

// Empty deletes everything in the folder for good: UID SEARCH ALL, \Deleted, then UID EXPUNGE (UIDPLUS) or EXPUNGE.
func (s *Source) Empty(ctx context.Context, f mailsrc.Folder) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	if _, err := s.selectFolder(f, true); err != nil {
		return 0, wrap(ctx, "select "+f.Path, err)
	}
	data, err := s.c.UIDSearch(&goimap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return 0, wrap(ctx, "search "+f.Path, err)
	}
	uids := data.AllUIDs()
	if len(uids) == 0 {
		return 0, nil
	}
	set := goimap.UIDSetNum(uids...)
	if err := s.c.Store(set, &goimap.StoreFlags{Op: goimap.StoreFlagsAdd, Silent: true, Flags: []goimap.Flag{goimap.FlagDeleted}}, nil).Close(); err != nil {
		return 0, wrap(ctx, "mark deleted", err)
	}
	if s.c.Caps().Has(goimap.CapUIDPlus) {
		err = s.c.UIDExpunge(set).Close()
	} else {
		err = s.c.Expunge().Close()
	}
	if err != nil {
		return 0, wrap(ctx, "expunge", err)
	}
	return len(uids), nil
}

// Search runs UID SEARCH (TEXT, FROM, TO or CC, SINCE, BEFORE, UNSEEN, FLAGGED) in each folder and returns the envelopes of the first matches. IMAP cannot search
// for attachments, so HasAttachment keeps only the fetched envelopes that have one.
func (s *Source) Search(ctx context.Context, fs []mailsrc.Folder, q mailsrc.Query) ([]mailsrc.Envelope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()

	if q.Empty() {
		return nil, nil
	}
	crit := &goimap.SearchCriteria{}
	if text := strings.TrimSpace(q.Text); text != "" {
		crit.Text = []string{text}
	}
	if from := strings.TrimSpace(q.From); from != "" {
		crit.Header = []goimap.SearchCriteriaHeaderField{{Key: "From", Value: from}}
	}
	if to := strings.TrimSpace(q.To); to != "" {
		crit.Or = append(crit.Or, [2]goimap.SearchCriteria{
			{Header: []goimap.SearchCriteriaHeaderField{{Key: "To", Value: to}}},
			{Header: []goimap.SearchCriteriaHeaderField{{Key: "Cc", Value: to}}},
		})
	}
	// SINCE and BEFORE compare the internal date's day only; the index narrows the hits to the exact time after.
	crit.Since, crit.Before = q.After, q.Before
	if q.Unread {
		crit.NotFlag = append(crit.NotFlag, goimap.FlagSeen)
	}
	if q.Flagged {
		crit.Flag = append(crit.Flag, goimap.FlagFlagged)
	}
	var out []mailsrc.Envelope
	for _, f := range fs {
		sel, err := s.selectFolder(f, false)
		if err != nil {
			return out, wrap(ctx, "select "+f.Path, err)
		}
		data, err := s.c.UIDSearch(crit, nil).Wait()
		if err != nil {
			return out, wrap(ctx, "search "+f.Path, err)
		}
		uids := data.AllUIDs()
		slices.Sort(uids)
		slices.Reverse(uids) // newest first
		if len(uids) > searchMax {
			uids = uids[:searchMax]
		}
		if len(uids) == 0 {
			continue
		}
		envs, err := s.fetchEnvelopes(ctx, sel.UIDValidity, goimap.UIDSetNum(uids...))
		if err != nil {
			return out, err
		}
		for _, e := range envs {
			if !q.HasAttachment || e.HasAttachments {
				out = append(out, e)
			}
		}
	}
	return out, nil
}

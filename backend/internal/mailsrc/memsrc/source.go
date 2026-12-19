// @file source.go
// @description The in-memory mailsrc.Source and mailsrc.Sender over a Box: folders, sync with IMAP's change semantics, fetch, flags, move, append, delete, search, watch, and a Sender that records what it sends.
// Used by: memsrc.go (Dialers).
package memsrc

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"harbour/internal/mailsrc"
)

// Source is the in-memory mailsrc.Source.
type Source struct{ b *Box }

var _ mailsrc.Source = (*Source)(nil)

// Folders lists the folders.
func (s *Source) Folders(context.Context) ([]mailsrc.Folder, error) {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return nil, s.b.failing
	}
	out := make([]mailsrc.Folder, len(s.b.folders))
	for i, f := range s.b.folders {
		out[i] = f.info()
	}
	return out, nil
}

// Sync follows mailsrc.Source's contract; see the IMAP adapter for the same rules.
func (s *Source) Sync(ctx context.Context, fo mailsrc.Folder, since mailsrc.SyncState, window time.Time, limit int) (mailsrc.Changes, error) {
	if err := ctx.Err(); err != nil {
		return mailsrc.Changes{}, err
	}
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return mailsrc.Changes{}, s.b.failing
	}
	s.b.syncs[fo.Path]++
	if err := s.b.folderFail[fo.Path]; err != nil {
		return mailsrc.Changes{}, err
	}
	f := s.b.find(fo.Path)
	if f == nil {
		return mailsrc.Changes{}, fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, fo.Path)
	}
	var out mailsrc.Changes
	if since.UIDValidity != 0 && since.UIDValidity != f.uidValidity {
		out.Reset, since = true, mailsrc.SyncState{}
	}
	out.State = mailsrc.SyncState{UIDValidity: f.uidValidity, LastUID: since.LastUID, HighestModseq: f.modseq}
	if since.LastUID > 0 {
		for _, m := range f.msgs {
			if m.uid <= since.LastUID && m.modseq > since.HighestModseq {
				out.Flags = append(out.Flags, mailsrc.FlagChange{ID: id(f, m.uid), Flags: m.flags})
			}
		}
		have := map[string]bool{}
		for _, m := range f.msgs {
			have[id(f, m.uid)] = true
		}
		for _, k := range since.Known {
			if !have[k] && strings.HasPrefix(k, fmt.Sprintf("%d:", f.uidValidity)) {
				out.Gone = append(out.Gone, k)
			}
		}
	}
	var fresh []*message
	for _, m := range f.msgs {
		if m.uid > since.LastUID && (since.LastUID > 0 || window.IsZero() || !m.arrived.Before(window)) {
			fresh = append(fresh, m)
		}
	}
	truncated := limit > 0 && len(fresh) > limit
	if truncated {
		fresh = fresh[:limit]
	}
	for _, m := range fresh {
		out.New = append(out.New, envelope(f, m))
	}
	if truncated {
		out.State.LastUID = fresh[len(fresh)-1].uid
	} else {
		out.State.LastUID = max(out.State.LastUID, f.nextUID-1)
	}
	return out, nil
}

// Fetch returns the raw message.
func (s *Source) Fetch(_ context.Context, fo mailsrc.Folder, msgID string) ([]byte, error) {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return nil, s.b.failing
	}
	s.b.fetches[msgID]++
	f := s.b.find(fo.Path)
	if f == nil {
		return nil, fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, fo.Path)
	}
	m, err := f.byID(msgID)
	if err != nil {
		return nil, err
	}
	return bytes.Clone(m.raw), nil
}

// SetFlags sets and clears flags.
func (s *Source) SetFlags(_ context.Context, fo mailsrc.Folder, ids []string, set, clear mailsrc.Flags) error {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return s.b.failing
	}
	f := s.b.find(fo.Path)
	if f == nil {
		return fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, fo.Path)
	}
	for _, want := range ids {
		m, err := f.byID(want)
		if err != nil {
			return err
		}
		m.flags = mailsrc.Flags{
			Seen:     (m.flags.Seen || set.Seen) && !clear.Seen,
			Flagged:  (m.flags.Flagged || set.Flagged) && !clear.Flagged,
			Answered: (m.flags.Answered || set.Answered) && !clear.Answered,
			Draft:    (m.flags.Draft || set.Draft) && !clear.Draft,
		}
		f.modseq++
		m.modseq = f.modseq
	}
	s.b.notify()
	return nil
}

// Move moves messages and maps old ids to new ones.
func (s *Source) Move(_ context.Context, from mailsrc.Folder, ids []string, to mailsrc.Folder) (map[string]string, error) {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return nil, s.b.failing
	}
	src, dst := s.b.find(from.Path), s.b.find(to.Path)
	if src == nil || dst == nil {
		return nil, fmt.Errorf("%w: no such folder", mailsrc.ErrProtocol)
	}
	out := map[string]string{}
	for _, want := range ids {
		m, err := src.byID(want)
		if err != nil {
			return out, err
		}
		nm := s.b.add(dst, m.raw, m.flags, m.arrived)
		out[want] = id(dst, nm.uid)
	}
	s.b.remove(src, ids)
	return out, nil
}

// Append adds a message to a folder.
func (s *Source) Append(_ context.Context, fo mailsrc.Folder, raw []byte, flags mailsrc.Flags) (string, error) {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return "", s.b.failing
	}
	f := s.b.find(fo.Path)
	if f == nil {
		return "", fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, fo.Path)
	}
	return id(f, s.b.add(f, raw, flags, time.Now()).uid), nil
}

// Delete removes messages for good.
func (s *Source) Delete(_ context.Context, fo mailsrc.Folder, ids []string) error {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return s.b.failing
	}
	f := s.b.find(fo.Path)
	if f == nil {
		return fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, fo.Path)
	}
	s.b.remove(f, ids)
	return nil
}

// MarkAllSeen sets Seen on every message of the folder.
func (s *Source) MarkAllSeen(_ context.Context, fo mailsrc.Folder) error {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return s.b.failing
	}
	f := s.b.find(fo.Path)
	if f == nil {
		return fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, fo.Path)
	}
	for _, m := range f.msgs {
		if !m.flags.Seen {
			m.flags.Seen = true
			f.modseq++
			m.modseq = f.modseq
		}
	}
	s.b.notify()
	return nil
}

// Empty deletes every message of the folder for good.
func (s *Source) Empty(_ context.Context, fo mailsrc.Folder) (int, error) {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return 0, s.b.failing
	}
	f := s.b.find(fo.Path)
	if f == nil {
		return 0, fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, fo.Path)
	}
	n := len(f.msgs)
	f.msgs = nil
	f.modseq++
	s.b.notify()
	return n, nil
}

// CreateFolder adds a folder.
func (s *Source) CreateFolder(_ context.Context, name, parent string) (mailsrc.Folder, error) {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return mailsrc.Folder{}, s.b.failing
	}
	path := name
	if parent != "" {
		path = parent + "/" + name
	}
	if s.b.find(path) != nil {
		return mailsrc.Folder{}, fmt.Errorf("%w: %s exists", mailsrc.ErrProtocol, path)
	}
	f := &folder{path: path, uidValidity: 1, nextUID: 1}
	s.b.folders = append(s.b.folders, f)
	return f.info(), nil
}

// RenameFolder renames a folder (and the folders under it) in place; its messages and UIDVALIDITY stay.
func (s *Source) RenameFolder(_ context.Context, fo mailsrc.Folder, name string) (mailsrc.Folder, error) {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return mailsrc.Folder{}, s.b.failing
	}
	f := s.b.find(fo.Path)
	if f == nil {
		return mailsrc.Folder{}, fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, fo.Path)
	}
	if name == "" || strings.Contains(name, "/") {
		return mailsrc.Folder{}, fmt.Errorf("%w: bad folder name %q", mailsrc.ErrProtocol, name)
	}
	path := name
	if i := strings.LastIndex(f.path, "/"); i >= 0 {
		path = f.path[:i+1] + name
	}
	if s.b.find(path) != nil {
		return mailsrc.Folder{}, fmt.Errorf("%w: %s exists", mailsrc.ErrProtocol, path)
	}
	old := f.path
	for _, o := range s.b.folders {
		if o.path == old || strings.HasPrefix(o.path, old+"/") {
			o.path = path + strings.TrimPrefix(o.path, old)
		}
	}
	return f.info(), nil
}

// DeleteFolder removes a folder and its messages. A folder with a role cannot be deleted.
func (s *Source) DeleteFolder(_ context.Context, fo mailsrc.Folder) error {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return s.b.failing
	}
	i := slices.IndexFunc(s.b.folders, func(f *folder) bool { return f.path == fo.Path })
	if i < 0 {
		return fmt.Errorf("%w: no folder %s", mailsrc.ErrProtocol, fo.Path)
	}
	if s.b.folders[i].role != "" {
		return fmt.Errorf("%w: %s cannot be deleted", mailsrc.ErrProtocol, fo.Path)
	}
	s.b.folders = slices.Delete(s.b.folders, i, i+1)
	s.b.notify()
	return nil
}

// Search finds messages whose text contains the words (case-insensitive, every word) and that match the rest of the
// query.
func (s *Source) Search(_ context.Context, fs []mailsrc.Folder, q mailsrc.Query) ([]mailsrc.Envelope, error) {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return nil, s.b.failing
	}
	if q.Empty() {
		return nil, nil
	}
	words := strings.Fields(strings.ToLower(q.Text))
	from := strings.ToLower(strings.TrimSpace(q.From))
	var out []mailsrc.Envelope
	for _, fo := range fs {
		f := s.b.find(fo.Path)
		if f == nil {
			continue
		}
		for i := len(f.msgs) - 1; i >= 0; i-- {
			low := strings.ToLower(string(f.msgs[i].raw))
			if !all(low, words) {
				continue
			}
			env := envelope(f, f.msgs[i])
			if from != "" && !strings.Contains(strings.ToLower(env.From.Email), from) {
				continue
			}
			if q.HasAttachment && !env.HasAttachments || !matchesMore(env, f.msgs[i], q) {
				continue
			}
			out = append(out, env)
		}
	}
	return out, nil
}

// matchesMore checks the recipient, date and flag parts of a query.
func matchesMore(env mailsrc.Envelope, m *message, q mailsrc.Query) bool {
	if to := strings.ToLower(strings.TrimSpace(q.To)); to != "" {
		found := false
		for _, a := range slices.Concat(env.To, env.Cc) {
			found = found || strings.Contains(strings.ToLower(a.Email+" "+a.Name), to)
		}
		if !found {
			return false
		}
	}
	if !q.After.IsZero() && m.arrived.Before(q.After) || !q.Before.IsZero() && !m.arrived.Before(q.Before) {
		return false
	}
	return !(q.Unread && env.Flags.Seen) && !(q.Flagged && !env.Flags.Flagged)
}

func all(text string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// Watch blocks until ctx ends, calling changed whenever the mailbox changes. Box.DropWatches ends it with an error.
func (s *Source) Watch(ctx context.Context, _ mailsrc.Folder, changed func()) error {
	ch := make(chan struct{}, 1)
	drop := make(chan error, 1)
	s.b.mu.Lock()
	if err := s.b.watchFail; err != nil {
		s.b.mu.Unlock()
		return err
	}
	s.b.wake[ch] = struct{}{}
	s.b.drops[drop] = struct{}{}
	s.b.mu.Unlock()
	defer func() {
		s.b.mu.Lock()
		delete(s.b.wake, ch)
		delete(s.b.drops, drop)
		s.b.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-drop:
			return err
		case <-ch:
			changed()
		}
	}
}

// Close does nothing: a Source holds no connection.
func (s *Source) Close() error { return nil }

// Sender is the in-memory mailsrc.Sender; it records what it is given.
type Sender struct{ b *Box }

var _ mailsrc.Sender = (*Sender)(nil)

// Send records the message, or refuses it for a refused recipient.
func (s *Sender) Send(_ context.Context, from string, rcpt []string, raw []byte) error {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.failing != nil {
		return s.b.failing
	}
	if len(rcpt) == 0 {
		return fmt.Errorf("%w: no recipients", mailsrc.ErrRejected)
	}
	for _, r := range rcpt {
		if s.b.refuse[strings.ToLower(r)] {
			return &mailsrc.RejectedError{Address: r, Detail: "550 No such user"}
		}
	}
	s.b.outgoing = append(s.b.outgoing, Outgoing{From: from, Rcpt: slices.Clone(rcpt), Raw: bytes.Clone(raw)})
	return nil
}

// Close does nothing.
func (s *Sender) Close() error { return nil }

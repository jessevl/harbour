// @file sync.go
// @description Sync: new messages (envelope, flags, size, body structure and a few headers, in batches of 500), flag changes (CONDSTORE's CHANGEDSINCE, else the last 1,000 UIDs), expunged messages (UID SEARCH ALL against the ids the caller holds) and a changed UIDVALIDITY.
// Used by: imap.go (Source), internal/mail's workers.
package imap

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/textproto"

	"harbour/internal/mailsrc"
)

const (
	batchSize     = 500
	flagWindowMax = 1000
)

// wantedHeaders are fetched with each new message; the rest of the header comes with Fetch.
var wantedHeaders = []string{"References", "In-Reply-To", "List-Id", "List-Unsubscribe", "Precedence", "Auto-Submitted"}

// ID is the id of a message: "<uidvalidity>:<uid>".
func ID(uidValidity uint32, uid goimap.UID) string {
	return strconv.FormatUint(uint64(uidValidity), 10) + ":" + strconv.FormatUint(uint64(uid), 10)
}

// ParseID splits an id made by ID.
func ParseID(id string) (uidValidity uint32, uid goimap.UID, err error) {
	a, b, ok := strings.Cut(id, ":")
	v, err1 := strconv.ParseUint(a, 10, 32)
	u, err2 := strconv.ParseUint(b, 10, 32)
	if !ok || err1 != nil || err2 != nil || u == 0 {
		return 0, 0, fmt.Errorf("%w: bad message id %q", mailsrc.ErrProtocol, id)
	}
	return uint32(v), goimap.UID(u), nil
}

// Sync lists what changed in f since `since`; see mailsrc.Source.
func (s *Source) Sync(ctx context.Context, f mailsrc.Folder, since mailsrc.SyncState, window time.Time, limit int) (mailsrc.Changes, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.guard(ctx)()
	if err := ctx.Err(); err != nil { // a call that starts cancelled does not start
		return mailsrc.Changes{}, err
	}

	sel, err := s.selectFolder(f, false)
	if err != nil {
		return mailsrc.Changes{}, wrap(ctx, "select "+f.Path, err)
	}
	var out mailsrc.Changes
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if since.UIDValidity != 0 && since.UIDValidity != sel.UIDValidity {
		out.Reset = true
		since = mailsrc.SyncState{}
	}
	out.State = mailsrc.SyncState{UIDValidity: sel.UIDValidity, LastUID: since.LastUID, HighestModseq: sel.HighestModSeq}

	// Flags and expunged messages first, from what the caller holds.
	if since.LastUID > 0 {
		if out.Flags, err = s.flagChanges(ctx, sel, since); err != nil {
			return out, err
		}
	}

	if err := ctx.Err(); err != nil {
		return out, err
	}
	// New messages.
	uids, err := s.newUIDs(ctx, sel, since, window)
	if err != nil {
		return out, err
	}
	if since.LastUID > 0 {
		if out.Gone, err = s.gone(ctx, sel, since, len(uids)); err != nil {
			return out, err
		}
	}
	truncated := false
	if limit > 0 && len(uids) > limit {
		uids, truncated = uids[:limit], true
	}
	for start := 0; start < len(uids); start += batchSize {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		end := min(start+batchSize, len(uids))
		envs, err := s.fetchEnvelopes(ctx, sel.UIDValidity, goimap.UIDSetNum(uids[start:end]...))
		if err != nil {
			return out, err
		}
		out.New = append(out.New, envs...)
	}
	if err := ctx.Err(); err != nil { // a cancelled call never reports success
		return out, err
	}
	switch {
	case len(uids) > 0 && truncated:
		out.State.LastUID = uint32(uids[len(uids)-1])
	case sel.UIDNext > 0:
		out.State.LastUID = max(out.State.LastUID, uint32(sel.UIDNext)-1)
	}
	return out, nil
}

// newUIDs returns the UIDs after since.LastUID (and, on the first index, after the window), ascending.
func (s *Source) newUIDs(ctx context.Context, sel *goimap.SelectData, since mailsrc.SyncState, window time.Time) ([]goimap.UID, error) {
	if sel.NumMessages == 0 || (since.LastUID > 0 && sel.UIDNext > 0 && uint32(sel.UIDNext) <= since.LastUID+1) {
		return nil, nil
	}
	crit := &goimap.SearchCriteria{}
	if since.LastUID > 0 {
		var set goimap.UIDSet
		set.AddRange(goimap.UID(since.LastUID+1), 0)
		crit.UID = []goimap.UIDSet{set}
	} else if !window.IsZero() {
		crit.Since = window
	}
	data, err := s.c.UIDSearch(crit, nil).Wait()
	if err != nil {
		return nil, wrap(ctx, "search new messages", err)
	}
	all := data.AllUIDs()
	// "n:*" always matches the last message, even when it is older than n.
	all = slices.DeleteFunc(all, func(u goimap.UID) bool { return uint32(u) <= since.LastUID })
	slices.Sort(all)
	return all, nil
}

// flagChanges finds messages whose flags changed.
func (s *Source) flagChanges(ctx context.Context, sel *goimap.SelectData, since mailsrc.SyncState) ([]mailsrc.FlagChange, error) {
	opts := &goimap.FetchOptions{UID: true, Flags: true}
	var set goimap.UIDSet
	if s.c.Caps().Has(goimap.CapCondStore) && since.HighestModseq > 0 {
		if sel.HighestModSeq == since.HighestModseq {
			return nil, nil
		}
		opts.ModSeq, opts.ChangedSince = true, since.HighestModseq
		set.AddRange(1, 0)
	} else {
		// Without CONDSTORE: the flags of the last 1,000 messages the caller holds.
		uids := knownUIDs(since.Known, sel.UIDValidity)
		if len(uids) == 0 {
			return nil, nil
		}
		if len(uids) > flagWindowMax {
			uids = uids[len(uids)-flagWindowMax:]
		}
		set.AddNum(uids...)
	}
	msgs, err := s.c.Fetch(set, opts).Collect()
	if err != nil {
		return nil, wrap(ctx, "fetch flags", err)
	}
	out := make([]mailsrc.FlagChange, 0, len(msgs))
	for _, m := range msgs {
		if uint32(m.UID) > since.LastUID || m.UID == 0 {
			continue
		}
		out = append(out, mailsrc.FlagChange{ID: ID(sel.UIDValidity, m.UID), Flags: flagsOf(m.Flags)})
	}
	return out, nil
}

// gone lists the ids in since.Known that the server no longer has. A search is only needed when the message count
// is not exactly what the caller holds plus what is new.
func (s *Source) gone(ctx context.Context, sel *goimap.SelectData, since mailsrc.SyncState, newCount int) ([]string, error) {
	if len(since.Known) == 0 || int(sel.NumMessages) == len(since.Known)+newCount {
		return nil, nil
	}
	data, err := s.c.UIDSearch(&goimap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return nil, wrap(ctx, "search for removed messages", err)
	}
	have := map[goimap.UID]bool{}
	for _, u := range data.AllUIDs() {
		have[u] = true
	}
	var gone []string
	for _, id := range since.Known {
		uv, uid, err := ParseID(id)
		if err != nil || uv != sel.UIDValidity {
			continue
		}
		if !have[uid] {
			gone = append(gone, id)
		}
	}
	return gone, nil
}

func knownUIDs(known []string, uv uint32) []goimap.UID {
	var uids []goimap.UID
	for _, id := range known {
		if v, u, err := ParseID(id); err == nil && v == uv {
			uids = append(uids, u)
		}
	}
	slices.Sort(uids)
	return uids
}

// fetchEnvelopes fetches the index data of the given UIDs of the selected folder.
func (s *Source) fetchEnvelopes(ctx context.Context, uv uint32, set goimap.UIDSet) ([]mailsrc.Envelope, error) {
	msgs, err := s.c.Fetch(set, &goimap.FetchOptions{
		UID: true, Flags: true, Envelope: true, RFC822Size: true, InternalDate: true,
		BodyStructure: &goimap.FetchItemBodyStructure{Extended: true},
		BodySection:   []*goimap.FetchItemBodySection{{Specifier: goimap.PartSpecifierHeader, HeaderFields: wantedHeaders, Peek: true}},
	}).Collect()
	if err != nil {
		return nil, wrap(ctx, "fetch envelopes", err)
	}
	slices.SortFunc(msgs, func(a, b *imapclient.FetchMessageBuffer) int { return int(a.UID) - int(b.UID) })
	out := make([]mailsrc.Envelope, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, envelopeOf(uv, m))
	}
	return out, nil
}

func flagsOf(fl []goimap.Flag) mailsrc.Flags {
	var f mailsrc.Flags
	for _, x := range fl {
		switch {
		case strings.EqualFold(string(x), string(goimap.FlagSeen)):
			f.Seen = true
		case strings.EqualFold(string(x), string(goimap.FlagFlagged)):
			f.Flagged = true
		case strings.EqualFold(string(x), string(goimap.FlagAnswered)):
			f.Answered = true
		case strings.EqualFold(string(x), string(goimap.FlagDraft)):
			f.Draft = true
		}
	}
	return f
}

func flagList(f mailsrc.Flags) []goimap.Flag {
	var out []goimap.Flag
	if f.Seen {
		out = append(out, goimap.FlagSeen)
	}
	if f.Flagged {
		out = append(out, goimap.FlagFlagged)
	}
	if f.Answered {
		out = append(out, goimap.FlagAnswered)
	}
	if f.Draft {
		out = append(out, goimap.FlagDraft)
	}
	return out
}

func envelopeOf(uv uint32, m *imapclient.FetchMessageBuffer) mailsrc.Envelope {
	e := mailsrc.Envelope{ID: ID(uv, m.UID), UID: uint32(m.UID), Size: m.RFC822Size, Flags: flagsOf(m.Flags), Date: m.InternalDate}
	if env := m.Envelope; env != nil {
		e.Subject = env.Subject
		if !env.Date.IsZero() {
			e.Date = env.Date
		}
		e.MessageID = bracket(env.MessageID)
		if len(env.InReplyTo) > 0 {
			e.InReplyTo = bracket(env.InReplyTo[0])
		}
		if len(env.From) > 0 {
			e.From = addressOf(env.From[0])
		}
		e.To, e.Cc, e.ReplyTo = addressesOf(env.To), addressesOf(env.Cc), addressesOf(env.ReplyTo)
	}
	hdr := m.FindBodySection(&goimap.FetchItemBodySection{Specifier: goimap.PartSpecifierHeader, HeaderFields: wantedHeaders, Peek: true})
	e.Headers = map[string]string{}
	if h, err := textproto.ReadHeader(bufio.NewReader(bytes.NewReader(hdr))); err == nil {
		for _, k := range []string{"List-Id", "List-Unsubscribe", "Precedence", "Auto-Submitted"} {
			if v := strings.TrimSpace(h.Get(k)); v != "" {
				e.Headers[k] = v
			}
		}
		e.References = splitIDs(h.Get("References"))
		if e.InReplyTo == "" {
			if ids := splitIDs(h.Get("In-Reply-To")); len(ids) > 0 {
				e.InReplyTo = ids[0]
			}
		}
	}
	if m.BodyStructure != nil {
		e.HasAttachments, e.Calendar = inspect(m.BodyStructure)
	}
	return e
}

// inspect finds attachments and a calendar part (and its iMIP method) in a body structure.
func inspect(bs goimap.BodyStructure) (attachments bool, method string) {
	bs.Walk(func(_ []int, part goimap.BodyStructure) bool {
		sp, ok := part.(*goimap.BodyStructureSinglePart)
		if !ok {
			return true
		}
		if mailsrc.IsCalendarFile(sp.MediaType(), sp.Filename()) {
			method = strings.ToUpper(sp.Params["method"])
			if method == "" {
				method = "PUBLISH"
			}
			return false
		}
		if d := sp.Disposition(); d != nil && strings.EqualFold(d.Value, "attachment") {
			attachments = true
		} else if sp.Filename() != "" && sp.MediaType() != "text/plain" && sp.MediaType() != "text/html" && !strings.HasPrefix(sp.MediaType(), "image/") {
			attachments = true
		}
		return false
	})
	return attachments, method
}

func addressOf(a goimap.Address) mailsrc.Address {
	return mailsrc.Address{Name: a.Name, Email: strings.ToLower(a.Addr())}
}

func addressesOf(in []goimap.Address) []mailsrc.Address {
	var out []mailsrc.Address
	for _, a := range in {
		if a.Addr() != "" {
			out = append(out, addressOf(a))
		}
	}
	return out
}

func bracket(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || strings.HasPrefix(id, "<") {
		return id
	}
	return "<" + id + ">"
}

func splitIDs(v string) []string {
	var ids []string
	for _, f := range strings.Fields(v) {
		if strings.HasPrefix(f, "<") && strings.HasSuffix(f, ">") {
			ids = append(ids, f)
		}
	}
	if len(ids) > 50 {
		ids = ids[len(ids)-50:]
	}
	return ids
}

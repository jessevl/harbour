// @file ops.go
// @description Fetch (blob download), SetFlags, Move, Append (blob upload and Email/import), Delete and Search over JMAP.
// Used by: jmap.go (Source).
//
// Message ids are JMAP email ids, which do not change when a message moves, so Move maps every id to itself.
package jmap

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"harbour/internal/mailsrc"
)

// Fetch downloads the whole message. Downloading never sets $seen.
func (s *Source) Fetch(ctx context.Context, f mailsrc.Folder, id string) ([]byte, error) {
	b := newBatch(capMail)
	cid := b.add("Email/get", s.args("ids", []string{id}, "properties", []string{"blobId"}))
	ans, err := s.do(ctx, b)
	if err != nil {
		return nil, err
	}
	var out struct {
		List []struct {
			BlobID string `json:"blobId"`
		} `json:"list"`
		NotFound []string `json:"notFound"`
	}
	if err := ans.decode(cid, &out); err != nil {
		return nil, fmt.Errorf("fetch %s: %w", id, err)
	}
	if len(out.List) == 0 || out.List[0].BlobID == "" {
		return nil, fmt.Errorf("%w: message %s is no longer in %s", mailsrc.ErrProtocol, id, f.Path)
	}
	r := strings.NewReplacer("{accountId}", url.PathEscape(s.sess.accountID), "{blobId}", url.PathEscape(out.List[0].BlobID),
		"{type}", url.QueryEscape("message/rfc822"), "{name}", url.PathEscape("message.eml"))
	raw, err := s.send(ctx, "GET", r.Replace(s.sess.DownloadURL), "", nil, maxDownload)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", id, err)
	}
	return raw, nil
}

// emailSet runs one Email/set with `update` patches (id to patch) and/or ids to destroy.
func (s *Source) emailSet(ctx context.Context, update map[string]map[string]any, destroy []string) error {
	kv := []any{}
	if len(update) > 0 {
		kv = append(kv, "update", update)
	}
	if len(destroy) > 0 {
		kv = append(kv, "destroy", destroy)
	}
	b := newBatch(capMail)
	id := b.add("Email/set", s.args(kv...))
	ans, err := s.do(ctx, b)
	if err != nil {
		return err
	}
	var out setResult
	if err := ans.decode(id, &out); err != nil {
		return err
	}
	for k, e := range out.NotUpdated {
		return fmt.Errorf("update %s: %w", k, e.err())
	}
	for k, e := range out.NotDestroyed {
		if e.Type == "notFound" {
			continue // already gone
		}
		return fmt.Errorf("delete %s: %w", k, e.err())
	}
	return nil
}

// SetFlags sets and clears keywords.
func (s *Source) SetFlags(ctx context.Context, _ mailsrc.Folder, ids []string, set, clear mailsrc.Flags) error {
	if len(ids) == 0 {
		return nil
	}
	upd := make(map[string]map[string]any, len(ids))
	for _, id := range ids {
		p := map[string]any{}
		keywordPatch(p, set, clear)
		upd[id] = p
	}
	return s.emailSet(ctx, upd, nil)
}

// Move takes messages out of one mailbox and puts them in another.
func (s *Source) Move(ctx context.Context, from mailsrc.Folder, ids []string, to mailsrc.Folder) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	upd := make(map[string]map[string]any, len(ids))
	for _, id := range ids {
		upd[id] = map[string]any{"mailboxIds/" + from.ID: nil, "mailboxIds/" + to.ID: true}
		out[id] = id
	}
	if err := s.emailSet(ctx, upd, nil); err != nil {
		return nil, fmt.Errorf("move: %w", err)
	}
	return out, nil
}

// Delete destroys messages for good.
func (s *Source) Delete(ctx context.Context, _ mailsrc.Folder, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return s.emailSet(ctx, nil, ids)
}

// sweepPage is how many messages one round of MarkAllSeen or Empty takes; sweepMax stops a provider whose query never
// empties.
const (
	sweepPage = 500
	sweepMax  = 400
)

// sweep queries the folder (with `extra` filter conditions) in pages and runs `each` on every page until the query is
// empty, so messages that the change takes out of the filter do not shift the paging. It returns how many it handled.
func (s *Source) sweep(ctx context.Context, f mailsrc.Folder, extra map[string]any, each func(ids []string) error) (int, error) {
	filter := map[string]any{"inMailbox": f.ID}
	for k, v := range extra {
		filter[k] = v
	}
	total := 0
	for round := 0; round < sweepMax; round++ {
		b := newBatch(capMail)
		qid := b.add("Email/query", s.args("filter", filter, "limit", sweepPage))
		ans, err := s.do(ctx, b)
		if err != nil {
			return total, err
		}
		var out struct {
			IDs []string `json:"ids"`
		}
		if err := ans.decode(qid, &out); err != nil {
			return total, fmt.Errorf("list %s: %w", f.Path, err)
		}
		if len(out.IDs) == 0 {
			return total, nil
		}
		if err := each(out.IDs); err != nil {
			return total, err
		}
		total += len(out.IDs)
	}
	return total, fmt.Errorf("%w: %s does not empty", mailsrc.ErrProtocol, f.Path)
}

// MarkAllSeen sets $seen on every message of the mailbox that lacks it.
func (s *Source) MarkAllSeen(ctx context.Context, f mailsrc.Folder) error {
	_, err := s.sweep(ctx, f, map[string]any{"notKeyword": "$seen"}, func(ids []string) error {
		upd := make(map[string]map[string]any, len(ids))
		for _, id := range ids {
			upd[id] = map[string]any{"keywords/$seen": true}
		}
		return s.emailSet(ctx, upd, nil)
	})
	return err
}

// Empty destroys every message in the mailbox for good.
func (s *Source) Empty(ctx context.Context, f mailsrc.Folder) (int, error) {
	return s.sweep(ctx, f, nil, func(ids []string) error { return s.emailSet(ctx, nil, ids) })
}

// upload puts raw into a blob and returns its id.
func (s *Source) upload(ctx context.Context, raw []byte) (string, error) {
	u := strings.NewReplacer("{accountId}", url.PathEscape(s.sess.accountID)).Replace(s.sess.UploadURL)
	data, err := s.send(ctx, "POST", u, "message/rfc822", raw, 1<<20)
	if err != nil {
		return "", fmt.Errorf("upload: %w", err)
	}
	var out struct {
		BlobID string `json:"blobId"`
	}
	if err := json.Unmarshal(data, &out); err != nil || out.BlobID == "" {
		return "", fmt.Errorf("%w: the upload gave no blob id", mailsrc.ErrProtocol)
	}
	return out.BlobID, nil
}

// Append imports a message into a mailbox with flags and returns its id.
func (s *Source) Append(ctx context.Context, f mailsrc.Folder, raw []byte, flags mailsrc.Flags) (string, error) {
	blob, err := s.upload(ctx, bytes.Clone(raw))
	if err != nil {
		return "", err
	}
	kw := map[string]bool{}
	for name, on := range map[string]bool{"$seen": flags.Seen, "$flagged": flags.Flagged, "$answered": flags.Answered, "$draft": flags.Draft} {
		if on {
			kw[name] = true
		}
	}
	b := newBatch(capMail)
	id := b.add("Email/import", s.args("emails", map[string]any{"i1": map[string]any{
		"blobId": blob, "mailboxIds": map[string]bool{f.ID: true}, "keywords": kw,
	}}))
	ans, err := s.do(ctx, b)
	if err != nil {
		return "", err
	}
	var out setResult
	if err := ans.decode(id, &out); err != nil {
		return "", fmt.Errorf("append to %s: %w", f.Path, err)
	}
	if e, bad := out.NotCreated["i1"]; bad {
		return "", fmt.Errorf("append to %s: %w", f.Path, e.err())
	}
	return out.Created["i1"].ID, nil
}

// Search finds messages in the folders that match the query (words, sender, recipient, attachment, received
// after or before, unread, starred), newest first (at most 200).
func (s *Source) Search(ctx context.Context, fs []mailsrc.Folder, q mailsrc.Query) ([]mailsrc.Envelope, error) {
	if q.Empty() || len(fs) == 0 {
		return nil, nil
	}
	var in []map[string]any
	for _, f := range fs {
		in = append(in, map[string]any{"inMailbox": f.ID})
	}
	conds := []any{map[string]any{"operator": "OR", "conditions": in}}
	if t := strings.TrimSpace(q.Text); t != "" {
		conds = append(conds, map[string]any{"text": t})
	}
	if f := strings.TrimSpace(q.From); f != "" {
		conds = append(conds, map[string]any{"from": f})
	}
	if t := strings.TrimSpace(q.To); t != "" {
		conds = append(conds, map[string]any{"operator": "OR", "conditions": []any{map[string]any{"to": t}, map[string]any{"cc": t}}})
	}
	if q.HasAttachment {
		conds = append(conds, map[string]any{"hasAttachment": true})
	}
	if !q.After.IsZero() {
		conds = append(conds, map[string]any{"after": q.After.UTC().Format(time.RFC3339)})
	}
	if !q.Before.IsZero() {
		conds = append(conds, map[string]any{"before": q.Before.UTC().Format(time.RFC3339)})
	}
	if q.Unread {
		conds = append(conds, map[string]any{"notKeyword": "$seen"})
	}
	if q.Flagged {
		conds = append(conds, map[string]any{"hasKeyword": "$flagged"})
	}
	filter := map[string]any{"operator": "AND", "conditions": conds}
	b := newBatch(capMail)
	qid := b.add("Email/query", s.args("filter", filter, "sort", []map[string]any{{"property": "receivedAt", "isAscending": false}}, "limit", 200))
	gid := b.add("Email/get", s.args("#ids", ref(qid, "Email/query", "/ids"), "properties", emailProps, "bodyProperties", bodyProps))
	ans, err := s.do(ctx, b)
	if err != nil {
		return nil, err
	}
	var query struct {
		IDs []string `json:"ids"`
	}
	if err := ans.decode(qid, &query); err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	var got struct {
		List []email `json:"list"`
	}
	if err := ans.decode(gid, &got); err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	byID := make(map[string]email, len(got.List))
	for _, e := range got.List {
		byID[e.ID] = e
	}
	var out []mailsrc.Envelope
	for _, id := range query.IDs {
		if e, ok := byID[id]; ok {
			out = append(out, e.envelope())
		}
	}
	return out, nil
}

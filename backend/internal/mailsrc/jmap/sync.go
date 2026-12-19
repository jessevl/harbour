// @file sync.go
// @description Sync: the first listing of a folder in pages (Email/query, oldest first, with Email/get in the same request) and the changes after it (Email/changes, then Email/get of what changed), with cannotCalculateChanges turned into Changes.Reset.
// Used by: jmap.go (Source), internal/mail's workers.
//
// JMAP states belong to the whole Email type, not to a folder, so each folder keeps the state it was last synced at in
// SyncState.JMAPState. While the first listing is still being paged, that string also carries the id of the last
// message listed ("<state>|<id>"; ids never contain "|"), so the next call goes on after it; the state in it is the one
// taken before the first page, so mail that arrives meanwhile is found by the changes that follow.
// After the first listing, a message the caller does not hold (SyncState.Known) is new, also when it moved into the folder; one it holds is a flag change.
// With Known nil every changed message is new.
package jmap

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"harbour/internal/mailsrc"
)

const maxChangeRounds = 200

// splitState separates the Email state from the paging cursor.
func splitState(s string) (state, cursor string) {
	if i := strings.LastIndex(s, "|"); i >= 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

// Sync lists what changed in f since `since`; see mailsrc.Source.
func (s *Source) Sync(ctx context.Context, f mailsrc.Folder, since mailsrc.SyncState, window time.Time, limit int) (mailsrc.Changes, error) {
	if since.JMAPState == "" {
		return s.firstPage(ctx, f, "", "", window, limit, false)
	}
	state, cursor := splitState(since.JMAPState)
	if cursor != "" {
		return s.firstPage(ctx, f, state, cursor, window, limit, false)
	}
	return s.changes(ctx, f, state, since.Known, window, limit)
}

// firstPage lists one page of the folder, oldest first. state and cursor are "" for the first page.
func (s *Source) firstPage(ctx context.Context, f mailsrc.Folder, state, cursor string, window time.Time, limit int, reset bool) (mailsrc.Changes, error) {
	filter := map[string]any{"inMailbox": f.ID}
	if !window.IsZero() {
		filter["after"] = window.UTC().Format(time.RFC3339)
	}
	q := s.args("filter", filter, "sort", []map[string]any{{"property": "receivedAt", "isAscending": true}})
	if cursor != "" {
		q["anchor"], q["anchorOffset"] = cursor, 1
	}
	if limit > 0 {
		q["limit"] = limit
	}
	b := newBatch(capMail)
	qid := b.add("Email/query", q)
	gid := b.add("Email/get", s.args("#ids", ref(qid, "Email/query", "/ids"), "properties", emailProps, "bodyProperties", bodyProps))
	ans, err := s.do(ctx, b)
	if err != nil {
		return mailsrc.Changes{}, err
	}
	var query struct {
		IDs []string `json:"ids"`
	}
	if err := ans.decode(qid, &query); err != nil {
		var me *MethodError
		if cursor != "" && errors.As(err, &me) && me.Type == "anchorNotFound" {
			// The message the paging stood on is gone; list the folder again from its start.
			return s.firstPage(ctx, f, "", "", window, limit, true)
		}
		return mailsrc.Changes{}, fmt.Errorf("list %s: %w", f.Path, err)
	}
	var got struct {
		State string  `json:"state"`
		List  []email `json:"list"`
	}
	if err := ans.decode(gid, &got); err != nil {
		return mailsrc.Changes{}, fmt.Errorf("read %s: %w", f.Path, err)
	}
	if state == "" {
		state = got.State
	}
	byID := make(map[string]email, len(got.List))
	for _, e := range got.List {
		byID[e.ID] = e
	}
	out := mailsrc.Changes{Reset: reset, State: mailsrc.SyncState{JMAPState: state}}
	for _, id := range query.IDs {
		if e, ok := byID[id]; ok {
			out.New = append(out.New, e.envelope())
		}
	}
	if limit > 0 && len(query.IDs) >= limit {
		out.State.JMAPState = state + "|" + query.IDs[len(query.IDs)-1]
	}
	return out, nil
}

// changes finds what happened to the folder's messages since state.
func (s *Source) changes(ctx context.Context, f mailsrc.Folder, state string, known []string, window time.Time, limit int) (mailsrc.Changes, error) {
	var created, updated, destroyed []string
	cur := state
	for round := 0; ; round++ {
		if round >= maxChangeRounds {
			return mailsrc.Changes{}, fmt.Errorf("%w: the changes of %s do not end", mailsrc.ErrProtocol, f.Path)
		}
		b := newBatch(capMail)
		id := b.add("Email/changes", s.args("sinceState", cur, "maxChanges", s.sess.maxGet))
		ans, err := s.do(ctx, b)
		if err != nil {
			return mailsrc.Changes{}, err
		}
		var ch struct {
			NewState       string   `json:"newState"`
			HasMoreChanges bool     `json:"hasMoreChanges"`
			Created        []string `json:"created"`
			Updated        []string `json:"updated"`
			Destroyed      []string `json:"destroyed"`
		}
		if err := ans.decode(id, &ch); err != nil {
			var me *MethodError
			if errors.As(err, &me) && me.Type == "cannotCalculateChanges" {
				// The server no longer knows our state: the folder is listed again from its start.
				return s.firstPage(ctx, f, "", "", window, limit, true)
			}
			return mailsrc.Changes{}, fmt.Errorf("changes of %s: %w", f.Path, err)
		}
		created, updated, destroyed = append(created, ch.Created...), append(updated, ch.Updated...), append(destroyed, ch.Destroyed...)
		cur = ch.NewState
		if !ch.HasMoreChanges {
			break
		}
	}
	out := mailsrc.Changes{State: mailsrc.SyncState{JMAPState: cur}}
	have := make(map[string]bool, len(known))
	for _, k := range known {
		have[k] = true
	}
	for _, id := range destroyed {
		if have[id] {
			out.Gone = append(out.Gone, id)
		}
	}
	emails, missing, err := s.getEmails(ctx, append(created, updated...))
	if err != nil {
		return mailsrc.Changes{}, fmt.Errorf("read changes of %s: %w", f.Path, err)
	}
	for _, id := range missing {
		if have[id] {
			out.Gone = append(out.Gone, id)
		}
	}
	sort.SliceStable(emails, func(i, j int) bool { return emails[i].ReceivedAt.Before(emails[j].ReceivedAt) })
	for _, e := range emails {
		switch {
		case !e.MailboxIDs[f.ID]:
			if have[e.ID] {
				out.Gone = append(out.Gone, e.ID) // moved to another folder
			}
		case have[e.ID]:
			out.Flags = append(out.Flags, mailsrc.FlagChange{ID: e.ID, Flags: flagsOf(e.Keywords)})
		default:
			out.New = append(out.New, e.envelope())
		}
	}
	return out, nil
}

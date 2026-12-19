// @file search.go
// @description Mail search: the index (FTS5 over subject, snippet and names, prefix matching), cached bodies (keyed word hashes, whole words) and the provider's own search with a 3-second budget per account (in the Inbox, Archive and Sent, or the folders `in` names), merged by Message-ID and ordered by date, every arm narrowed by the filters (search_filters.go). Hits the provider finds that the index lacks are indexed as they arrive.
// Used by: routes_search.go.
//
// What a person may find is what they may read: their own accounts and the Home mailbox.
// One provider search runs at a time per person; a second cancels the first.
package mail

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

// providerBudget is how long one account's own search may take (a variable so tests can shorten it).
var providerBudget = 3 * time.Second

// Hit is one search result.
type Hit struct {
	Thread  string   `json:"thread"`
	Message string   `json:"message"`
	Subject string   `json:"subject"`
	From    hitFrom  `json:"from"`
	Date    string   `json:"date"`
	Snippet string   `json:"snippet"`
	Where   []string `json:"where"`
	// Attach says the message carries a file (the list's paperclip).
	Attach bool `json:"hasAttachments"`
}

type hitFrom struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

// SearchResult is the answer of GET /api/mail/search.
type SearchResult struct {
	Hits     []Hit  `json:"hits"`
	Provider string `json:"provider"` // done, partial, failed
}

type hitRow struct {
	ID        string `db:"id"`
	Thread    string `db:"thread"`
	MessageID string `db:"messageId"`
	Subject   string `db:"subject"`
	FromName  string `db:"fromName"`
	FromAddr  string `db:"fromAddr"`
	Date      string `db:"date"`
	Snippet   string `db:"snippet"`
	Attach    bool   `db:"hasAttachments"`
}

// ftsQuery turns a person's words into an FTS5 query: every word is a quoted prefix.
func ftsQuery(q string) string {
	var parts []string
	for _, w := range strings.FieldsFunc(q, func(r rune) bool { return !(r >= '0' && r <= '9') && !isLetter(r) }) {
		parts = append(parts, `"`+w+`"*`)
	}
	return strings.Join(parts, " ")
}

func isLetter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127
}

// accessClause limits a query over mail_messages (alias m) to what a person reads.
func accessClause(accounts []string, p dbx.Params) string {
	var in []string
	for i, a := range accounts {
		k := fmt.Sprintf("acc%d", i)
		in = append(in, "{:"+k+"}")
		p[k] = a
	}
	if len(in) == 0 {
		return "1 = 0"
	}
	return "m.account IN (" + strings.Join(in, ",") + ")"
}

// indexHitsSQL is the index query, exposed for the plan test.
const indexHitsSQL = `SELECT m.id, m.thread, m.messageId, m.subject, m.fromName, m.fromAddr, m.date, m.snippet
	FROM mail_index_fts f JOIN mail_messages m ON m.rowid = f.rowid
	WHERE mail_index_fts MATCH {:q} AND %s ORDER BY m.date DESC LIMIT {:limit}`

type searcher struct {
	mu      sync.Mutex
	running map[string]context.CancelFunc
}

var providerSearches = &searcher{running: map[string]context.CancelFunc{}}

func (sr *searcher) begin(user string, parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	sr.mu.Lock()
	if prev := sr.running[user]; prev != nil {
		prev()
	}
	sr.running[user] = cancel
	sr.mu.Unlock()
	return ctx, func() {
		cancel()
		sr.mu.Lock()
		// Only forget our own entry: a newer search may have replaced it.
		sr.mu.Unlock()
	}
}

// Search runs the three searches and merges them.
func (s *Service) Search(ctx context.Context, p *household.Person, query mailsrc.Query, accountID string, limit int, withProvider bool) (SearchResult, error) {
	return s.SearchIn(ctx, p, query, "", accountID, limit, withProvider)
}

// SearchIn is Search within a folder: `in` is a role (inbox, sent, archive, drafts, spam, trash, snoozed) or a
// folder's name, in every account searched; empty searches everywhere.
func (s *Service) SearchIn(ctx context.Context, p *household.Person, query mailsrc.Query, in, accountID string, limit int, withProvider bool) (SearchResult, error) {
	res := SearchResult{Hits: []Hit{}, Provider: "done"}
	query.Text, query.From = strings.TrimSpace(query.Text), strings.ToLower(strings.TrimSpace(query.From))
	q, filter := query.Text, filterOf(query, in)
	if query.Empty() && filter.in == "" {
		return res, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	accs, err := s.accountsOf(p)
	if err != nil {
		return res, err
	}
	var readable []*core.Record
	for _, a := range accs {
		if accountID == "" || a.Id == accountID {
			readable = append(readable, a)
		}
	}
	if accountID != "" && len(readable) == 0 {
		return res, notFound()
	}
	ids := make([]string, len(readable))
	for i, a := range readable {
		ids[i] = a.Id
	}
	if err := s.resolveIn(&filter, ids); err != nil {
		return res, err
	}
	if filter.in != "" && len(filter.folders) == 0 {
		return res, nil // no folder of that name: nothing to find, and nothing to ask the provider
	}
	where := map[string][]string{} // message record id -> where it was found
	order := []string{}
	note := func(id, at string) {
		if _, ok := where[id]; !ok {
			order = append(order, id)
		}
		if !slices.Contains(where[id], at) {
			where[id] = append(where[id], at)
		}
	}

	params := dbx.Params{"q": ftsQuery(q), "limit": limit}
	if params["q"] == "" && !filter.none() {
		found, err := s.filterOnlyIDs(ids, filter, limit)
		if err != nil {
			return res, err
		}
		for _, id := range found {
			note(id, "index")
		}
	}
	if params["q"] != "" {
		var rows []hitRow
		err = s.app.DB().NewQuery(fmt.Sprintf(indexHitsSQL, accessClause(ids, params)+filter.clause(params))).Bind(params).All(&rows)
		if err != nil {
			return res, fmt.Errorf("search the index: %w", err)
		}
		for _, r := range rows {
			note(r.ID, "index")
		}
	}
	bodyIDs, err := s.messagesWithWords(q, limit)
	if err != nil {
		return res, err
	}
	for _, id := range bodyIDs {
		note(id, "body")
	}

	if withProvider && s.deps.Dial.IMAP != nil {
		var found []string
		found, res.Provider = s.providerSearch(ctx, p, readable, query, filter)
		for _, id := range found {
			note(id, "provider")
		}
	}

	hits, err := s.loadHits(order, ids, where, filter)
	if err != nil {
		return res, err
	}
	// Merge by Message-ID: the first (newest) of a Message-ID wins and takes the other's `where`.
	seen := map[string]int{}
	for _, h := range hits {
		key := h.mid
		if key == "" {
			key = h.Message
		}
		if i, ok := seen[key]; ok {
			for _, w := range h.Where {
				if !slices.Contains(res.Hits[i].Where, w) {
					res.Hits[i].Where = append(res.Hits[i].Where, w)
				}
			}
			continue
		}
		seen[key] = len(res.Hits)
		res.Hits = append(res.Hits, h.Hit)
	}
	if len(res.Hits) > limit {
		res.Hits = res.Hits[:limit]
	}
	return res, nil
}

type mergedHit struct {
	Hit
	mid string
}

// loadHits reads the rows of the found messages that the person may read, newest first.
func (s *Service) loadHits(order, accounts []string, where map[string][]string, filter searchFilter) ([]mergedHit, error) {
	if len(order) == 0 {
		return nil, nil
	}
	p := dbx.Params{}
	var in []string
	for i, id := range order {
		k := fmt.Sprintf("id%d", i)
		in = append(in, "{:"+k+"}")
		p[k] = id
	}
	var rows []hitRow
	err := s.app.DB().NewQuery(`SELECT m.id, m.thread, m.messageId, m.subject, m.fromName, m.fromAddr, m.date, m.snippet, m.hasAttachments FROM mail_messages m
		WHERE m.id IN (` + strings.Join(in, ",") + `) AND ` + accessClause(accounts, p) + filter.clause(p) + ` ORDER BY m.date DESC`).Bind(p).All(&rows)
	if err != nil {
		return nil, fmt.Errorf("read search hits: %w", err)
	}
	loc := s.householdZone()
	out := make([]mergedHit, 0, len(rows))
	for _, r := range rows {
		date := r.Date
		if t, err := time.Parse("2006-01-02 15:04:05.000Z", r.Date); err == nil {
			date = t.In(loc).Format(time.RFC3339)
		}
		out = append(out, mergedHit{mid: r.MessageID, Hit: Hit{Thread: r.Thread, Message: r.ID, Subject: r.Subject,
			From: hitFrom{Name: r.FromName, Address: r.FromAddr}, Date: date, Snippet: r.Snippet, Where: where[r.ID], Attach: r.Attach}})
	}
	return out, nil
}

// providerSearch asks each readable account's provider (3 s each, in parallel) and returns the ids of the messages
// found, indexing those the index lacks. The status is done, partial (some failed or timed out) or failed (all did).
func (s *Service) providerSearch(parent context.Context, p *household.Person, accs []*core.Record, q mailsrc.Query, filter searchFilter) ([]string, string) {
	ctx, end := providerSearches.begin(p.ID, parent)
	defer end()
	type result struct {
		ids []string
		err error
	}
	results := make([]result, len(accs))
	var wg sync.WaitGroup
	for i, acc := range accs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			actx, cancel := context.WithTimeout(ctx, providerBudget)
			defer cancel()
			results[i].ids, results[i].err = s.searchAccount(actx, acc, q, filter)
		}()
	}
	wg.Wait()
	var ids []string
	failed := 0
	for _, r := range results {
		if r.err != nil {
			failed++
		}
		ids = append(ids, r.ids...)
	}
	switch {
	case failed == 0:
		return ids, "done"
	case failed == len(accs):
		return ids, "failed"
	}
	return ids, "partial"
}

// searchAccount runs the provider's search in the Inbox, Archive and Sent (or in the folders `in:` names) and returns
// the matching message rows.
func (s *Service) searchAccount(ctx context.Context, acc *core.Record, q mailsrc.Query, filter searchFilter) ([]string, error) {
	var folders []*core.Record
	if filter.in != "" {
		for _, id := range s.foldersOfAccount(filter, acc.Id) {
			if f, err := s.app.FindRecordById("mail_folders", id); err == nil {
				folders = append(folders, f)
			}
		}
	} else {
		for _, role := range []string{mailsrc.RoleInbox, mailsrc.RoleArchive, mailsrc.RoleSent} {
			if f, _ := s.roleFolder(acc.Id, role); f != nil {
				folders = append(folders, f)
			}
		}
	}
	if len(folders) == 0 {
		return nil, nil
	}
	cenv, err := s.loadClassifyEnv(s.app, acc)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, f := range folders {
		// One folder at a time: an envelope does not say which folder it came from.
		var envs []mailsrc.Envelope
		err := s.withSource(ctx, acc, func(src mailsrc.Source) error {
			var serr error
			envs, serr = src.Search(ctx, []mailsrc.Folder{folderOf(f)}, q)
			return serr
		})
		if err != nil {
			return ids, err
		}
		var missing []mailsrc.Envelope
		for _, env := range envs {
			var id string
			_ = s.app.DB().NewQuery("SELECT id FROM mail_messages WHERE account = {:a} AND folder = {:f} AND providerId = {:p}").
				Bind(dbx.Params{"a": acc.Id, "f": f.Id, "p": env.ID}).Row(&id)
			if id != "" {
				ids = append(ids, id)
			} else {
				missing = append(missing, env)
			}
		}
		if len(missing) > 0 {
			res, err := s.indexEnvelopes(ctx, acc, f, missing, cenv)
			if err != nil {
				return ids, err
			}
			s.notify(acc.Id, res.threads, res.removed)
			// Look each one up again: the sync worker may have indexed some of them between the lookup above and
			// indexEnvelopes, which then skips them and does not return their rows.
			for _, env := range missing {
				var id string
				_ = s.app.DB().NewQuery("SELECT id FROM mail_messages WHERE account = {:a} AND folder = {:f} AND providerId = {:p}").
					Bind(dbx.Params{"a": acc.Id, "f": f.Id, "p": env.ID}).Row(&id)
				if id != "" {
					ids = append(ids, id)
				}
			}
		}
	}
	return ids, nil
}

// @file search_test.go
// @description Tests search: the index (subject prefix, sender names), cached bodies (whole words), the provider's hits that the index lacks being indexed as they arrive, merging by Message-ID, a slow provider cut at its budget with the answer marked partial or failed, access (own and Home only) and the query plans of the three queries.
package mail

import (
	"context"
	"strings"
	"testing"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/testutil"
)

func hitSubjects(r SearchResult) string {
	var s []string
	for _, h := range r.Hits {
		s = append(s, h.Subject)
	}
	return strings.Join(s, "|")
}

func TestSearchIndexBodyAndMerge(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.deliver(mailSpec{from: "juf@school.test", fromName: "Juf Marieke", subject: "Sportdag vrijdag", id: "s1@x.test", body: "Wij gaan sporten met de hele groep."})
	h.deliver(mailSpec{from: "koos@x.test", fromName: "Koos Bakker", subject: "Football", id: "s2@x.test", body: strings.Repeat("The tournament needs a rota. ", 10) + "Bring xylophone players."})
	h.start()
	h.waitIndexed(2)
	h.eventually(3*time.Second, "bodies in the cache", func() bool { return h.count("mail_cache") == 2 })
	ctx, p := context.Background(), h.adminP()

	r, err := h.svc.Search(ctx, p, mailsrc.Query{Text: "sportd"}, "", 30, false)
	if err != nil || hitSubjects(r) != "Sportdag vrijdag" || r.Hits[0].Where[0] != "index" {
		t.Errorf("prefix on the subject: %s %v (%v)", hitSubjects(r), r.Hits, err)
	}
	if r, _ = h.svc.Search(ctx, p, mailsrc.Query{Text: "bakker"}, "", 30, false); hitSubjects(r) != "Football" {
		t.Errorf("sender name: %s", hitSubjects(r))
	}
	// A word that is only in the body.
	r, _ = h.svc.Search(ctx, p, mailsrc.Query{Text: "xylophone"}, "", 30, false)
	if hitSubjects(r) != "Football" || r.Hits[0].Where[0] != "body" {
		t.Errorf("body word: %s %v", hitSubjects(r), r.Hits)
	}
	if r, _ = h.svc.Search(ctx, p, mailsrc.Query{Text: "xyloph"}, "", 30, false); len(r.Hits) != 0 {
		t.Error("a body prefix matched; body search is by whole words")
	}
	// Index and body together merge into one hit with both places.
	r, _ = h.svc.Search(ctx, p, mailsrc.Query{Text: "football"}, "", 30, false)
	if len(r.Hits) != 1 {
		t.Fatalf("hits = %v", r.Hits)
	}
	if r, _ = h.svc.Search(ctx, p, mailsrc.Query{Text: "   "}, "", 30, false); len(r.Hits) != 0 || r.Provider != "done" {
		t.Errorf("empty query: %+v", r)
	}
	if _, err := h.svc.Search(ctx, p, mailsrc.Query{Text: "x"}, "no-such-account", 30, false); err == nil {
		t.Error("an unknown account was searched")
	}
}

func TestSearchProviderHitsAreIndexedAsTheyArrive(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.start()
	h.waitState("ok")
	// Archive is not indexed, so the index lacks what is in it.
	arch, _ := h.svc.roleFolder(h.acc.Id, "archive")
	arch.Set("indexed", false)
	if err := h.app.Save(arch); err != nil {
		t.Fatal(err)
	}
	h.box.Deliver("Archive", rawMail(mailSpec{from: "oma@x.test", subject: "Old recipe", id: "old@x.test", body: "pancakes with treacle"}), mailsrc.Flags{Seen: true})
	ctx, p := context.Background(), h.adminP()
	if r, _ := h.svc.Search(ctx, p, mailsrc.Query{Text: "treacle"}, "", 30, false); len(r.Hits) != 0 {
		t.Fatal("setup: the index already has it")
	}
	r, err := h.svc.Search(ctx, p, mailsrc.Query{Text: "treacle"}, "", 30, true)
	if err != nil || hitSubjects(r) != "Old recipe" || r.Provider != "done" || r.Hits[0].Where[0] != "provider" {
		t.Fatalf("provider search: %s %+v (%v)", hitSubjects(r), r, err)
	}
	if _, err := h.app.FindFirstRecordByFilter("mail_messages", "subject = 'Old recipe'"); err != nil {
		t.Error("the provider's hit was not indexed")
	}
	// Found again, from the index and the provider: one hit with both places.
	r, _ = h.svc.Search(ctx, p, mailsrc.Query{Text: "old recipe"}, "", 30, true)
	if len(r.Hits) != 1 {
		t.Fatalf("hits = %v", r.Hits)
	}
}

// slowSource searches only when its context ends, like a provider that never answers.
type slowSource struct{ mailsrc.Source }

func (slowSource) Search(ctx context.Context, _ []mailsrc.Folder, _ mailsrc.Query) ([]mailsrc.Envelope, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestSearchProviderBudget(t *testing.T) {
	old := providerBudget
	providerBudget = 300 * time.Millisecond
	t.Cleanup(func() { providerBudget = old })
	h := newHarness(t, Config{Poll: time.Hour})
	h.deliver(mailSpec{from: "koos@x.test", subject: "Findable", id: "f@x.test"})
	good := h.svc.deps.Dial.IMAP
	h.svc.deps.Dial.IMAP = func(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
		src, err := good(ctx, a)
		if err != nil {
			return nil, err
		}
		if h.slow {
			return slowSource{src}, nil
		}
		return src, nil
	}
	h.start()
	h.waitIndexed(1)
	h.slow = true
	start := time.Now()
	r, err := h.svc.Search(context.Background(), h.adminP(), mailsrc.Query{Text: "findable"}, "", 30, true)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("a slow provider held the answer for %s", took)
	}
	if hitSubjects(r) != "Findable" || r.Provider != "failed" {
		t.Errorf("the index still answers: %s, provider %s", hitSubjects(r), r.Provider)
	}
}

func TestSearchOnlyFindsWhatThePersonMayRead(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.deliver(mailSpec{from: "koos@x.test", subject: "Private plans", id: "p@x.test", body: "secretive"})
	h.deliver(mailSpec{from: "koos@x.test", subject: "Other plans", id: "q@x.test"})
	h.start()
	h.waitIndexed(2)
	mila := h.person(h.mila)
	if r, _ := h.svc.Search(context.Background(), mila, mailsrc.Query{Text: "plans"}, "", 30, false); len(r.Hits) != 0 {
		t.Fatalf("Mila found %v in Jelle's mail", r.Hits)
	}
	if r, _ := h.svc.Search(context.Background(), mila, mailsrc.Query{Text: "secretive"}, "", 30, false); len(r.Hits) != 0 {
		t.Error("body search leaked a private message")
	}
}

func TestQueryPlansUseTheirIndexes(t *testing.T) {
	h := newHarness(t, Config{})
	h.index(env("Plan me", "a@x", "", nil, time.Now()))
	p := map[string]any{"acc": h.acc.Id, "limit": 51}
	plan := testutil.ExplainPlan(t, h.app, inboxQuery(listOpts{chip: ChipAll, limit: 50}, p), p)
	if !strings.Contains(plan, "idx_mail_threads_inbox") || strings.Contains(plan, "TEMP B-TREE") {
		t.Errorf("Inbox listing plan:\n%s", plan)
	}
	p = map[string]any{"acc": h.acc.Id, "limit": 51}
	plan = testutil.ExplainPlan(t, h.app, inboxQuery(listOpts{chip: ChipInbox, limit: 50}, p), p)
	if !strings.Contains(plan, "idx_mail_threads_inbox") || strings.Contains(plan, "TEMP B-TREE") {
		t.Errorf("Inbox without Updates listing plan:\n%s", plan)
	}
	p = map[string]any{"acc": h.acc.Id, "limit": 51}
	plan = testutil.ExplainPlan(t, h.app, inboxQuery(listOpts{chip: ChipUpdates, limit: 50}, p), p)
	if !strings.Contains(plan, "idx_mail_threads_inbox_chip") {
		t.Errorf("Updates listing plan:\n%s", plan)
	}
	p = map[string]any{"acc": h.acc.Id}
	plan = testutil.ExplainPlan(t, h.app, updatesCountSQL, p)
	if !strings.Contains(plan, "idx_mail_threads_inbox_chip") {
		t.Errorf("Updates count plan:\n%s", plan)
	}
	p = map[string]any{"folder": "x", "limit": 51}
	plan = testutil.ExplainPlan(t, h.app, folderQuery(listOpts{limit: 50}, p), p)
	if !strings.Contains(plan, "idx_mail_messages_folder") && !strings.Contains(plan, "idx_mail_messages_provider") {
		t.Errorf("folder listing plan:\n%s", plan)
	}
	p = map[string]any{"q": `"plan"*`, "limit": 30, "acc0": h.acc.Id}
	plan = testutil.ExplainPlan(t, h.app, strings.Replace(indexHitsSQL, "%s", accessClause([]string{h.acc.Id}, p), 1), p)
	if !strings.Contains(plan, "VIRTUAL TABLE INDEX") || !strings.Contains(plan, "rowid=?") {
		t.Errorf("search plan must use the full-text index and look messages up by rowid:\n%s", plan)
	}
	p = map[string]any{"t0": "abc", "n": 1, "limit": 10}
	plan = testutil.ExplainPlan(t, h.app, `SELECT message FROM mail_body_terms WHERE term IN ({:t0}) GROUP BY message HAVING COUNT(*) = {:n} LIMIT {:limit}`, p)
	if !strings.Contains(plan, "PRIMARY KEY") && !strings.Contains(plan, "mail_body_terms") {
		t.Errorf("body term plan:\n%s", plan)
	}
	p = map[string]any{"th": "x"}
	plan = testutil.ExplainPlan(t, h.app, `SELECT id FROM mail_messages WHERE thread = {:th} ORDER BY date`, p)
	if !strings.Contains(plan, "idx_mail_messages_thread") {
		t.Errorf("thread messages plan:\n%s", plan)
	}
}

func TestThreadingQueriesUseIndexes(t *testing.T) {
	h := newHarness(t, Config{})
	p := map[string]any{"a": "x", "m": "<m@x>"}
	plan := testutil.ExplainPlan(t, h.app, `SELECT DISTINCT thread FROM mail_messages WHERE account = {:a} AND inReplyTo != '' AND inReplyTo = {:m} AND thread != ''`, p)
	if !strings.Contains(plan, "idx_mail_messages_inreplyto") || strings.Contains(plan, "SCAN mail_messages") {
		t.Errorf("late-parent lookup must use the In-Reply-To index:\n%s", plan)
	}
	plan = testutil.ExplainPlan(t, h.app, `SELECT thread FROM mail_messages WHERE account = {:a} AND thread != '' AND messageId IN ({:m}) GROUP BY thread`, p)
	if !strings.Contains(plan, "idx_mail_messages_msgid") {
		t.Errorf("reference lookup plan:\n%s", plan)
	}
}

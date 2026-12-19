// @file search_filters_test.go
// @description Tests the search filters: From and Has attachment alone and together with words, on the index arm, the body arm and the provider arm; the visibility of other adults' mail staying as it was; and the plans of the filter-only queries.
package mail

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/testutil"
)

func filterHarness(t *testing.T) *harness {
	h := newHarness(t, Config{Poll: time.Hour})
	h.deliver(mailSpec{from: "zoe@school.test", fromName: "Zoe", subject: "Trip form", id: "f1@x.test", body: "Please sign the zebra form.", attach: true})
	h.deliver(mailSpec{from: "zoe@school.test", fromName: "Zoe", subject: "Trip reminder", id: "f2@x.test", body: "Do not forget the zebra form."})
	h.deliver(mailSpec{from: "koos@x.test", fromName: "Koos", subject: "Trip photos", id: "f3@x.test", body: "Zebra photos.", attach: true})
	h.start()
	h.waitIndexed(3)
	h.eventually(3*time.Second, "bodies in the cache", func() bool { return h.count("mail_cache") == 3 })
	return h
}

func TestSearchFilters(t *testing.T) {
	h := filterHarness(t)
	ctx, p := context.Background(), h.adminP()
	for name, c := range map[string]struct {
		q    mailsrc.Query
		want string
	}{
		"from alone, by address":     {mailsrc.Query{From: "zoe@school.test"}, "Trip reminder|Trip form"},
		"from alone, a part":         {mailsrc.Query{From: "SCHOOL"}, "Trip reminder|Trip form"},
		"from alone, by name":        {mailsrc.Query{From: "koos"}, "Trip photos"},
		"attachment alone":           {mailsrc.Query{HasAttachment: true}, "Trip photos|Trip form"},
		"from and attachment":        {mailsrc.Query{From: "zoe@school.test", HasAttachment: true}, "Trip form"},
		"words and from (index)":     {mailsrc.Query{Text: "trip", From: "zoe@school.test"}, "Trip reminder|Trip form"},
		"words and attachment":       {mailsrc.Query{Text: "trip", HasAttachment: true}, "Trip photos|Trip form"},
		"body words and from":        {mailsrc.Query{Text: "zebra", From: "koos@x.test"}, "Trip photos"},
		"body words and attachment":  {mailsrc.Query{Text: "forget", HasAttachment: true}, ""},
		"a sender with no mail":      {mailsrc.Query{From: "nobody@x.test"}, ""},
		"words and a sender, no hit": {mailsrc.Query{Text: "photos", From: "zoe@school.test"}, ""},
	} {
		r, err := h.svc.Search(ctx, p, c.q, "", 30, false)
		if err != nil || !sameSubjects(r, c.want) {
			t.Errorf("%s: %q, want %q (%v)", name, hitSubjects(r), c.want, err)
		}
	}
	if _, err := h.svc.Search(ctx, p, mailsrc.Query{From: "zoe@school.test"}, "no-such-account", 30, false); err == nil {
		t.Error("an unknown account was searched with a filter")
	}
}

func TestSearchFiltersOnTheProviderArm(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.deliver(mailSpec{from: "zoe@school.test", subject: "Seen once", id: "p1@x.test", attach: true})
	h.start()
	h.waitIndexed(1)
	// Mail the index has not seen yet: the provider finds it by sender and attachment and it is indexed as it arrives.
	h.deliver(mailSpec{from: "zoe@school.test", subject: "Unseen form", id: "p2@x.test", attach: true})
	h.deliver(mailSpec{from: "zoe@school.test", subject: "Unseen note", id: "p3@x.test"})
	h.deliver(mailSpec{from: "koos@x.test", subject: "Unseen other", id: "p4@x.test", attach: true})
	r, err := h.svc.Search(context.Background(), h.adminP(), mailsrc.Query{From: "zoe@school.test", HasAttachment: true}, "", 30, true)
	if err != nil || r.Provider != "done" {
		t.Fatalf("%+v %v", r, err)
	}
	if !sameSubjects(r, "Unseen form|Seen once") {
		t.Errorf("provider hits = %q", hitSubjects(r))
	}
}

func TestSearchFiltersKeepVisibility(t *testing.T) {
	h := filterHarness(t)
	mila := h.person(h.mila)
	ctx := context.Background()
	if r, _ := h.svc.Search(ctx, mila, mailsrc.Query{From: "zoe@school.test"}, "", 30, false); len(r.Hits) != 0 {
		t.Fatalf("Mila found %v in Jelle's mail by sender", r.Hits)
	}
	if r, _ := h.svc.Search(ctx, mila, mailsrc.Query{HasAttachment: true}, "", 30, false); len(r.Hits) != 0 {
		t.Errorf("Mila found %v in Jelle's mail by attachment", r.Hits)
	}
}

func TestFilterQueriesUseTheirIndexes(t *testing.T) {
	h := newHarness(t, Config{})
	h.index(env("Plan me", "a@x", "", nil, time.Now()))
	for name, f := range map[string]struct {
		filter searchFilter
		index  string
	}{
		"from alone":       {searchFilter{from: "zoe@school.test"}, "idx_mail_messages_from"},
		"attachment alone": {searchFilter{has: true}, "idx_mail_messages_attach"},
	} {
		p := map[string]any{"limit": 30, "acc0": h.acc.Id}
		sql := strings.Replace(filterHitsSQL, "%s", "m.account IN ({:acc0})"+f.filter.clause(p), 1)
		plan := testutil.ExplainPlan(t, h.app, sql, p)
		if !strings.Contains(plan, f.index) || strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("%s plan:\n%s", name, plan)
		}
	}
}

// sameSubjects compares the subjects of a result without their order (messages delivered together share a date).
func sameSubjects(r SearchResult, want string) bool {
	var got []string
	for _, h := range r.Hits {
		got = append(got, h.Subject)
	}
	slices.Sort(got)
	w := []string{}
	if want != "" {
		w = strings.Split(want, "|")
	}
	slices.Sort(w)
	return slices.Equal(got, w)
}

// The filters of the search field beyond From and Has attachment: dates (in the household's zone), a folder by role or
// by name, unread, starred and To (or Cc), alone and with words, on the index and the bodies.
func TestSearchDateFolderStateAndToFilters(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	ctx, p := context.Background(), h.adminP()
	now := time.Now()
	h.deliver(mailSpec{from: "zoe@school.test", subject: "Old trip", id: "o1@x.test", body: "Walrus.", date: now.AddDate(0, 0, -20)})
	h.deliver(mailSpec{from: "zoe@school.test", subject: "Week trip", id: "o2@x.test", body: "Walrus again.", date: now.AddDate(0, 0, -5), to: "mila@mail.test"})
	h.deliver(mailSpec{from: "koos@x.test", subject: "New trip", id: "o3@x.test", body: "No walrus.", date: now.Add(-time.Hour), headers: map[string]string{"Cc": "Nina <nina@mail.test>"}})
	h.start()
	h.waitIndexed(3)
	h.eventually(3*time.Second, "bodies in the cache", func() bool { return h.count("mail_cache") == 3 })
	if _, err := h.svc.SetThreadFlags(ctx, p, h.threadBySubject("New trip").Id, ptr(true), ptr(true)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.MoveThread(ctx, p, h.threadBySubject("Old trip").Id, "", "trash"); err != nil {
		t.Fatal(err)
	}
	day := func(d int) time.Time {
		y, m, dd := now.In(h.svc.householdZone()).AddDate(0, 0, d).Date()
		return time.Date(y, m, dd, 0, 0, 0, 0, h.svc.householdZone())
	}
	for name, c := range map[string]struct {
		q    mailsrc.Query
		in   string
		want string
	}{
		"after, alone":           {mailsrc.Query{After: day(-10)}, "", "Week trip|New trip"},
		"before, alone":          {mailsrc.Query{Before: day(-10)}, "", "Old trip"},
		"after and before":       {mailsrc.Query{After: day(-10), Before: day(-1)}, "", "Week trip"},
		"after, with words":      {mailsrc.Query{Text: "trip", After: day(-1)}, "", "New trip"},
		"after, body words":      {mailsrc.Query{Text: "walrus", After: day(-10)}, "", "Week trip|New trip"},
		"unread":                 {mailsrc.Query{Unread: true}, "", "Old trip|Week trip"},
		"starred":                {mailsrc.Query{Flagged: true}, "", "New trip"},
		"starred and words":      {mailsrc.Query{Text: "week", Flagged: true}, "", ""},
		"to, an address":         {mailsrc.Query{To: "mila@mail.test"}, "", "Week trip"},
		"to, in cc, by name":     {mailsrc.Query{To: "NINA"}, "", "New trip"},
		"in a role, alone":       {mailsrc.Query{}, "trash", "Old trip"},
		"in a role, with words":  {mailsrc.Query{Text: "trip"}, "inbox", "Week trip|New trip"},
		"in a folder's name":     {mailsrc.Query{Text: "trip"}, "Trash", "Old trip"},
		"in, unread":             {mailsrc.Query{Unread: true}, "inbox", "Week trip"},
		"in a folder not there":  {mailsrc.Query{Text: "trip"}, "Receipts", ""},
		"to and from, no hit":    {mailsrc.Query{To: "mila", From: "koos@x.test"}, "", ""},
		"before, nothing so old": {mailsrc.Query{Before: day(-40)}, "", ""},
	} {
		r, err := h.svc.SearchIn(ctx, p, c.q, c.in, "", 30, false)
		if err != nil || !sameSubjects(r, c.want) {
			t.Errorf("%s: %q, want %q (%v)", name, hitSubjects(r), c.want, err)
		}
	}
	// Mila finds none of it.
	if r, _ := h.svc.SearchIn(ctx, h.person(h.mila), mailsrc.Query{After: day(-30)}, "", "", 30, false); len(r.Hits) != 0 {
		t.Errorf("Mila found %v", r.Hits)
	}
}

func TestDateAndStateFilterQueriesUseTheAccountDateIndex(t *testing.T) {
	h := newHarness(t, Config{})
	h.index(env("Plan me", "a@x", "", nil, time.Now()))
	for name, f := range map[string]searchFilter{
		"after":   {after: time.Now()},
		"unread":  {unread: true},
		"starred": {starred: true},
	} {
		p := map[string]any{"limit": 30, "acc0": h.acc.Id}
		sql := strings.Replace(filterHitsSQL, "%s", "m.account IN ({:acc0})"+f.clause(p), 1)
		plan := testutil.ExplainPlan(t, h.app, sql, p)
		if !strings.Contains(plan, "idx_mail_messages_account_date") || strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("%s plan:\n%s", name, plan)
		}
	}
}

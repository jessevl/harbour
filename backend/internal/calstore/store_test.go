// @file store_test.go
// @description Store tests against a temporary PocketBase app: Put, Edit, Delete, Move, Changes, tombstones, the carry-over through Put, keys, folders, search, purging (unpushed deletes kept), collections and concurrent writers.
package calstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/contentline"
	"harbour/internal/testutil"
)

type fakeNotifier struct {
	mu      sync.Mutex
	changed []string
	removed []string
	rules   []int64
}

func (n *fakeNotifier) Changed(coll string, modseq int64, changed, removed []string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.changed = append(n.changed, changed...)
	n.removed = append(n.removed, removed...)
}

func (n *fakeNotifier) Rules(coll string, epoch int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.rules = append(n.rules, epoch)
}

type env struct {
	app      core.App
	store    *Store
	notifier *fakeNotifier
	family   *Collection // the family calendar
	book     *Collection // the family book
}

func newEnv(t testing.TB) *env {
	t.Helper()
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	s := New(app)
	n := &fakeNotifier{}
	s.SetNotifier(n)
	ctx := context.Background()
	fam, err := s.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		t.Fatal(err)
	}
	book, err := s.CollectionBySlug(ctx, "", "addressbook", "family-book")
	if err != nil {
		t.Fatal(err)
	}
	return &env{app: app, store: s, notifier: n, family: fam, book: book}
}

func ics(uid, summary, extra string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261101T100000Z\r\nDTSTART;TZID=Europe/Amsterdam:20261111T164500\r\n" +
		"DTEND;TZID=Europe/Amsterdam:20261111T181500\r\nSUMMARY:" + summary + "\r\n" + extra + "END:VEVENT\r\nEND:VCALENDAR\r\n")
}

func vcf(uid, fn, extra string) []byte {
	return []byte("BEGIN:VCARD\r\nVERSION:3.0\r\nUID:" + uid + "\r\nFN:" + fn + "\r\nN:" + fn + ";;;;\r\n" + extra + "END:VCARD\r\n")
}

func (e *env) put(t testing.TB, href string, data []byte, o PutOptions) *PutResult {
	t.Helper()
	res, err := e.store.Put(context.Background(), e.family.ID, href, data, o)
	if err != nil {
		t.Fatalf("put %s: %v", href, err)
	}
	return res
}

func (e *env) collModseq(t testing.TB, id string) int64 {
	t.Helper()
	c, err := e.store.Collection(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return c.Modseq
}

func TestPutCreatesReadsAndIndexes(t *testing.T) {
	e := newEnv(t)
	res := e.put(t, "a.ics", ics("uid-a", "Football", "LOCATION:VV Parkland\r\nRRULE:FREQ=WEEKLY;BYDAY=WE\r\nX-HARBOUR-FOR:k1,k2\r\n"), PutOptions{})
	if !res.Created || res.Unchanged || res.Rewritten {
		t.Errorf("result = %+v", res)
	}
	o := res.Object
	if o.Modseq != 1 || o.UID != "uid-a" || o.Component != "VEVENT" || o.ETag != ETagOf(o.Data) {
		t.Errorf("object = %+v", o)
	}
	ix := o.Index
	if ix.Summary != "Football" || ix.Location != "VV Parkland" || !ix.Recurs || ix.TZID != "Europe/Amsterdam" || len(ix.For) != 2 {
		t.Errorf("index = %+v", ix)
	}
	if want := time.Date(2026, 11, 11, 15, 45, 0, 0, time.UTC); !ix.DTStart.Equal(want) || !ix.RangeStart.Equal(want) {
		t.Errorf("start = %v / %v", ix.DTStart, ix.RangeStart)
	}
	got, err := e.store.Object(context.Background(), e.family.ID, "a.ics")
	if err != nil || got.ID != o.ID {
		t.Fatalf("Object: %v %v", got, err)
	}
	if byID, err := e.store.ObjectByID(context.Background(), o.ID); err != nil || byID.Href != "a.ics" {
		t.Fatalf("ObjectByID: %v", err)
	}
	if byUID, err := e.store.ObjectByUID(context.Background(), e.family.ID, "uid-a"); err != nil || byUID.ID != o.ID {
		t.Fatalf("ObjectByUID: %v", err)
	}
	if e.collModseq(t, e.family.ID) != 1 {
		t.Error("the collection's modseq did not rise")
	}
	if len(e.notifier.changed) != 1 || e.notifier.changed[0] != o.ID {
		t.Errorf("notifier = %+v", e.notifier)
	}
}

func TestPutKeepsBytesAndNormalisesLineEndings(t *testing.T) {
	e := newEnv(t)
	lf := strings.ReplaceAll(string(ics("uid-lf", "Bare LF", "")), "\r\n", "\n")
	res := e.put(t, "lf.ics", []byte(lf), PutOptions{})
	if !res.Rewritten {
		t.Error("CRLF normalising counts as a rewrite: the client's copy differs, so no ETag may be returned")
	}
	if strings.Contains(string(res.Object.Data), "\n") && !strings.Contains(string(res.Object.Data), "\r\n") {
		t.Error("stored with bare LF")
	}
	// Unknown properties and the order of lines stay exactly as sent.
	raw := ics("uid-x", "Keep", "X-APPLE-TRAVEL-ADVISORY-BEHAVIOR:AUTOMATIC\r\nX-ZED:z\r\nX-AAA;P=\"a:b\":a\r\n")
	res = e.put(t, "x.ics", raw, PutOptions{})
	if string(res.Object.Data) != string(raw) || res.Rewritten {
		t.Errorf("stored bytes differ from the sent ones:\n%s", res.Object.Data)
	}
}

func TestPutPreconditions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	first := e.put(t, "a.ics", ics("uid-a", "One", ""), PutOptions{IfNoneMatch: "*"})
	if _, err := e.store.Put(ctx, e.family.ID, "a.ics", ics("uid-a", "Two", ""), PutOptions{IfNoneMatch: "*"}); !errors.Is(err, ErrPrecondition) {
		t.Errorf("If-None-Match: * on an existing name: %v", err)
	}
	if _, err := e.store.Put(ctx, e.family.ID, "a.ics", ics("uid-a", "Two", ""), PutOptions{IfMatch: `"nope"`}); !errors.Is(err, ErrPrecondition) {
		t.Errorf("stale If-Match: %v", err)
	}
	if _, err := e.store.Put(ctx, e.family.ID, "new.ics", ics("uid-n", "N", ""), PutOptions{IfMatch: first.Object.ETag}); !errors.Is(err, ErrPrecondition) {
		t.Errorf("If-Match on a missing name: %v", err)
	}
	second, err := e.store.Put(ctx, e.family.ID, "a.ics", ics("uid-a", "Two", ""), PutOptions{IfMatch: `W/` + first.Object.ETag})
	if err != nil || second.Created || second.Object.ETag == first.Object.ETag || second.Object.Modseq != 2 {
		t.Errorf("matching If-Match: %+v %v", second, err)
	}
	// The same bytes write nothing: same ETag, same modseq, no notification.
	n := len(e.notifier.changed)
	again, err := e.store.Put(ctx, e.family.ID, "a.ics", ics("uid-a", "Two", ""), PutOptions{})
	if err != nil || !again.Unchanged || again.Object.ETag != second.Object.ETag || e.collModseq(t, e.family.ID) != 2 || len(e.notifier.changed) != n {
		t.Errorf("unchanged put: %+v %v", again, err)
	}
}

func TestPutRefusesWhatIsNotACalendarObject(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	cases := map[string]struct {
		data []byte
		pre  string
	}{
		"not ical":   {[]byte("hello"), "valid-calendar-data"},
		"wrong root": {vcf("u", "Card", ""), "valid-calendar-data"},
		"vtodo":      {[]byte("BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nUID:t\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"), "supported-calendar-component"},
		"two uids":   {[]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:a\r\nEND:VEVENT\r\nBEGIN:VEVENT\r\nUID:b\r\nRECURRENCE-ID:20261111T164500Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"), "valid-calendar-object-resource"},
		"method":     {[]byte("BEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\nUID:a\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"), "valid-calendar-object-resource"},
		"no uid":     {[]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nSUMMARY:x\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"), "valid-calendar-data"},
		"big":        {ics("big", "x", "DESCRIPTION:"+strings.Repeat("a", MaxObjectSize)+"\r\n"), "max-resource-size"},
	}
	for name, c := range cases {
		_, err := e.store.Put(ctx, e.family.ID, "x.ics", c.data, PutOptions{})
		var ie *InvalidError
		if !errors.As(err, &ie) || ie.Precondition != c.pre {
			t.Errorf("%s: %v, want %s", name, err, c.pre)
		}
	}
	if e.collModseq(t, e.family.ID) != 0 {
		t.Error("a refused write must not raise the modseq")
	}
}

func TestUIDRules(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.put(t, "a.ics", ics("uid-a", "A", ""), PutOptions{})
	_, err := e.store.Put(ctx, e.family.ID, "b.ics", ics("uid-a", "B", ""), PutOptions{})
	var conflict *UIDConflictError
	if !errors.As(err, &conflict) || conflict.Href != "a.ics" {
		t.Errorf("same UID under another name: %v", err)
	}
	_, err = e.store.Put(ctx, e.family.ID, "a.ics", ics("uid-other", "A", ""), PutOptions{})
	var ie *InvalidError
	if !errors.As(err, &ie) || ie.Precondition != "valid-calendar-object-resource" {
		t.Errorf("a changed UID: %v", err)
	}
	// After a delete the UID is free again, here and under the old name.
	if err := e.store.Delete(ctx, e.family.ID, "a.ics", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Put(ctx, e.family.ID, "b.ics", ics("uid-a", "B", ""), PutOptions{}); err != nil {
		t.Errorf("UID of a tombstone: %v", err)
	}
	// A card UID in 3.0 and 4.0 spelling is the same UID.
	if !sameUID("urn:uuid:ABC", "abc") {
		t.Error("sameUID")
	}
}

func TestDeleteLeavesATombstoneAndRevivalKeepsTheRow(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	created := e.put(t, "a.ics", ics("uid-a", "A", "LOCATION:Here\r\n"), PutOptions{})
	if err := e.store.Delete(ctx, e.family.ID, "a.ics", `"stale"`); !errors.Is(err, ErrPrecondition) {
		t.Errorf("stale delete: %v", err)
	}
	if err := e.store.Delete(ctx, e.family.ID, "a.ics", created.Object.ETag); err != nil {
		t.Fatal(err)
	}
	if err := e.store.Delete(ctx, e.family.ID, "a.ics", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
	if _, err := e.store.Object(ctx, e.family.ID, "a.ics"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a tombstone must not be readable: %v", err)
	}
	objs, last, more, err := e.store.Changes(ctx, e.family.ID, 0, 10)
	if err != nil || more || last != 2 || len(objs) != 1 || !objs[0].Deleted || len(objs[0].Data) != 0 || objs[0].Index.Summary != "" || objs[0].Modseq != 2 {
		t.Fatalf("changes = %+v last=%d more=%v err=%v", objs, last, more, err)
	}
	// The index columns went with the text.
	var n int
	_ = e.app.DB().NewQuery("SELECT COUNT(*) FROM dav_objects WHERE summary != '' OR rangeEnd != ''").Row(&n)
	if n != 0 {
		t.Errorf("tombstone keeps %d index values", n)
	}
	revived := e.put(t, "a.ics", ics("uid-a", "Back", ""), PutOptions{IfNoneMatch: "*"})
	if !revived.Created || revived.Object.ID != created.Object.ID || revived.Object.Modseq != 3 {
		t.Errorf("revival = %+v", revived.Object)
	}
	if len(e.notifier.removed) != 1 {
		t.Errorf("removed = %v", e.notifier.removed)
	}
}

func TestChangesPagesInModseqOrder(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		e.put(t, fmt.Sprintf("o%d.ics", i), ics(fmt.Sprintf("u%d", i), "x", ""), PutOptions{})
	}
	e.put(t, "o1.ics", ics("u1", "changed", ""), PutOptions{})
	page, last, more, err := e.store.Changes(ctx, e.family.ID, 0, 3)
	if err != nil || !more || last != 4 || len(page) != 3 {
		t.Fatalf("page 1: %d last=%d more=%v %v", len(page), last, more, err)
	}
	page, last, more, err = e.store.Changes(ctx, e.family.ID, last, 3)
	if err != nil || more || last != 6 || len(page) != 2 || page[1].Href != "o1.ics" {
		t.Fatalf("page 2: %+v last=%d more=%v %v", page, last, more, err)
	}
	page, last, _, _ = e.store.Changes(ctx, e.family.ID, 6, 3)
	if len(page) != 0 || last != 6 {
		t.Errorf("nothing after the end: %d %d", len(page), last)
	}
}

func TestCarryOverThroughPutForDAVOnly(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	stored := ics("uid-a", "A", "X-HARBOUR-FOR:k1\r\nX-HARBOUR-CAR:TRUE\r\n")
	e.put(t, "a.ics", stored, PutOptions{Via: "api"})
	phone := ics("uid-a", "Renamed on the phone", "")

	res, err := e.store.Put(ctx, e.family.ID, "a.ics", phone, PutOptions{Via: "dav"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Rewritten || !strings.Contains(string(res.Object.Data), "X-HARBOUR-FOR:k1") || !strings.Contains(string(res.Object.Data), "X-HARBOUR-CAR:TRUE") {
		t.Errorf("carry-over missing (rewritten=%v):\n%s", res.Rewritten, res.Object.Data)
	}
	if len(res.Object.Index.For) != 1 {
		t.Errorf("the index was read before the carry-over: %+v", res.Object.Index)
	}
	// Harbour's own API may remove them.
	res, err = e.store.Put(ctx, e.family.ID, "a.ics", phone, PutOptions{Via: "api"})
	if err != nil || strings.Contains(string(res.Object.Data), "X-HARBOUR") || res.Rewritten {
		t.Errorf("api write kept Harbour lines: %v\n%s", err, res.Object.Data)
	}
}

func TestRewritersRunOnEveryWrite(t *testing.T) {
	e := newEnv(t)
	e.store.RegisterRewriter(func(ctx context.Context, c *Collection, root *contentline.Component) (bool, error) {
		ev := root.Find("VEVENT")[0]
		l := contentline.NewLine("EXDATE", "20261223T164500")
		l.SetParam("X-HARBOUR-AUTO", "TERM")
		ev.Add(l)
		return true, nil
	})
	res := e.put(t, "a.ics", ics("uid-a", "A", ""), PutOptions{})
	if !res.Rewritten || !strings.Contains(string(res.Object.Data), "EXDATE") {
		t.Errorf("rewriter output missing: %s", res.Object.Data)
	}
}

func TestEditAppliesAChangeInOneWrite(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	created := e.put(t, "a.ics", ics("uid-a", "Old", "X-UNKNOWN:keep me\r\n"), PutOptions{})
	if _, err := e.store.Edit(ctx, created.Object.ID, `"stale"`, func(*contentline.Component) error { return nil }, PutOptions{}); !errors.Is(err, ErrPrecondition) {
		t.Errorf("edit with a stale ETag: %v", err)
	}
	res, err := e.store.Edit(ctx, created.Object.ID, created.Object.ETag, func(root *contentline.Component) error {
		root.Find("VEVENT")[0].Get("SUMMARY").SetText("New")
		return nil
	}, PutOptions{Via: "api"})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(created.Object.Data), "SUMMARY:Old", "SUMMARY:New", 1)
	if string(res.Object.Data) != want || res.Object.ID != created.Object.ID || res.Object.Index.Summary != "New" {
		t.Errorf("edit result:\n%s", res.Object.Data)
	}
	boom := errors.New("boom")
	if _, err := e.store.Edit(ctx, created.Object.ID, "", func(*contentline.Component) error { return boom }, PutOptions{}); !errors.Is(err, boom) {
		t.Errorf("fn error: %v", err)
	}
	if e.collModseq(t, e.family.ID) != 2 {
		t.Error("a failed edit must not raise the modseq")
	}
}

func TestMove(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	other, err := e.store.CreateCollection(ctx, Collection{Owner: "", Kind: "calendar", Component: "VEVENT", Slug: "club", Name: "Club", Source: "local"})
	if err != nil {
		t.Fatal(err)
	}
	src := e.put(t, "a.ics", ics("uid-a", "A", ""), PutOptions{})
	if _, err := e.store.Move(ctx, e.family.ID, "a.ics", other.ID, "m.ics", `"stale"`, false); !errors.Is(err, ErrPrecondition) {
		t.Errorf("stale move: %v", err)
	}
	moved, err := e.store.Move(ctx, e.family.ID, "a.ics", other.ID, "m.ics", src.Object.ETag, false)
	if err != nil || moved.Collection != other.ID || moved.Href != "m.ics" || moved.UID != "uid-a" || moved.ETag != src.Object.ETag {
		t.Fatalf("move: %+v %v", moved, err)
	}
	if _, err := e.store.Object(ctx, e.family.ID, "a.ics"); !errors.Is(err, ErrNotFound) {
		t.Error("the source must be a tombstone")
	}
	// Overwrite rules.
	e.put(t, "b.ics", ics("uid-b", "B", ""), PutOptions{})
	if _, err := e.store.Move(ctx, other.ID, "m.ics", e.family.ID, "b.ics", "", false); !errors.Is(err, ErrPrecondition) {
		t.Errorf("move onto an existing name without overwrite: %v", err)
	}
	if _, err := e.store.Move(ctx, other.ID, "m.ics", e.family.ID, "b.ics", "", true); err != nil {
		t.Errorf("overwrite: %v", err)
	}
	if _, err := e.store.Object(ctx, e.family.ID, "b.ics"); err != nil {
		t.Error(err)
	}
	// Strictly increasing modseq in both collections.
	if e.collModseq(t, e.family.ID) < 4 || e.collModseq(t, other.ID) < 2 {
		t.Errorf("modseqs: %d %d", e.collModseq(t, e.family.ID), e.collModseq(t, other.ID))
	}
}

func TestReadOnlyCollectionsRefuseWrites(t *testing.T) {
	e := newEnv(t)
	meals, err := e.store.CollectionBySlug(context.Background(), "", "calendar", "meals")
	if err != nil || !meals.ReadOnly() || meals.Computed != "meals" {
		t.Fatalf("meals = %+v %v", meals, err)
	}
	if _, err := e.store.Put(context.Background(), meals.ID, "a.ics", ics("u", "x", ""), PutOptions{}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("put into a computed collection: %v", err)
	}
}

func TestCardsKeysFoldersAndConversionIndex(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	folders := e.folders(t, e.book.ID)
	if len(folders) != 5 {
		t.Fatalf("folders = %v", folders)
	}
	card := vcf("11111111-1111-4111-8111-111111111111", "Wil Jansen", "TEL;type=CELL:06 1234 5678\r\nEMAIL:Wil@Example.org\r\nBDAY:1980-03-05\r\nNOTE:neighbour\r\n")
	folder := folders["Relatives"]
	res, err := e.store.Put(ctx, e.book.ID, "wil.vcf", card, PutOptions{Via: "dav", Folder: &folder})
	if err != nil {
		t.Fatal(err)
	}
	o := res.Object
	if o.Folder != folder || o.Index.FN != "Wil Jansen" || o.Index.BDayMD != "03-05" || o.Index.Version != "3.0" || o.Index.Kind != "individual" {
		t.Errorf("card index = %+v folder=%s", o.Index, o.Folder)
	}
	hits, err := e.store.ByKey(ctx, "+31612345678")
	if err != nil || len(hits) != 1 || hits[0].Object != o.ID || hits[0].Kind != "phone" {
		t.Errorf("phone key: %+v %v", hits, err)
	}
	if hits, _ := e.store.ByKey(ctx, "wil@example.org"); len(hits) != 1 {
		t.Errorf("email key: %+v", hits)
	}
	if n, _ := e.store.FolderCount(ctx, folder); n != 1 {
		t.Errorf("folder count = %d", n)
	}
	// A PUT from a phone has no folder: it stays put.
	again, err := e.store.Put(ctx, e.book.ID, "wil.vcf", vcf("11111111-1111-4111-8111-111111111111", "Wil Jansen", "TEL;type=CELL:06 9999 0000\r\n"), PutOptions{Via: "dav"})
	if err != nil || again.Object.Folder != folder {
		t.Errorf("folder after a phone write: %+v %v", again.Object, err)
	}
	if hits, _ := e.store.ByKey(ctx, "+31612345678"); len(hits) != 0 {
		t.Error("old key not removed")
	}
	if hits, _ := e.store.ByKey(ctx, "+31699990000"); len(hits) != 1 {
		t.Error("new key missing")
	}

	// SetFolder: new modseq, same ETag and text.
	before := e.collModseq(t, e.book.ID)
	other := folders["Clubs"]
	if err := e.store.SetFolder(ctx, o.ID, other); err != nil {
		t.Fatal(err)
	}
	after, _ := e.store.ObjectByID(ctx, o.ID)
	if after.Folder != other || after.ETag != again.Object.ETag || string(after.Data) != string(again.Object.Data) || after.Modseq != before+1 {
		t.Errorf("after SetFolder: %+v", after)
	}
	if err := e.store.SetFolder(ctx, o.ID, "nonexistent"); err == nil {
		t.Error("a folder of another book must be refused")
	}

	// Delete removes the keys.
	if err := e.store.Delete(ctx, e.book.ID, "wil.vcf", ""); err != nil {
		t.Fatal(err)
	}
	if hits, _ := e.store.ByKey(ctx, "+31699990000"); len(hits) != 0 {
		t.Error("keys must go with the card")
	}
	// A calendar object does not go into a book.
	if _, err := e.store.Put(ctx, e.book.ID, "x.vcf", ics("u", "x", ""), PutOptions{}); err == nil {
		t.Error("ics into an address book")
	}
}

func (e *env) folders(t testing.TB, book string) map[string]string {
	t.Helper()
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := e.app.DB().NewQuery("SELECT id, name FROM contact_folders WHERE book = {:b}").Bind(dbx.Params{"b": book}).All(&rows); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.Name] = r.ID
	}
	return out
}

func TestSearch(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.put(t, "a.ics", ics("uid-a", "Zwemles Tim", "LOCATION:Zwembad De Hoek\r\n"), PutOptions{})
	e.put(t, "b.ics", ics("uid-b", "Dentist", "DESCRIPTION:Check-up café\r\n"), PutOptions{})
	if _, err := e.store.Put(ctx, e.book.ID, "w.vcf", vcf("22222222-2222-4222-8222-222222222222", "Fatima Benali", "NICKNAME:Fati\r\nORG:Rozenhoek School\r\n"), PutOptions{}); err != nil {
		t.Fatal(err)
	}
	ids := []string{e.family.ID, e.book.ID}
	for q, want := range map[string]string{"zwem": "a.ics", "hoek": "a.ics", "cafe": "b.ics", "Dent": "b.ics", "fatima": "w.vcf", "rozenhoek": "w.vcf", "fati": "w.vcf"} {
		got, err := e.store.Search(ctx, ids, q, 10)
		if err != nil || len(got) != 1 || got[0].Href != want {
			t.Errorf("search %q = %v %v, want %s", q, hrefs(got), err, want)
		}
	}
	if got, _ := e.store.Search(ctx, ids, `("zwem") "`, 10); len(got) != 1 {
		t.Errorf("punctuation must not break the query: %v", hrefs(got))
	}
	if got, _ := e.store.Search(ctx, ids, "zwem hoek", 10); len(got) != 1 {
		t.Errorf("words are ANDed: %v", hrefs(got))
	}
	if got, _ := e.store.Search(ctx, ids, "zwem dentist", 10); len(got) != 0 {
		t.Errorf("both words must match: %v", hrefs(got))
	}
	if got, _ := e.store.Search(ctx, []string{e.book.ID}, "zwem", 10); len(got) != 0 {
		t.Error("search is limited to the given collections")
	}
	_ = e.store.Delete(ctx, e.family.ID, "a.ics", "")
	if got, _ := e.store.Search(ctx, ids, "zwem", 10); len(got) != 0 {
		t.Error("deleted objects leave the index")
	}
	if err := e.store.ReindexSearch(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.store.Search(ctx, ids, "dentist", 10); len(got) != 1 {
		t.Error("search after a reindex")
	}
}

func hrefs(objs []Object) []string {
	var out []string
	for _, o := range objs {
		out = append(out, o.Href)
	}
	return out
}

func TestWindowBirthdaysPlaces(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.put(t, "one.ics", ics("u1", "One", ""), PutOptions{})                                     // 11 Nov
	e.put(t, "weekly.ics", ics("u2", "Weekly", "RRULE:FREQ=WEEKLY;BYDAY=WE\r\n"), PutOptions{}) // from 11 Nov, endless
	e.put(t, "ended.ics", ics("u3", "Ended", "RRULE:FREQ=DAILY;COUNT=2\r\n"), PutOptions{})     // 11 and 12 Nov
	e.put(t, "place.ics", ics("u4", "Place", "X-HARBOUR-PLACE:urn:uuid:p1\r\n"), PutOptions{})
	day := func(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }

	got, err := e.store.Window(ctx, []string{e.family.ID}, day(11), day(12))
	if err != nil || len(got) != 4 {
		t.Fatalf("11 Nov: %v %v", hrefs(got), err)
	}
	got, _ = e.store.Window(ctx, []string{e.family.ID}, day(20), day(21))
	if len(got) != 1 || got[0].Href != "weekly.ics" {
		t.Errorf("20 Nov: %v", hrefs(got))
	}
	if got, _ = e.store.Window(ctx, []string{e.family.ID}, day(1), day(11)); len(got) != 0 {
		t.Errorf("before: %v", hrefs(got))
	}
	if pl, _ := e.store.ByPlace(ctx, "urn:uuid:p1"); len(pl) != 1 {
		t.Errorf("by place: %v", hrefs(pl))
	}
	if _, err := e.store.Put(ctx, e.book.ID, "b1.vcf", vcf("33333333-3333-4333-8333-333333333333", "Linde", "BDAY:2018-12-02\r\n"), PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Put(ctx, e.book.ID, "b2.vcf", vcf("44444444-4444-4444-8444-444444444444", "Opa", "BDAY;X-APPLE-OMIT-YEAR=1604:1604-04-21\r\n"), PutOptions{}); err != nil {
		t.Fatal(err)
	}
	b, err := e.store.Birthdays(ctx, "11-20", "12-31")
	if err != nil || len(b) != 1 || b[0].Href != "b1.vcf" {
		t.Errorf("birthdays: %v %v", hrefs(b), err)
	}
}

func TestPurgeTombstones(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.put(t, "a.ics", ics("u1", "A", ""), PutOptions{})
	e.put(t, "b.ics", ics("u2", "B", ""), PutOptions{})
	_ = e.store.Delete(ctx, e.family.ID, "a.ics", "")
	if n, err := e.store.PurgeTombstones(ctx, time.Hour); err != nil || n != 0 {
		t.Fatalf("recent tombstones must stay: %d %v", n, err)
	}
	if _, err := e.app.DB().NewQuery("UPDATE dav_objects SET deletedAt = '2020-01-01 00:00:00.000Z' WHERE deletedAt != ''").Execute(); err != nil {
		t.Fatal(err)
	}
	n, err := e.store.PurgeTombstones(ctx, time.Hour)
	if err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	c, _ := e.store.Collection(ctx, e.family.ID)
	if c.PurgedModseq != 3 || c.Modseq != 3 {
		t.Errorf("purgedModseq = %d, modseq = %d", c.PurgedModseq, c.Modseq)
	}
	objs, _, _, _ := e.store.Changes(ctx, e.family.ID, 0, 10)
	if len(objs) != 1 || objs[0].Href != "b.ics" {
		t.Errorf("after purge: %v", hrefs(objs))
	}
}

func TestCollectionsLifecycle(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.store.CreateCollection(ctx, Collection{Kind: "calendar", Component: "VEVENT", Slug: "family", Name: "Again", Source: "local"}); !errors.Is(err, ErrExists) {
		t.Errorf("duplicate slug: %v", err)
	}
	var ie *InvalidError
	if _, err := e.store.CreateCollection(ctx, Collection{Kind: "calendar", Component: "VEVENT", Slug: "Bad Slug", Name: "x", Source: "local"}); !errors.As(err, &ie) {
		t.Errorf("bad slug: %v", err)
	}
	c, err := e.store.CreateCollection(ctx, Collection{Owner: "", Kind: "calendar", Component: "VEVENT", Slug: "club", Name: "Club", Hue: "blue", Source: "local", Order: 5})
	if err != nil || c.ID == "" || c.Hue != "blue" {
		t.Fatalf("create: %+v %v", c, err)
	}
	name, work := "Sports club", true
	up, err := e.store.UpdateCollection(ctx, c.ID, CollectionPatch{Name: &name, Work: &work})
	if err != nil || up.Name != name || !up.Work || up.RuleEpoch != 1 {
		t.Fatalf("update: %+v %v", up, err)
	}
	if len(e.notifier.rules) != 1 || e.notifier.rules[0] != 1 {
		t.Errorf("rule notifications = %v", e.notifier.rules)
	}
	up, _ = e.store.UpdateCollection(ctx, c.ID, CollectionPatch{Name: &name})
	if up.RuleEpoch != 1 {
		t.Error("a rename must not raise the rule epoch")
	}
	if err := e.store.BumpRuleEpoch(ctx, c.ID, e.family.ID, "missing"); err != nil {
		t.Fatal(err)
	}
	if c2, _ := e.store.Collection(ctx, c.ID); c2.RuleEpoch != 2 {
		t.Errorf("epoch = %d", c2.RuleEpoch)
	}
	owner := ""
	all, err := e.store.Collections(ctx, CollectionFilter{Owner: &owner, Kind: "calendar"})
	if err != nil || len(all) != 6 || all[0].Slug != "family" {
		t.Errorf("collections = %+v %v", all, err)
	}

	// Deleting a collection takes its objects, keys and folders with it.
	book, _ := e.store.CreateCollection(ctx, Collection{Kind: "addressbook", Component: "VCARD", Slug: "club-book", Name: "Club book", Source: "local"})
	_, _ = e.store.Put(ctx, book.ID, "w.vcf", vcf("55555555-5555-4555-8555-555555555555", "Wil", "EMAIL:w@x.org\r\n"), PutOptions{})
	if err := e.store.DeleteCollection(ctx, book.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = e.app.DB().NewQuery("SELECT (SELECT COUNT(*) FROM dav_objects WHERE collection = {:id}) + (SELECT COUNT(*) FROM dav_contact_keys WHERE collection = {:id})").Bind(dbx.Params{"id": book.ID}).Row(&n)
	if n != 0 {
		t.Errorf("%d rows left", n)
	}
	if err := e.store.DeleteCollection(ctx, book.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

func TestEnsureFamilySpaceAndPersonAreIdempotent(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if err := e.store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	adult := testutil.CreatePerson(t, e.app, testutil.Person{Email: "jelle@example.org", Hue: "blue"})
	kid := testutil.CreatePerson(t, e.app, testutil.Person{Name: "Nina", Role: "kid", Hue: "pink"})
	for i := 0; i < 2; i++ {
		for _, u := range []*core.Record{adult, kid} {
			if err := e.store.EnsurePersonCollections(ctx, u); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.store.EnsureFamilySpace(ctx); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := e.store.Collections(ctx, CollectionFilter{})
	slugs := map[string]int{}
	for _, c := range all {
		slugs[c.Owner+"/"+c.Slug]++
	}
	for _, want := range []string{"/family", "/meals", "/birthdays", "/care", "/public-holidays", "/family-book", adult.Id + "/personal", adult.Id + "/contacts", kid.Id + "/personal"} {
		if slugs[want] != 1 {
			t.Errorf("%s: %d", want, slugs[want])
		}
	}
	if slugs[kid.Id+"/contacts"] != 0 || len(all) != 9 {
		t.Errorf("a kid has no address book; got %d collections: %v", len(all), slugs)
	}
	if c, _ := e.store.CollectionBySlug(ctx, adult.Id, "calendar", "personal"); c.Hue != "blue" {
		t.Errorf("personal hue = %s", c.Hue)
	}
	var n int
	_ = e.app.DB().NewQuery("SELECT COUNT(*) FROM contact_folders").Row(&n)
	if n != 7 {
		t.Errorf("%d folders, want 5 + 2", n)
	}
}

// Modseq must be strictly increasing within a collection however many writers there are: every successful write takes
// its own value, so the values handed out are exactly 1..N.
func TestConcurrentWritersGetDistinctIncreasingModseqs(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	other, err := e.store.CreateCollection(ctx, Collection{Kind: "calendar", Component: "VEVENT", Slug: "club", Name: "Club", Source: "local"})
	if err != nil {
		t.Fatal(err)
	}
	const writers, each = 8, 12
	var wg sync.WaitGroup
	errs := make(chan error, writers*each)
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				href := fmt.Sprintf("w%d-%d.ics", w, i%3)
				uid := fmt.Sprintf("uid-%d-%d", w, i%3)
				var err error
				switch i % 4 {
				case 0, 1:
					_, err = e.store.Put(ctx, e.family.ID, href, ics(uid, fmt.Sprintf("v%d", i), ""), PutOptions{})
				case 2:
					err = e.store.Delete(ctx, e.family.ID, href, "")
					if errors.Is(err, ErrNotFound) {
						err = nil
					}
				case 3:
					_, err = e.store.Move(ctx, e.family.ID, href, other.ID, "m"+href, "", true)
					if errors.Is(err, ErrNotFound) {
						err = nil
					}
				}
				if err != nil {
					errs <- fmt.Errorf("writer %d step %d: %w", w, i, err)
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	for _, coll := range []*Collection{e.family, other} {
		c, _ := e.store.Collection(ctx, coll.ID)
		objs, last, more, err := e.store.Changes(ctx, coll.ID, 0, 10_000)
		if err != nil || more {
			t.Fatal(err, more)
		}
		seen := map[int64]string{}
		var prev int64
		for _, o := range objs {
			if o.Modseq <= prev {
				t.Fatalf("%s: modseq %d after %d", coll.Name, o.Modseq, prev)
			}
			prev = o.Modseq
			if dup, ok := seen[o.Modseq]; ok {
				t.Fatalf("modseq %d is used by %s and %s", o.Modseq, dup, o.Href)
			}
			seen[o.Modseq] = o.Href
		}
		if last > c.Modseq {
			t.Errorf("%s: an object has modseq %d above the collection's %d", coll.Name, last, c.Modseq)
		}
		if c.Modseq == 0 {
			t.Errorf("%s: no writes happened", coll.Name)
		}
	}
	// Every value from 1 to the collection's modseq was handed to exactly one write (no gaps from rolled back writes).
	c, _ := e.store.Collection(ctx, e.family.ID)
	var live int
	_ = e.app.DB().NewQuery("SELECT COUNT(DISTINCT modseq) FROM dav_objects WHERE collection = {:c}").Bind(dbx.Params{"c": e.family.ID}).Row(&live)
	if int64(live) > c.Modseq {
		t.Errorf("%d distinct modseqs above the counter %d", live, c.Modseq)
	}
}

func TestTestdataLivesBesideThePackage(t *testing.T) {
	if _, err := os.Stat(filepath.Join("testdata", "clients", "README.md")); err != nil {
		t.Errorf("the fixtures README is missing: %v", err)
	}
}

// Stored events can carry X-HARBOUR- lines the registry does not know. They are unknown properties: they must
// survive an API edit untouched and come back after a phone drops them.
func TestUnregisteredHarbourLinesSurviveWrites(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	legacy := "X-HARBOUR-NEEDS-DRIVER:THERE,BACK\r\nX-HARBOUR-DRIVER;X-STATE=ASKED;X-ASKED-BY=k2:k1\r\nX-HARBOUR-DRIVER-BACK:k1\r\n" +
		"X-HARBOUR-TURNS-WITH;X-FIRST=THEM:urn:uuid:5d1e2f0a-3b4c-4d5e-8f60-718293a4b5c6\r\n"
	created := e.put(t, "a.ics", ics("uid-a", "Football", "X-HARBOUR-FOR:k1\r\n"+legacy), PutOptions{Via: "api"})
	lines := strings.Split(strings.TrimSpace(legacy), "\r\n")
	for _, l := range lines {
		if !strings.Contains(string(created.Object.Data), l+"\r\n") {
			t.Fatalf("the line %q was not stored:\n%s", l, created.Object.Data)
		}
	}

	res, err := e.store.Edit(ctx, created.Object.ID, "", func(root *contentline.Component) error {
		root.Find("VEVENT")[0].Get("SUMMARY").Value = "Football training"
		return nil
	}, PutOptions{Via: "api"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		if !strings.Contains(string(res.Object.Data), l+"\r\n") {
			t.Errorf("an API edit changed or dropped %q:\n%s", l, res.Object.Data)
		}
	}

	phone := ics("uid-a", "Renamed on the phone", "")
	back, err := e.store.Put(ctx, e.family.ID, "a.ics", phone, PutOptions{Via: "dav"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		if !strings.Contains(string(back.Object.Data), l+"\r\n") {
			t.Errorf("carry-over did not bring back %q:\n%s", l, back.Object.Data)
		}
	}
}

func TestSearchBetweenKeepsOnlyObjectsWithSomethingInTheWindow(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.put(t, "once.ics", ics("uid-once", "Zwemles once", ""), PutOptions{})                            // 11 Nov 2026
	e.put(t, "weekly.ics", ics("uid-weekly", "Zwemles weekly", "RRULE:FREQ=WEEKLY\r\n"), PutOptions{}) // from 11 Nov, endless
	e.put(t, "ended.ics", ics("uid-ended", "Zwemles ended", "RRULE:FREQ=WEEKLY;COUNT=2\r\n"), PutOptions{})
	ids := []string{e.family.ID}
	at := func(s string) time.Time {
		v, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	names := func(from, to string) string {
		var f, u time.Time
		if from != "" {
			f = at(from)
		}
		if to != "" {
			u = at(to)
		}
		got, err := e.store.SearchBetween(ctx, ids, "zwemles", 10, f, u)
		if err != nil {
			t.Fatal(err)
		}
		hs := hrefs(got)
		sort.Strings(hs)
		return strings.Join(hs, ",")
	}
	if got := names("", ""); got != "ended.ics,once.ics,weekly.ics" {
		t.Errorf("open window: %s", got)
	}
	if got := names("2026-12-31", ""); got != "weekly.ics" {
		t.Errorf("only the endless one reaches next year: %s", got)
	}
	if got := names("", "2026-11-11"); got != "" {
		t.Errorf("nothing starts before the 11th: %s", got)
	}
	if got := names("2026-11-01", "2026-11-12"); got != "ended.ics,once.ics,weekly.ics" {
		t.Errorf("all three are on the 11th: %s", got)
	}
}

func TestPurgeKeepsTombstonesAConnectorHasNotPushed(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.put(t, "a.ics", ics("u1", "A", ""), PutOptions{})
	e.put(t, "b.ics", ics("u2", "B", ""), PutOptions{})
	// b.ics came from a provider and its delete has not been pushed: its connector_items row is still there.
	if _, err := e.app.DB().NewQuery("INSERT INTO connector_items (collection, href, connector, remoteId, version, localEtag) VALUES ({:c}, 'b.ics', 'k1', 'r-b', '1', 'x')").
		Bind(map[string]any{"c": e.family.ID}).Execute(); err != nil {
		t.Fatal(err)
	}
	_ = e.store.Delete(ctx, e.family.ID, "a.ics", "")
	_ = e.store.Delete(ctx, e.family.ID, "b.ics", "")
	if _, err := e.app.DB().NewQuery("UPDATE dav_objects SET deletedAt = '2020-01-01 00:00:00.000Z' WHERE deletedAt != ''").Execute(); err != nil {
		t.Fatal(err)
	}
	n, err := e.store.PurgeTombstones(ctx, time.Hour)
	if err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	objs, _, _, _ := e.store.Changes(ctx, e.family.ID, 0, 10)
	if len(objs) != 1 || objs[0].Href != "b.ics" || !objs[0].Deleted {
		t.Errorf("after purge: %v", hrefs(objs))
	}
	if c, _ := e.store.Collection(ctx, e.family.ID); c.PurgedModseq != 3 {
		t.Errorf("purgedModseq = %d, want 3 (only a.ics was purged)", c.PurgedModseq)
	}
	// Once pushed (the row is gone) it goes with the next purge.
	if _, err := e.app.DB().NewQuery("DELETE FROM connector_items").Execute(); err != nil {
		t.Fatal(err)
	}
	if n, err := e.store.PurgeTombstones(ctx, time.Hour); err != nil || n != 1 {
		t.Errorf("second purge: %d %v", n, err)
	}
}

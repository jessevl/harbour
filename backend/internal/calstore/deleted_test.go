// @file deleted_test.go
// @description Recently deleted in the store: a person's delete keeps the event's text beside the textless tombstone, a plain delete, a card and a care plan event keep nothing, Restore writes the same UID and text back as a new write (same href and object id when free, a new href when taken, ErrExists when the UID is live again), Forget and the purge (age, gone calendars) remove copies, tombstone purging still works with copies kept, and deleting a collection drops its copies.
package calstore

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/props"
)

func TestDeleteKeepingKeepsTheTextBesideTheTombstone(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	stored := e.put(t, "a.ics", ics("u-a", "Football", "X-UNKNOWN;X-P=1:kept\r\n"), PutOptions{}).Object
	if err := e.store.DeleteKeeping(ctx, e.family.ID, "a.ics", stored.ETag, Deleter{Person: "p1", Via: "api"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Object(ctx, e.family.ID, "a.ics"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("still live: %v", err)
	}
	objs, _, _, _ := e.store.Changes(ctx, e.family.ID, 0, 10)
	if len(objs) != 1 || !objs[0].Deleted || len(objs[0].Data) != 0 {
		t.Fatalf("the tombstone must stay textless: %+v", objs)
	}
	list, err := e.store.DeletedIn(ctx, []string{e.family.ID}, time.Now().Add(-time.Hour), 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("kept: %v %v", list, err)
	}
	d := list[0]
	if d.Object != stored.ID || d.Href != "a.ics" || d.UID != "u-a" || d.DeletedBy != "p1" || d.Via != "api" || string(d.Data) != string(stored.Data) {
		t.Errorf("copy = %+v", d)
	}
	if last, err := e.store.LastDeletedOf(ctx, stored.ID); err != nil || last.ID != d.ID {
		t.Errorf("LastDeletedOf: %v %v", last, err)
	}
	// A stale ETag deletes nothing and keeps nothing.
	e.put(t, "b.ics", ics("u-b", "B", ""), PutOptions{})
	if err := e.store.DeleteKeeping(ctx, e.family.ID, "b.ics", `"stale"`, Deleter{Person: "p1", Via: "api"}); !errors.Is(err, ErrPrecondition) {
		t.Errorf("stale delete: %v", err)
	}
	if list, _ := e.store.DeletedIn(ctx, []string{e.family.ID}, time.Time{}, 0); len(list) != 1 {
		t.Errorf("a refused delete kept a copy: %d", len(list))
	}
}

func TestOnlyAPersonsEventDeleteIsKept(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.put(t, "plain.ics", ics("u-plain", "Plain", ""), PutOptions{})
	e.put(t, "plan.ics", ics("u-plan", "Pick-up", props.PropCarePlan+":r:x:pick\r\n"), PutOptions{})
	if _, err := e.store.Put(ctx, e.book.ID, "c.vcf", vcf("00000000-0000-4000-8000-000000000001", "Card", ""), PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := e.store.Delete(ctx, e.family.ID, "plain.ics", ""); err != nil { // the care plan, a connector, a clean-up
		t.Fatal(err)
	}
	by := Deleter{Person: "p1", Via: "dav"}
	if err := e.store.DeleteKeeping(ctx, e.family.ID, "plan.ics", "", by); err != nil {
		t.Fatal(err)
	}
	if err := e.store.DeleteKeeping(ctx, e.book.ID, "c.vcf", "", by); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.store.DeletedIn(ctx, []string{e.family.ID, e.book.ID}, time.Time{}, 0); len(list) != 0 {
		t.Errorf("kept %d copies; a plain delete, a care plan event and a card keep none", len(list))
	}
}

func TestRestorePutsTheSameEventBackAsANewWrite(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	stored := e.put(t, "a.ics", ics("u-a", "Football", "X-UNKNOWN;X-P=1:kept\r\n"), PutOptions{}).Object
	if err := e.store.DeleteKeeping(ctx, e.family.ID, "a.ics", "", Deleter{Person: "p1", Via: "api"}); err != nil {
		t.Fatal(err)
	}
	before := e.collModseq(t, e.family.ID)
	d, _ := e.store.LastDeletedOf(ctx, stored.ID)
	touched := func(root *contentline.Component) error {
		for _, c := range root.Children {
			if c.Name == "VEVENT" {
				c.Set(contentline.NewLine("LAST-MODIFIED", "20261113T120000Z"))
			}
		}
		return nil
	}
	res, err := e.store.Restore(ctx, d.ID, touched, PutOptions{Via: "api"})
	if err != nil {
		t.Fatal(err)
	}
	o := res.Object
	if o.ID != stored.ID || o.Href != "a.ics" || o.UID != "u-a" || o.Deleted {
		t.Errorf("restored = %+v", o)
	}
	if o.ETag == stored.ETag || o.Modseq <= before || e.collModseq(t, e.family.ID) != o.Modseq {
		t.Errorf("a restore is a write: etag %s (was %s), modseq %d (collection was %d)", o.ETag, stored.ETag, o.Modseq, before)
	}
	if !strings.Contains(string(o.Data), "X-UNKNOWN;X-P=1:kept") || o.Index.Summary != "Football" {
		t.Errorf("text or index lost:\n%s", o.Data)
	}
	if _, err := e.store.DeletedByID(ctx, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the copy stays after a restore: %v", err)
	}
	if _, err := e.store.Restore(ctx, d.ID, nil, PutOptions{Via: "api"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a second restore: %v", err)
	}
}

func TestRestoreTakesANewHrefWhenTheOldOneIsTakenAndRefusesALiveUID(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	by := Deleter{Person: "p1", Via: "dav"}
	e.put(t, "a.ics", ics("u-a", "A", ""), PutOptions{})
	e.put(t, "b.ics", ics("u-b", "B", ""), PutOptions{})
	_ = e.store.DeleteKeeping(ctx, e.family.ID, "a.ics", "", by)
	_ = e.store.DeleteKeeping(ctx, e.family.ID, "b.ics", "", by)
	list, _ := e.store.DeletedIn(ctx, []string{e.family.ID}, time.Time{}, 0)
	copies := map[string]Deleted{}
	for _, d := range list {
		copies[d.UID] = d
	}
	// A phone wrote another event at a.ics; b's UID came back at another href.
	e.put(t, "a.ics", ics("u-other", "Other", ""), PutOptions{})
	e.put(t, "b2.ics", ics("u-b", "B again", ""), PutOptions{})

	res, err := e.store.Restore(ctx, copies["u-a"].ID, nil, PutOptions{Via: "api"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Object.Href == "a.ics" || res.Object.UID != "u-a" || !strings.HasSuffix(res.Object.Href, ".ics") {
		t.Errorf("restored at %s", res.Object.Href)
	}
	if other, err := e.store.Object(ctx, e.family.ID, "a.ics"); err != nil || other.UID != "u-other" {
		t.Errorf("the event at a.ics was overwritten: %v %v", other, err)
	}
	if _, err := e.store.Restore(ctx, copies["u-b"].ID, nil, PutOptions{Via: "api"}); !errors.Is(err, ErrExists) {
		t.Errorf("a live UID: %v", err)
	}
	if _, err := e.store.DeletedByID(ctx, copies["u-b"].ID); err != nil {
		t.Errorf("a refused restore must keep the copy: %v", err)
	}
}

func TestForgetPurgeAndCollectionDeleteRemoveCopies(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	by := Deleter{Person: "p1", Via: "api"}
	club, err := e.store.CreateCollection(ctx, Collection{Kind: "calendar", Component: "VEVENT", Slug: "club", Name: "Club", Source: "local"})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"a.ics", "b.ics", "c.ics"} {
		e.put(t, h, ics("u-"+h, h, ""), PutOptions{})
		_ = e.store.DeleteKeeping(ctx, e.family.ID, h, "", by)
	}
	if _, err := e.store.Put(ctx, club.ID, "x.ics", ics("u-x", "X", ""), PutOptions{}); err != nil {
		t.Fatal(err)
	}
	_ = e.store.DeleteKeeping(ctx, club.ID, "x.ics", "", by)

	list, _ := e.store.DeletedIn(ctx, []string{e.family.ID}, time.Time{}, 0)
	if len(list) != 3 {
		t.Fatalf("kept %d", len(list))
	}
	if err := e.store.ForgetDeleted(ctx, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := e.store.ForgetDeleted(ctx, list[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("forget twice: %v", err)
	}
	// One copy is 31 days old: the purge takes it, and the tombstones (90 days) stay.
	if _, err := e.app.DB().NewQuery("UPDATE deleted_objects SET deletedAt = {:t} WHERE id = {:id}").
		Bind(map[string]any{"t": fmtTime(time.Now().Add(-31 * 24 * time.Hour)), "id": list[1].ID}).Execute(); err != nil {
		t.Fatal(err)
	}
	if n, err := e.store.PurgeDeleted(ctx, KeepDeleted); err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if n, err := e.store.PurgeTombstones(ctx, 90*24*time.Hour); err != nil || n != 0 {
		t.Errorf("tombstones purged early: %d %v", n, err)
	}
	if left, _ := e.store.DeletedIn(ctx, []string{e.family.ID}, time.Time{}, 0); len(left) != 1 || left[0].ID != list[2].ID {
		t.Errorf("left: %+v", left)
	}
	// A deleted calendar takes its copies with it.
	if err := e.store.DeleteCollection(ctx, club.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.app.DB().NewQuery("SELECT COUNT(*) FROM deleted_objects WHERE collection = {:c}").Bind(map[string]any{"c": club.ID}).Row(&n); err != nil || n != 0 {
		t.Errorf("copies of a deleted calendar: %d %v", n, err)
	}
	// An orphan (a calendar removed outside the store) goes with the next purge.
	if _, err := e.app.DB().NewQuery("UPDATE deleted_objects SET collection = 'gone'").Execute(); err != nil {
		t.Fatal(err)
	}
	if n, err := e.store.PurgeDeleted(ctx, KeepDeleted); err != nil || n != 1 {
		t.Errorf("orphans: %d %v", n, err)
	}
}

func TestDeletedListIsNewestFirstAndBounded(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for i, h := range []string{"a.ics", "b.ics", "c.ics"} {
		e.put(t, h, ics("u-"+h, h, ""), PutOptions{})
		_ = e.store.DeleteKeeping(ctx, e.family.ID, h, "", Deleter{Via: "api"})
		at := fmtTime(time.Now().Add(time.Duration(i-10) * time.Hour))
		if _, err := e.app.DB().NewQuery("UPDATE deleted_objects SET deletedAt = {:t} WHERE href = {:h}").Bind(map[string]any{"t": at, "h": h}).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	list, err := e.store.DeletedIn(ctx, []string{e.family.ID, "other"}, time.Now().Add(-9*time.Hour-30*time.Minute), 0)
	if err != nil || len(list) != 2 || list[0].Href != "c.ics" || list[1].Href != "b.ics" {
		t.Errorf("list: %+v %v", list, err)
	}
	if list, _ := e.store.DeletedIn(ctx, []string{e.family.ID}, time.Time{}, 1); len(list) != 1 {
		t.Errorf("limit: %d", len(list))
	}
	if list, _ := e.store.DeletedIn(ctx, nil, time.Time{}, 0); list != nil {
		t.Errorf("no collections: %v", list)
	}
}

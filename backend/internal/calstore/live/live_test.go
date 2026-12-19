// @file live_test.go
// @description Tests of calendar and contacts realtime: who receives a message, the 250 ms fold, objects a person may not see arriving as removed, rule messages, and the card topic.
package live_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"harbour/internal/calstore"
	"harbour/internal/calstore/live"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

type world struct {
	app                          core.App
	store                        *calstore.Store
	vis                          *visibility.Service
	n                            *live.Notifier
	jelle, mila, nina            *core.Record
	personal, work, family, book *calstore.Collection
}

func newWorld(t *testing.T) *world {
	t.Helper()
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	w := &world{app: app, store: calstore.New(app)}
	w.vis = visibility.New(app, w.store)
	w.n = live.New(app, w.store, w.vis)
	w.store.SetNotifier(w.n)
	w.jelle = testutil.CreatePerson(t, app, testutil.Person{Name: "Jelle", Email: "jelle@example.org", Admin: true})
	w.mila = testutil.CreatePerson(t, app, testutil.Person{Name: "Mila", Email: "mila@example.org"})
	w.nina = testutil.CreatePerson(t, app, testutil.Person{Name: "Nina", Role: "kid"})
	ctx := context.Background()
	if err := w.store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*core.Record{w.jelle, w.mila, w.nina} {
		if err := w.store.EnsurePersonCollections(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	w.personal, _ = w.store.CollectionBySlug(ctx, w.jelle.Id, "calendar", "personal")
	w.family, _ = w.store.CollectionBySlug(ctx, "", "calendar", "family")
	w.book, _ = w.store.CollectionBySlug(ctx, "", "addressbook", "family-book")
	var err error
	w.work, err = w.store.CreateCollection(ctx, calstore.Collection{Owner: w.jelle.Id, Kind: "calendar", Component: "VEVENT", Slug: "work", Name: "Work", Source: "local", Work: true, LeaveOut: true})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func connect(t *testing.T, app core.App, viewer *core.Record, subs ...string) subscriptions.Client {
	t.Helper()
	c := subscriptions.NewDefaultClient()
	c.Set(apis.RealtimeClientAuthKey, viewer)
	c.Subscribe(subs...)
	app.SubscriptionsBroker().Register(c)
	t.Cleanup(func() { app.SubscriptionsBroker().Unregister(c.Id()) })
	return c
}

func receive(c subscriptions.Client, wait time.Duration) (map[string]any, bool) {
	select {
	case m := <-c.Channel():
		var out map[string]any
		_ = json.Unmarshal(m.Data, &out)
		return out, true
	case <-time.After(wait):
		return nil, false
	}
}

func event(uid, extra string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261101T000000Z\r\n" +
		"DTSTART:20261110T090000Z\r\nDTEND:20261110T100000Z\r\nSUMMARY:" + uid + "\r\n" + extra + "END:VEVENT\r\nEND:VCALENDAR\r\n")
}

func ids(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestMessageReachesViewersAtBusyOrAboveAndNobodyElse(t *testing.T) {
	w := newWorld(t)
	topic := "calendar/" + w.personal.ID
	owner, adult, kid := connect(t, w.app, w.jelle, topic), connect(t, w.app, w.mila, topic), connect(t, w.app, w.nina, topic)
	elsewhere := connect(t, w.app, w.mila, "calendar/other")

	res, err := w.store.Put(context.Background(), w.personal.ID, "a.ics", event("a", ""), calstore.PutOptions{Via: "api"})
	if err != nil {
		t.Fatal(err)
	}
	w.n.Flush()
	for name, c := range map[string]subscriptions.Client{"owner": owner, "adult at titles": adult, "kid at busy": kid} {
		msg, ok := receive(c, time.Second)
		if !ok {
			t.Errorf("%s got nothing", name)
			continue
		}
		if msg["collection"] != w.personal.ID || msg["modseq"].(float64) != float64(res.Object.Modseq) || msg["ruleEpoch"].(float64) != 0 {
			t.Errorf("%s: %v", name, msg)
		}
		if got := ids(msg["changed"]); len(got) != 1 || got[0] != res.Object.ID || len(ids(msg["removed"])) != 0 {
			t.Errorf("%s: changed %v removed %v", name, msg["changed"], msg["removed"])
		}
		if len(msg) != 5 {
			t.Errorf("%s: a message carries ids only: %v", name, msg)
		}
	}
	if m, ok := receive(elsewhere, 100*time.Millisecond); ok {
		t.Errorf("another topic got %v", m)
	}
}

func TestBurstsFoldIntoOneMessageAfter250msAndDeletesAreRemoved(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	c := connect(t, w.app, w.mila, "calendar/"+w.family.ID)
	var objs []*calstore.Object
	for _, uid := range []string{"a", "b", "c"} {
		res, err := w.store.Put(ctx, w.family.ID, uid+".ics", event(uid, ""), calstore.PutOptions{Via: "api"})
		if err != nil {
			t.Fatal(err)
		}
		objs = append(objs, res.Object)
	}
	if _, ok := receive(c, 100*time.Millisecond); ok {
		t.Fatal("a message went out before the fold ended")
	}
	msg, ok := receive(c, 2*time.Second) // no Flush: the timer does it
	if !ok {
		t.Fatal("the fold never ended")
	}
	if got := ids(msg["changed"]); len(got) != 3 || msg["modseq"].(float64) != float64(objs[2].Modseq) {
		t.Errorf("one message for three writes: %v", msg)
	}
	if _, ok := receive(c, 400*time.Millisecond); ok {
		t.Error("a second message followed")
	}

	if err := w.store.Delete(ctx, w.family.ID, "b.ics", ""); err != nil {
		t.Fatal(err)
	}
	w.n.Flush()
	msg, ok = receive(c, time.Second)
	if !ok || len(ids(msg["changed"])) != 0 || len(ids(msg["removed"])) != 1 || ids(msg["removed"])[0] != objs[1].ID {
		t.Errorf("delete: %v %v", msg, ok)
	}
}

func TestAnObjectAPersonMayNotSeeArrivesAsRemoved(t *testing.T) {
	w := newWorld(t)
	topic := "calendar/" + w.work.ID
	// Mila sees Jelle's work calendar at busy; leave-out hides his transparent events from her.
	owner, adult := connect(t, w.app, w.jelle, topic), connect(t, w.app, w.mila, topic)
	hidden, err := w.store.Put(context.Background(), w.work.ID, "free.ics", event("free", "TRANSP:TRANSPARENT\r\n"), calstore.PutOptions{Via: "api"})
	if err != nil {
		t.Fatal(err)
	}
	shown, err := w.store.Put(context.Background(), w.work.ID, "busy.ics", event("busy", ""), calstore.PutOptions{Via: "api"})
	if err != nil {
		t.Fatal(err)
	}
	w.n.Flush()
	msg, _ := receive(owner, time.Second)
	if len(ids(msg["changed"])) != 2 || len(ids(msg["removed"])) != 0 {
		t.Errorf("owner: %v", msg)
	}
	msg, ok := receive(adult, time.Second)
	if !ok {
		t.Fatal("Mila got nothing")
	}
	if got := ids(msg["changed"]); len(got) != 1 || got[0] != shown.Object.ID {
		t.Errorf("Mila changed = %v", got)
	}
	if got := ids(msg["removed"]); len(got) != 1 || got[0] != hidden.Object.ID {
		t.Errorf("Mila removed = %v, want the hidden object so that a client drops what an edit hid", got)
	}

	// Only a hidden object changed: Mila hears about it as removed; a helper hears nothing.
	only, _ := w.store.Put(context.Background(), w.work.ID, "free2.ics", event("free2", "TRANSP:TRANSPARENT\r\n"), calstore.PutOptions{Via: "api"})
	w.n.Flush()
	msg, ok = receive(adult, time.Second)
	if !ok || len(ids(msg["changed"])) != 0 || ids(msg["removed"])[0] != only.Object.ID {
		t.Errorf("hidden only: %v %v", msg, ok)
	}
}

func TestRuleChangesAreAnnouncedAtOnceToWhoStillSees(t *testing.T) {
	w := newWorld(t)
	topic := "calendar/" + w.personal.ID
	adult, kid := connect(t, w.app, w.mila, topic), connect(t, w.app, w.nina, topic)
	hide := visibility.Hidden
	if err := w.vis.SetRules(context.Background(), w.personal.ID, []visibility.RuleChange{{Viewer: "role:kid", Level: &hide}}, nil); err != nil {
		t.Fatal(err)
	}
	msg, ok := receive(adult, time.Second) // no Flush: rule messages are not folded
	if !ok || msg["rules"] != true || msg["ruleEpoch"].(float64) != 1 || msg["collection"] != w.personal.ID || msg["changed"] != nil {
		t.Errorf("Mila: %v %v", msg, ok)
	}
	if m, ok := receive(kid, 200*time.Millisecond); ok {
		t.Errorf("a kid who now sees nothing got %v", m)
	}
}

func TestCardsUseTheContactsTopicWithABookField(t *testing.T) {
	w := newWorld(t)
	card := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:11111111-1111-4111-8111-111111111111\r\nFN:Oma\r\nEND:VCARD\r\n"
	adult, kid := connect(t, w.app, w.mila, "contacts/"+w.book.ID), connect(t, w.app, w.nina, "contacts/"+w.book.ID)
	calendarTopic := connect(t, w.app, w.mila, "calendar/"+w.book.ID)
	res, err := w.store.Put(context.Background(), w.book.ID, "oma.vcf", []byte(card), calstore.PutOptions{Via: "api"})
	if err != nil {
		t.Fatal(err)
	}
	w.n.Flush()
	for name, c := range map[string]subscriptions.Client{"adult": adult, "kid": kid} {
		msg, ok := receive(c, time.Second)
		if !ok || msg["book"] != w.book.ID || msg["collection"] != nil || ids(msg["changed"])[0] != res.Object.ID {
			t.Errorf("%s: %v %v", name, msg, ok)
		}
	}
	if m, ok := receive(calendarTopic, 100*time.Millisecond); ok {
		t.Errorf("the calendar topic of a book got %v", m)
	}
}

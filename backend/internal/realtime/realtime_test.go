// @file realtime_test.go
// @description Tests Publish: only signed-in subscribers of the topic receive it, each gets what the builder made for them, and the builder can skip a viewer.
package realtime_test

import (
	"encoding/json"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"harbour/internal/realtime"
	"harbour/internal/testutil"
)

func connect(t *testing.T, app core.App, viewer *core.Record, subs ...string) subscriptions.Client {
	t.Helper()
	c := subscriptions.NewDefaultClient()
	if viewer != nil {
		c.Set(apis.RealtimeClientAuthKey, viewer)
	}
	c.Subscribe(subs...)
	app.SubscriptionsBroker().Register(c)
	t.Cleanup(func() { app.SubscriptionsBroker().Unregister(c.Id()) })
	return c
}

func receive(t *testing.T, c subscriptions.Client) (subscriptions.Message, bool) {
	t.Helper()
	select {
	case m := <-c.Channel():
		return m, true
	case <-time.After(300 * time.Millisecond):
		return subscriptions.Message{}, false
	}
}

func TestPublishReachesOnlySignedInSubscribersWithTheirOwnData(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	adult := testutil.CreateAdult(t, app, "adult@example.com")
	kid := testutil.CreateKid(t, app, "kid@example.com")

	forAdult := connect(t, app, adult, "household")
	forKid := connect(t, app, kid, "household?options=%7B%7D") // subscription options after the topic
	elsewhere := connect(t, app, adult, "other")
	anonymous := connect(t, app, nil, "household")

	realtime.Publish(app, realtime.TopicHousehold, func(v *core.Record) (any, bool) {
		return map[string]any{"viewer": v.GetString("role")}, true
	})

	for name, c := range map[string]subscriptions.Client{"adult": forAdult, "kid": forKid} {
		m, ok := receive(t, c)
		if !ok {
			t.Fatalf("%s got nothing", name)
		}
		var got map[string]string
		if err := json.Unmarshal(m.Data, &got); err != nil || got["viewer"] != name {
			t.Errorf("%s got %s (%v)", name, m.Data, err)
		}
	}
	if _, ok := receive(t, elsewhere); ok {
		t.Error("a subscriber of another topic got the message")
	}
	if _, ok := receive(t, anonymous); ok {
		t.Error("an anonymous connection got a custom topic")
	}
}

func TestBuilderCanSkipAViewer(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	adult := testutil.CreateAdult(t, app, "adult@example.com")
	kid := testutil.CreateKid(t, app, "kid@example.com")
	a := connect(t, app, adult, "household")
	k := connect(t, app, kid, "household")

	realtime.Publish(app, realtime.TopicHousehold, func(v *core.Record) (any, bool) { return 1, v.GetString("role") == "adult" })

	if _, ok := receive(t, a); !ok {
		t.Error("the adult must get it")
	}
	if _, ok := receive(t, k); ok {
		t.Error("the kid was skipped by the builder")
	}
}

func TestPublishWithNoClientsIsANoop(t *testing.T) {
	app := testutil.NewApp(t)
	realtime.Publish(app, realtime.TopicHousehold, func(*core.Record) (any, bool) { t.Fatal("no one to build for"); return nil, false })
}

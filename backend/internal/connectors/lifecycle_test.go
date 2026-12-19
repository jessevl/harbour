// @file lifecycle_test.go
// @description Tests of Disconnect (with and without keep, the mail account, the revoke answer), the realtime messages `connectors` and `sources`, the schedule (work days skip the weekend with a fake clock), the history, patching a connector, and that no token or password ever reaches a log, an error or a column in the clear.
// Used by: go test.
package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"harbour/internal/calstore"
	"harbour/internal/visibility"
)

type fakeMail struct{ disconnected []string }

func (m *fakeMail) Disconnect(_ context.Context, id string) error {
	m.disconnected = append(m.disconnected, id)
	return nil
}

func TestDisconnectDropsTheCopies(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	res, err := e.reg.Disconnect(ctx, rec.Id, false)
	if err != nil || res != ForgetOnly {
		t.Fatalf("Disconnect = %q, %v", res, err)
	}
	if _, err := e.store.Collection(ctx, cal.ID); err == nil {
		t.Error("the collection survived")
	}
	if _, err := e.reg.load(rec.Id); err == nil {
		t.Error("the connector survived")
	}
	for _, q := range []string{"connector_items", "connector_cursors", "connector_log"} {
		var n int
		_ = e.app.DB().NewQuery("SELECT COUNT(*) FROM " + q).Row(&n)
		if n != 0 {
			t.Errorf("%s still holds %d rows", q, n)
		}
	}
	if e.tp.revokes != 1 {
		t.Errorf("revokes = %d", e.tp.revokes)
	}
}

func TestDisconnectKeepLeavesLocalCollections(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	cal := e.coll(rec.Id, "cal1")
	if _, err := e.reg.Disconnect(ctx, rec.Id, true); err != nil {
		t.Fatal(err)
	}
	kept, err := e.store.Collection(ctx, cal.ID)
	if err != nil {
		t.Fatal("the copy is gone")
	}
	if kept.Source != "local" || kept.Connector != "" || kept.Remote != "" || e.storedObjects(kept.ID) != 1 {
		t.Errorf("kept = %+v with %d objects", kept, e.storedObjects(kept.ID))
	}
	if _, err := e.store.Put(ctx, kept.ID, "x.ics", evt("x@test", "Mine now"), calstore.PutOptions{Via: "api"}); err != nil {
		t.Errorf("a kept calendar is not writable: %v", err)
	}
	if n := len(e.tp.writeLog()); n != 0 {
		t.Errorf("provider writes = %d", n)
	}
}

func TestDisconnectEndsTheMailAccountAndWorksWhenRevoked(t *testing.T) {
	e := newEnv(t)
	fm := &fakeMail{}
	e.reg.SetMail(fm)
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	col, _ := e.app.FindCollectionByNameOrId("mail_accounts")
	acc := core.NewRecord(col)
	acc.Set("owner", e.jelle.Id)
	acc.Set("address", "jelle@outlook.test")
	acc.Set("protocol", "imap")
	acc.Set("auth", "xoauth2")
	acc.Set("connector", rec.Id)
	if err := e.app.Save(acc); err != nil {
		t.Fatal(err)
	}
	v, _ := e.reg.Full(ctx, e.record(rec.Id))
	if v.MailAccount != acc.Id || !v.Permissions.Mail {
		t.Errorf("view mail = %q %v", v.MailAccount, v.Permissions.Mail)
	}
	e.tp.revoked = true
	_, _ = e.sync(rec.Id) // revoked
	if _, err := e.reg.Disconnect(ctx, rec.Id, false); err != nil {
		t.Fatalf("a revoked connector must still disconnect: %v", err)
	}
	if len(fm.disconnected) != 1 || fm.disconnected[0] != acc.Id {
		t.Errorf("mail disconnected = %v", fm.disconnected)
	}
}

func TestRealtimeReachesTheOwner(t *testing.T) {
	e := newEnv(t)
	connect := func(viewer *core.Record, topics ...string) subscriptions.Client {
		c := subscriptions.NewDefaultClient()
		c.Set(apis.RealtimeClientAuthKey, viewer)
		c.Subscribe(topics...)
		e.app.SubscriptionsBroker().Register(c)
		t.Cleanup(func() { e.app.SubscriptionsBroker().Unregister(c.Id()) })
		return c
	}
	owner := connect(e.jelle, TopicConnectors, TopicSources)
	other := connect(e.mila, TopicConnectors, TopicSources)
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	drain := func(c subscriptions.Client) {
		for {
			select {
			case <-c.Channel():
			case <-time.After(150 * time.Millisecond):
				return
			}
		}
	}
	drain(owner)
	drain(other)

	e.tp.down = true
	for i := 0; i < 3; i++ {
		_, _ = e.sync(rec.Id)
	}
	got := map[string]map[string]any{} // messages are sent from separate goroutines, so order is not promised: keep the one that matters
	for done := false; !done; {
		select {
		case m := <-owner.Channel():
			var d map[string]any
			_ = json.Unmarshal(m.Data, &d)
			if k := m.Name + "/owner"; got[k] == nil || d["state"] == "failing" {
				got[k] = d
			}
		case <-time.After(300 * time.Millisecond):
			done = true
		}
	}
	if d := got["connectors/owner"]; d == nil || d["state"] != "failing" || d["stateWords"] != "Test not reachable" {
		t.Errorf("connectors message = %v", d)
	}
	if got["sources/owner"] == nil {
		t.Errorf("no sources message: %v", got)
	}
	// Another adult hears the short form of the connector but never a `sources` change.
	sawSources := false
	for {
		select {
		case m := <-other.Channel():
			var d map[string]any
			_ = json.Unmarshal(m.Data, &d)
			if m.Name == TopicSources {
				sawSources = true
			}
			if m.Name == TopicConnectors {
				if _, has := d["lastSyncAt"]; has {
					t.Errorf("another adult got the owner's form: %v", d)
				}
			}
			continue
		case <-time.After(300 * time.Millisecond):
		}
		break
	}
	if sawSources {
		t.Error("another adult was told the owner's buoy list changed")
	}
}

func TestWorkdaysSkipTheWeekend(t *testing.T) {
	ams, _ := time.LoadLocation("Europe/Amsterdam")
	at := func(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, ams) }
	s := Schedule{Every: "30m", During: "workdays"}
	for _, c := range []struct {
		now  time.Time
		want time.Time
	}{
		{at(2026, 11, 13, 18, 45), at(2026, 11, 16, 7, 0)}, // Friday evening: Monday 07:00 (Saturday and Sunday skipped)
		{at(2026, 11, 14, 10, 0), at(2026, 11, 16, 7, 0)},  // Saturday morning plus 30 minutes
		{at(2026, 11, 15, 12, 0), at(2026, 11, 16, 7, 0)},
		{at(2026, 11, 16, 5, 0), at(2026, 11, 16, 7, 0)}, // before the window: its start
		{at(2026, 11, 16, 9, 0), at(2026, 11, 16, 9, 30)},
		{at(2026, 11, 17, 18, 30), at(2026, 11, 18, 7, 0)},
	} {
		if got := nextRun(c.now, s, ams, 30*time.Minute); !got.Equal(c.want) {
			t.Errorf("nextRun(%s) = %s, want %s", c.now.Format(time.RFC3339), got.Format(time.RFC3339), c.want.Format(time.RFC3339))
		}
	}
	if nextRun(at(2026, 11, 14, 10, 0), Schedule{Every: "30m", During: "always"}, ams, 30*time.Minute) != at(2026, 11, 14, 10, 30) {
		t.Error("always must not skip")
	}
	if withinSchedule(at(2026, 11, 14, 10, 0), s, ams) || !withinSchedule(at(2026, 11, 13, 10, 0), s, ams) {
		t.Error("withinSchedule is wrong for Saturday or Friday")
	}
}

func TestSyncSchedulesTheNextCheckInTheWindow(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	ams, _ := time.LoadLocation("Europe/Amsterdam")
	if _, err := e.app.DB().NewQuery("UPDATE household SET timeZone = 'Europe/Amsterdam'").Execute(); err != nil {
		t.Fatal(err)
	}
	sched := Schedule{Every: "30m", During: "workdays"}
	if err := e.reg.Patch(ctx, rec.Id, PatchInput{Schedule: &sched}); err != nil {
		t.Fatal(err)
	}
	e.clock.t = time.Date(2026, 11, 13, 18, 45, 0, 0, ams) // Friday evening
	if _, err := e.reg.Sync(ctx, rec.Id); err != nil {
		t.Fatal(err)
	}
	next := e.record(rec.Id).GetDateTime("nextSyncAt").Time().In(ams)
	if want := time.Date(2026, 11, 16, 7, 0, 0, 0, ams); !next.Equal(want) {
		t.Errorf("nextSyncAt = %s, want Monday 07:00", next.Format(time.RFC3339))
	}
}

func TestHistoryKeepsFifty(t *testing.T) {
	e := newEnv(t)
	rec := e.connect("copy", "write", "write")
	for i := 0; i < 60; i++ {
		e.mustSync(rec.Id)
	}
	h, err := e.reg.History(rec.Id)
	if err != nil || len(h) != 50 {
		t.Fatalf("history = %d entries, %v", len(h), err)
	}
	if h[0].Result != "unchanged" || h[0].At == "" {
		t.Errorf("newest = %+v", h[0])
	}
}

func TestPatchPermissionsAndSelection(t *testing.T) {
	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	e.tp.set("cal2", "b1", evt("b1@test", "Birthday"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)

	// Select the second calendar: it gets a collection and is synced.
	if err := e.reg.Patch(ctx, rec.Id, PatchInput{Collections: []struct {
		ID       string `json:"id"`
		Selected bool   `json:"selected"`
	}{{ID: "remote:cal2", Selected: true}}}); err != nil {
		t.Fatal(err)
	}
	e.mustSync(rec.Id)
	bd := e.coll(rec.Id, "cal2")
	if e.storedObjects(bd.ID) != 1 {
		t.Error("the newly selected calendar was not synced")
	}
	// Contacts none removes the book and its copies.
	none := "none"
	if err := e.reg.Patch(ctx, rec.Id, PatchInput{Permissions: &struct {
		Calendar *string `json:"calendar"`
		Contacts *string `json:"contacts"`
	}{Contacts: &none}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := e.reg.collections(rec.Id)
	for _, c := range cs {
		if c.Kind == "addressbook" {
			t.Error("the book survived permission none")
		}
	}
	// What the family sees writes the adults' rule on each calendar.
	level := "everything"
	if err := e.reg.Patch(ctx, rec.Id, PatchInput{FamilyLevel: &level}); err != nil {
		t.Fatal(err)
	}
	v, _ := e.reg.Full(ctx, e.record(rec.Id))
	if v.FamilyLevel != "everything" {
		t.Errorf("familyLevel = %s", v.FamilyLevel)
	}
	rules, _ := e.vis.Rules(ctx, e.coll(rec.Id, "cal1").ID)
	if len(rules) != 1 || rules[0].Viewer != "role:adult" || rules[0].Level != visibility.Everything {
		t.Errorf("rules = %+v", rules)
	}
	bad := "secret"
	if err := e.reg.Patch(ctx, rec.Id, PatchInput{FamilyLevel: &bad}); err == nil {
		t.Error("a bad level was accepted")
	}
	every := Schedule{Every: "2m", During: "always"}
	if err := e.reg.Patch(ctx, rec.Id, PatchInput{Schedule: &every}); err == nil {
		t.Error("a schedule of 2 minutes was accepted")
	}
}

func TestNoSecretReachesALogAnErrorOrAColumn(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(old) })

	e := newEnv(t)
	e.tp.set("cal1", "r1", evt("u1@test", "Dentist"))
	rec := e.connect("copy", "write", "write")
	e.mustSync(rec.Id)
	e.tp.down = true
	var errs []string
	for i := 0; i < 3; i++ {
		_, err := e.sync(rec.Id)
		errs = append(errs, err.Error())
	}
	e.tp.down, e.tp.revoked = false, true
	_, err := e.sync(rec.Id)
	errs = append(errs, err.Error())

	if strings.Contains(buf.String(), secret) {
		t.Error("the app password was logged")
	}
	for _, s := range errs {
		if strings.Contains(s, secret) {
			t.Error("the app password is in an error")
		}
	}
	for _, q := range []string{"SELECT tokens FROM connectors", "SELECT error || note FROM connector_log", "SELECT stateWords FROM connectors"} {
		var vals []string
		if err := e.app.DB().NewQuery(q).Column(&vals); err != nil {
			t.Fatal(err)
		}
		for _, v := range vals {
			if strings.Contains(v, secret) {
				t.Errorf("%q holds the password in the clear", q)
			}
		}
	}
	h, _ := e.reg.History(rec.Id)
	for _, x := range h {
		if x.Result == "failed" && x.Error == "" {
			t.Error("a failed check has no error code")
		}
	}
	raw := e.record(rec.Id).GetString("tokens")
	if raw == "" || strings.Contains(raw, "app-pass") {
		t.Error("tokens are not sealed")
	}
	tok, err := e.reg.open(e.record(rec.Id))
	if err != nil || tok.Password != secret {
		t.Errorf("the sealed tokens do not open: %v", err)
	}
}

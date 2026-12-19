// @file feeds_test.go
// @description Tests of feeds that are not work calendars: a feed for Me follows its owner's default visibility rules and is not left out, a family feed is read-only and seen by the whole household, a hue is taken and checked, a webcal link is read as https, and netguard refuses a private address.
// Used by: go test.
package icsfeed_test

import (
	"errors"
	"testing"

	"harbour/internal/connectors"
	"harbour/internal/connectors/icsfeed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

func TestPersonalFeedFollowsDefaultRules(t *testing.T) {
	e := newEnv(t)
	url := "https://club.fake.harbour.test/matches.ics"
	e.set.ICS.Set(url, feedText(event("m1@t", "Match")))
	no := false
	rec, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: "webcal://club.fake.harbour.test/matches.ics", Name: "Club", For: "me", Work: &no, Hue: "green"})
	if err != nil {
		t.Fatal(err)
	}
	c := e.collection(rec.Id)
	if c.Owner != e.jelle.Id || c.Work || c.LeaveOut || c.Hue != "green" {
		t.Errorf("personal feed collection = %+v", c)
	}
	vis := visibility.New(e.app, e.store)
	adult := testutil.CreateAdult(t, e.app, "mila@example.com")
	kid := testutil.CreateKid(t, e.app, "nina@example.com")
	level := func(who interface{ GetString(string) string }, v visibility.Viewer) visibility.Level {
		t.Helper()
		l, err := vis.CollectionLevel(ctx, v, c)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	owner := level(e.jelle, visibility.ViewerOf(e.jelle))
	other := level(adult, visibility.ViewerOf(adult))
	child := level(kid, visibility.ViewerOf(kid))
	if owner != visibility.Everything {
		t.Errorf("owner sees %v", owner)
	}
	// The default rules of a person's calendar apply: an adult sees at least busy time, a kid no more than an adult.
	if other < visibility.Busy || child > other {
		t.Errorf("adult sees %v, kid sees %v", other, child)
	}
	// A work feed of the same person is left out of those defaults.
	yes := true
	w, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: url + "?work=1", Name: "Work", Work: &yes})
	if err != nil {
		t.Fatal(err)
	}
	wc := e.collection(w.Id)
	if !wc.LeaveOut || !wc.Work {
		t.Errorf("work feed = %+v", wc)
	}
}

func TestFamilyFeedLevels(t *testing.T) {
	e := newEnv(t)
	url := "https://school.fake.harbour.test/closed.ics"
	e.set.ICS.Set(url, feedText(event("closed@t", "School closed")))
	rec, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: url, Name: "School", For: "family"})
	if err != nil {
		t.Fatal(err)
	}
	c := e.collection(rec.Id)
	vis := visibility.New(e.app, e.store)
	adult := testutil.CreateAdult(t, e.app, "mila@example.com")
	kid := testutil.CreateKid(t, e.app, "nina@example.com")
	for name, who := range map[string]visibility.Viewer{"jelle": visibility.ViewerOf(e.jelle), "adult": visibility.ViewerOf(adult), "kid": visibility.ViewerOf(kid)} {
		l, err := vis.CollectionLevel(ctx, who, c)
		if err != nil || l != visibility.Everything {
			t.Errorf("%s sees the family feed at %v (%v)", name, l, err)
		}
		if vis.CanWrite(ctx, who, c) {
			t.Errorf("%s can write to a feed", name)
		}
	}
}

func TestFeedHueAndDuplicates(t *testing.T) {
	e := newEnv(t)
	url := "https://club.fake.harbour.test/matches.ics"
	e.set.ICS.Set(url, feedText(event("m1@t", "Match")))
	var ve *connectors.ValidationError
	if _, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: url, Hue: "chartreuse"}); !errors.As(err, &ve) || ve.Field != "hue" {
		t.Errorf("a bad hue = %v", err)
	}
	if _, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: url, Hue: "blue"}); err != nil {
		t.Fatal(err)
	}
	// The same link as webcal is the same feed.
	if _, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: "webcal://club.fake.harbour.test/matches.ics"}); !errors.As(err, &ve) || ve.Field != "url" {
		t.Errorf("a second copy = %v", err)
	}
}

func TestNetguardRefusesAPrivateAddress(t *testing.T) {
	e := newEnv(t)
	real := connectors.New(e.app, e.store, visibility.New(e.app, e.store), connectors.Options{})
	real.Register(icsfeed.New())
	rec, err := real.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: "https://127.0.0.1/private.ics", Name: "Home"})
	if err == nil {
		c := e.collection(rec.Id)
		if rec.GetString("state") == "ok" || c.ID == "" {
			t.Errorf("a private address was fetched: state %q", rec.GetString("state"))
		}
		var n int
		_ = e.app.DB().NewQuery("SELECT COUNT(*) FROM dav_objects WHERE collection = {:c}").Bind(map[string]any{"c": c.ID}).Row(&n)
		if n != 0 {
			t.Errorf("%d events came from a private address", n)
		}
	}
}

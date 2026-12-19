// @file service_test.go
// @description Tests of the rule order, the built-in defaults, the role caps, per-object levels, write rights, the pane order, and the rule epoch (rules, leave-out, work and role changes) against a temporary PocketBase app.
package visibility_test

import (
	"context"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/testutil"
	v "harbour/internal/visibility"
)

type world struct {
	app                          core.App
	store                        *calstore.Store
	svc                          *v.Service
	jelle, mila, nina, tim       *core.Record
	personal, work, family, kids *calstore.Collection // Jelle's personal and work calendars, Family, Nina's calendar
	meals, book, mila_book       *calstore.Collection
}

func level(t *testing.T, w *world, viewer *core.Record, c *calstore.Collection) v.Level {
	t.Helper()
	l, err := w.svc.CollectionLevel(context.Background(), v.ViewerOf(viewer), c)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func newWorld(t *testing.T) *world {
	t.Helper()
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	w := &world{app: app}
	w.jelle = testutil.CreatePerson(t, app, testutil.Person{Name: "Jelle", Email: "jelle@example.org", Admin: true})
	w.mila = testutil.CreatePerson(t, app, testutil.Person{Name: "Mila", Email: "mila@example.org"})
	w.nina = testutil.CreatePerson(t, app, testutil.Person{Name: "Nina", Role: "kid"})
	w.tim = testutil.CreatePerson(t, app, testutil.Person{Name: "Tim", Role: "kid"})
	w.store = calstore.New(app)
	w.svc = v.New(app, w.store)
	ctx := context.Background()
	if err := w.store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*core.Record{w.jelle, w.mila, w.nina, w.tim} {
		if err := w.store.EnsurePersonCollections(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	by := func(owner, kind, slug string) *calstore.Collection {
		c, err := w.store.CollectionBySlug(ctx, owner, kind, slug)
		if err != nil {
			t.Fatalf("%s/%s: %v", owner, slug, err)
		}
		return c
	}
	w.personal = by(w.jelle.Id, "calendar", "personal")
	w.family = by("", "calendar", "family")
	w.meals = by("", "calendar", "meals")
	w.kids = by(w.nina.Id, "calendar", "personal")
	w.book = by("", "addressbook", "family-book")
	w.mila_book = by(w.mila.Id, "addressbook", "contacts")
	var err error
	w.work, err = w.store.CreateCollection(ctx, calstore.Collection{Owner: w.jelle.Id, Kind: "calendar", Component: "VEVENT", Slug: "work", Name: "Work", Hue: "blue", Source: "local", Work: true, LeaveOut: true})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func lv(l v.Level) *v.Level { return &l }

func TestBuiltInDefaultsAndRoleCaps(t *testing.T) {
	w := newWorld(t)
	cases := []struct {
		name   string
		viewer *core.Record
		c      *calstore.Collection
		want   v.Level
	}{
		{"owner sees everything", w.jelle, w.personal, v.Everything},
		{"owner sees their work calendar", w.jelle, w.work, v.Everything},
		{"other adult: personal titles", w.mila, w.personal, v.Titles},
		{"other adult: work busy", w.mila, w.work, v.Busy},
		{"kid: adult personal busy", w.nina, w.personal, v.Busy},
		{"kid: adult work busy", w.nina, w.work, v.Busy},
		{"adult: kid personal everything", w.jelle, w.kids, v.Everything},
		{"kid: other kid personal titles", w.tim, w.kids, v.Titles},
		{"adult: family", w.mila, w.family, v.Everything},
		{"kid: family", w.nina, w.family, v.Everything},
		{"adult: family book", w.mila, w.book, v.Everything},
		{"kid: family book", w.nina, w.book, v.Everything},
		{"owner: only mine", w.mila, w.mila_book, v.Everything},
		{"other adult: only mine", w.jelle, w.mila_book, v.Hidden},
	}
	for _, tc := range cases {
		if got := level(t, w, tc.viewer, tc.c); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestRuleOrderAndCaps(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	set := func(c *calstore.Collection, ch ...v.RuleChange) {
		t.Helper()
		if err := w.svc.SetRules(ctx, c.ID, ch, nil); err != nil {
			t.Fatal(err)
		}
	}
	jelleDefault := func(ch ...v.RuleChange) {
		t.Helper()
		if err := w.svc.SetOwnerDefaults(ctx, w.jelle.Id, ch); err != nil {
			t.Fatal(err)
		}
	}
	mila, nina := "user:"+w.mila.Id, "user:"+w.nina.Id

	// An owner default for the role beats the built-in default.
	jelleDefault(v.RuleChange{Viewer: "role:adult", Level: lv(v.Everything)})
	if got := level(t, w, w.mila, w.personal); got != v.Everything {
		t.Errorf("owner default for the role: %s", got)
	}
	// ...and an owner default for the user beats the one for the role.
	jelleDefault(v.RuleChange{Viewer: mila, Level: lv(v.BusyPlace)})
	if got := level(t, w, w.mila, w.personal); got != v.BusyPlace {
		t.Errorf("owner default for the user: %s", got)
	}
	// A collection rule for the role beats the owner defaults, and the one for the user beats that.
	set(w.personal, v.RuleChange{Viewer: "role:adult", Level: lv(v.Hidden)})
	if got := level(t, w, w.mila, w.personal); got != v.Hidden {
		t.Errorf("collection rule for the role: %s", got)
	}
	set(w.personal, v.RuleChange{Viewer: mila, Level: lv(v.Titles)})
	if got := level(t, w, w.mila, w.personal); got != v.Titles {
		t.Errorf("collection rule for the user: %s", got)
	}
	// Removing the rule falls back to the next one.
	set(w.personal, v.RuleChange{Viewer: mila}, v.RuleChange{Viewer: "role:adult"})
	if got := level(t, w, w.mila, w.personal); got != v.BusyPlace {
		t.Errorf("after removing the collection rules: %s", got)
	}
	// Caps: kids stay at busy for an adult, whatever a rule says.
	set(w.personal, v.RuleChange{Viewer: nina, Level: lv(v.Everything)})
	if got := level(t, w, w.nina, w.personal); got != v.Busy {
		t.Errorf("kid cap: %s", got)
	}
	// A kid's own calendar has no kid cap: a rule can lift a sibling to everything.
	set(w.kids, v.RuleChange{Viewer: "user:" + w.tim.Id, Level: lv(v.Everything)}, v.RuleChange{Viewer: "role:kid", Level: lv(v.Busy)})
	if got := level(t, w, w.tim, w.kids); got != v.Everything {
		t.Errorf("sibling rule: %s", got)
	}
	// The family space follows rules too (an adult lowers a kid's view of Family).
	set(w.family, v.RuleChange{Viewer: "role:kid", Level: lv(v.Titles)})
	if got := level(t, w, w.nina, w.family); got != v.Titles {
		t.Errorf("family rule: %s", got)
	}
	// An unknown kind of viewer sees nothing.
	if got, _ := w.svc.CollectionLevel(ctx, v.Viewer{Kind: "unknown"}, w.family); got != v.Hidden {
		t.Errorf("unknown viewer: %s", got)
	}
	// A bad viewer is refused.
	if err := w.svc.SetRules(ctx, w.personal.ID, []v.RuleChange{{Viewer: "everyone", Level: lv(v.Busy)}}, nil); err == nil {
		t.Error("a malformed viewer was stored")
	}
}

func TestObjectAndComponentLevels(t *testing.T) {
	w := newWorld(t)
	mila, jelle := v.ViewerOf(w.mila), v.ViewerOf(w.jelle)
	ix := func(transp, status, class string) calstore.Index {
		return calstore.Index{Transp: transp, Status: status, Class: class}
	}
	cases := []struct {
		name   string
		viewer v.Viewer
		c      *calstore.Collection
		ix     calstore.Index
		want   v.Level
	}{
		{"leave-out hides transparent", mila, w.work, ix("TRANSPARENT", "", "PUBLIC"), v.Hidden},
		{"leave-out hides tentative", mila, w.work, ix("OPAQUE", "TENTATIVE", "PUBLIC"), v.Hidden},
		{"leave-out hides private", mila, w.work, ix("OPAQUE", "", "PRIVATE"), v.Hidden},
		{"leave-out hides confidential", mila, w.work, ix("OPAQUE", "", "CONFIDENTIAL"), v.Hidden},
		{"leave-out keeps the rest", mila, w.work, ix("OPAQUE", "CONFIRMED", "PUBLIC"), v.Busy},
		{"without leave-out private caps at busy", mila, w.personal, ix("OPAQUE", "", "PRIVATE"), v.Busy},
		{"without leave-out transparent shows", mila, w.personal, ix("TRANSPARENT", "", "PUBLIC"), v.Titles},
		{"the owner is never limited", jelle, w.work, ix("TRANSPARENT", "TENTATIVE", "PRIVATE"), v.Everything},
	}
	for _, tc := range cases {
		coll := level2(t, w, tc.viewer, tc.c)
		if got := w.svc.ObjectLevel(tc.viewer, tc.c, coll, tc.ix); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	root, _ := contentline.Parse([]byte("BEGIN:VEVENT\r\nUID:x\r\nCLASS:PRIVATE\r\nEND:VEVENT\r\n"))
	if got := w.svc.ComponentLevel(mila, w.work, v.Busy, root); got != v.Hidden {
		t.Errorf("component level: %s", got)
	}
	if got := w.svc.ComponentLevel(mila, w.personal, v.Titles, root); got != v.Busy {
		t.Errorf("component level without leave-out: %s", got)
	}
}

func level2(t *testing.T, w *world, viewer v.Viewer, c *calstore.Collection) v.Level {
	t.Helper()
	l, err := w.svc.CollectionLevel(context.Background(), viewer, c)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestWriteRights(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	can := func(u *core.Record, c *calstore.Collection) bool { return w.svc.CanWrite(ctx, v.ViewerOf(u), c) }
	if !can(w.jelle, w.personal) || can(w.mila, w.personal) || can(w.nina, w.personal) {
		t.Error("only the owner writes a personal calendar")
	}
	if !can(w.nina, w.kids) || can(w.jelle, w.kids) {
		t.Error("a kid writes their own calendar and nobody else's")
	}
	if !can(w.mila, w.family) || can(w.nina, w.family) {
		t.Error("only adults write Family")
	}
	if !can(w.mila, w.book) || can(w.nina, w.book) {
		t.Error("only adults write the Family book")
	}
	if !can(w.mila, w.mila_book) || can(w.jelle, w.mila_book) {
		t.Error("only the owner writes Only mine")
	}
	if can(w.jelle, w.meals) {
		t.Error("nobody writes a computed calendar")
	}
}

func TestCollectionsInPaneOrder(t *testing.T) {
	w := newWorld(t)
	views, err := w.svc.Collections(context.Background(), v.ViewerOf(w.mila), "calendar")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, view := range views {
		got = append(got, view.Collection.Slug+"/"+view.Collection.Owner)
		if view.Level < v.Busy {
			t.Errorf("%s listed at %s", view.Collection.Slug, view.Level)
		}
		if view.ReadOnly != (view.Collection.Computed != "" || (view.Collection.Owner != "" && view.Collection.Owner != w.mila.Id)) {
			t.Errorf("%s: readOnly = %v", view.Collection.Slug, view.ReadOnly)
		}
	}
	want := []string{"personal/" + w.mila.Id, "family/", "meals/", "birthdays/"}
	if len(got) < 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Errorf("order = %v, want it to start with %v", got, want)
	}
}

func epoch(t *testing.T, w *world, c *calstore.Collection) int64 {
	t.Helper()
	got, err := w.store.Collection(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got.RuleEpoch
}

func TestRuleEpochRisesOnRulesLeaveOutWorkAndRoleChanges(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.svc.RegisterHooks()
	e0 := epoch(t, w, w.personal)

	if err := w.svc.SetRules(ctx, w.personal.ID, []v.RuleChange{{Viewer: "role:kid", Level: lv(v.Hidden)}}, nil); err != nil {
		t.Fatal(err)
	}
	e1 := epoch(t, w, w.personal)
	if e1 <= e0 {
		t.Errorf("a rule change left the epoch at %d", e1)
	}
	// The same rule again changes nothing.
	if err := w.svc.SetRules(ctx, w.personal.ID, []v.RuleChange{{Viewer: "role:kid", Level: lv(v.Hidden)}}, nil); err != nil {
		t.Fatal(err)
	}
	if epoch(t, w, w.personal) != e1 {
		t.Error("a no-op raised the epoch")
	}
	// Leave-out and work.
	on := true
	if err := w.svc.SetRules(ctx, w.personal.ID, nil, &on); err != nil {
		t.Fatal(err)
	}
	e2 := epoch(t, w, w.personal)
	if e2 <= e1 {
		t.Error("leave-out did not raise the epoch")
	}
	if _, err := w.store.UpdateCollection(ctx, w.personal.ID, calstore.CollectionPatch{Work: &on}); err != nil {
		t.Fatal(err)
	}
	e3 := epoch(t, w, w.personal)
	if e3 <= e2 {
		t.Error("work did not raise the epoch")
	}
	// An owner's defaults raise every collection they own.
	if err := w.svc.SetOwnerDefaults(ctx, w.jelle.Id, []v.RuleChange{{Viewer: "role:kid", Level: lv(v.Hidden)}}); err != nil {
		t.Fatal(err)
	}
	if epoch(t, w, w.personal) <= e3 {
		t.Error("an owner default did not raise the epoch")
	}
	// A role change raises every collection's epoch.
	f0, m0 := epoch(t, w, w.family), epoch(t, w, w.kids)
	w.tim.Set("role", "adult")
	if err := w.app.Save(w.tim); err != nil {
		t.Fatal(err)
	}
	if epoch(t, w, w.family) <= f0 || epoch(t, w, w.kids) <= m0 {
		t.Error("a role change did not raise every epoch")
	}
	// Changing something else about a person does not.
	f1 := epoch(t, w, w.family)
	tim, err := w.app.FindRecordById("users", w.tim.Id)
	if err != nil {
		t.Fatal(err)
	}
	tim.Set("name", "Semmie")
	if err := w.app.Save(tim); err != nil {
		t.Fatal(err)
	}
	if epoch(t, w, w.family) != f1 {
		t.Error("a rename raised the epoch")
	}
}

func TestRuleTargetHook(t *testing.T) {
	w := newWorld(t)
	w.svc.RegisterHooks()
	col, _ := w.app.FindCollectionByNameOrId("visibility_rules")
	for name, set := range map[string]func(r *core.Record){
		"neither":    func(r *core.Record) {},
		"both":       func(r *core.Record) { r.Set("collection", w.personal.ID); r.Set("owner", w.jelle.Id) },
		"collection": nil,
	} {
		r := core.NewRecord(col)
		r.Set("viewer", "role:kid")
		r.Set("level", "busy")
		if set != nil {
			set(r)
		} else {
			r.Set("collection", w.personal.ID)
		}
		err := w.app.Save(r)
		if (name == "collection") != (err == nil) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// A rule saved through the record API is seen at once (the cache is cleared by the hook).
	if got := level(t, w, w.nina, w.personal); got != v.Busy {
		t.Errorf("level = %s", got)
	}
	if err := w.svc.SetRules(context.Background(), w.personal.ID, []v.RuleChange{{Viewer: "role:kid", Level: lv(v.Hidden)}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := level(t, w, w.nina, w.personal); got != v.Hidden {
		t.Errorf("after the rule changed: %s", got)
	}
}

func TestDeletingACollectionClearsItsRulesAndRuleQueriesUseTheIndex(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	if err := w.svc.SetRules(ctx, w.work.ID, []v.RuleChange{{Viewer: "role:kid", Level: lv(v.Hidden)}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.SetOwnerDefaults(ctx, w.jelle.Id, []v.RuleChange{{Viewer: "role:kid", Level: lv(v.Hidden)}}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"SELECT viewer, level FROM visibility_rules WHERE collection = {:id}",
		"SELECT viewer, level FROM visibility_rules WHERE collection = '' AND owner = {:id}",
	} {
		if plan := testutil.ExplainPlan(t, w.app, q, dbx.Params{"id": "x"}); !strings.Contains(plan, "idx_visibility_rules") {
			t.Errorf("%s:\n%s", q, plan)
		}
	}
	if err := w.store.DeleteCollection(ctx, w.work.ID); err != nil {
		t.Fatal(err)
	}
	rules, err := w.svc.Rules(ctx, w.work.ID)
	if err != nil || len(rules) != 0 {
		t.Errorf("rules left: %v %v", rules, err)
	}
	defaults, _ := w.svc.OwnerDefaults(ctx, w.jelle.Id)
	if len(defaults) != 1 {
		t.Errorf("an owner's defaults survive a deleted calendar: %v", defaults)
	}
}

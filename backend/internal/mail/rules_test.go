// @file rules_test.go
// @description Tests rules end to end: the built-in rule (made when missing, first, not deletable, its match fixed; a stored Family one neither listed nor run), the chip and folder actions on new mail, ordering, a change sorting the Inbox again, applying a folder rule to the last 30 days, validation, the Home mailbox's shared rules, and who may change which rule.
package mail

import (
	"context"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/jobs"
)

func TestBuiltinRulesAreMadeFirstAndStay(t *testing.T) {
	h := newHarness(t, Config{})
	ctx, p := context.Background(), h.adminP()
	rules, err := h.svc.ListRules(p)
	if err != nil || len(rules) != 1 {
		t.Fatalf("rules = %+v %v", rules, err)
	}
	up := rules[0]
	if up.Builtin != BuiltinUpdates || up.Name != "Automated and bulk mail" || !up.Match.Automated || up.Action.Chip != ChipUpdates || !up.Enabled || up.Owner != h.jelle.Id {
		t.Errorf("updates rule = %+v", up)
	}
	if again, _ := h.svc.ListRules(p); len(again) != 1 {
		t.Errorf("listing again made %d rules", len(again))
	}
	if err := h.svc.DeleteRule(ctx, p, up.ID); err == nil {
		t.Error("a built-in rule was deleted")
	}
	if _, err := h.svc.SaveRule(ctx, p, up.ID, ruleInput{Match: &RuleMatch{Subject: "x"}}); err == nil {
		t.Error("a built-in rule's match was changed")
	}
	if v, err := h.svc.SaveRule(ctx, p, up.ID, ruleInput{Name: ptr("Ours"), Action: &RuleAction{Chip: ChipInbox}}); err != nil || v.Name != "Ours" || v.Action.Chip != ChipInbox || v.Builtin != BuiltinUpdates {
		t.Errorf("rename and change a built-in rule: %+v %v", v, err)
	}
	// A Home mailbox has its own, listed after the person's.
	home := h.addAccount("", "home@mail.test", testPassword)
	rules, _ = h.svc.ListRules(p)
	if len(rules) != 2 || rules[1].Account != home.Id || rules[1].Owner != "" || rules[1].Builtin != BuiltinUpdates {
		t.Errorf("with the Home mailbox: %+v", rules)
	}
	if mila, _ := h.svc.ListRules(h.person(h.mila)); len(mila) != 2 || mila[0].Owner != h.mila.Id {
		t.Errorf("Mila's rules: %+v", mila)
	}
}

// A household can hold a stored built-in "Family senders" rule. While it says Family or the
// Inbox it is neither listed nor run, so it does not keep a later rule from putting a family sender under Updates;
// one a person gave a folder stays, listed and run.
func TestRetiredFamilyRule(t *testing.T) {
	h := newHarness(t, Config{})
	ctx, p := context.Background(), h.adminP()
	if _, err := h.svc.ListRules(p); err != nil {
		t.Fatal(err)
	}
	col, err := h.app.FindCollectionByNameOrId("mail_rules")
	if err != nil {
		t.Fatal(err)
	}
	old := core.NewRecord(col)
	old.Set("owner", h.jelle.Id)
	old.Set("builtin", BuiltinFamily)
	old.Set("name", "Family senders")
	old.Set("order", -5)
	old.Set("match", RuleMatch{Family: true})
	old.Set("action", RuleAction{Chip: ChipFamily})
	old.Set("enabled", true)
	if err := h.app.Save(old); err != nil {
		t.Fatal(err)
	}
	if rules, _ := h.svc.ListRules(p); len(rules) != 1 || rules[0].Builtin != BuiltinUpdates {
		t.Errorf("the retired rule is listed: %+v", rules)
	}
	if _, err := h.svc.SaveRule(ctx, p, "", ruleInput{Name: ptr("Grandma"), Order: ptr(10), Match: &RuleMatch{From: []string{"oma@x.test"}}, Action: &RuleAction{Chip: ChipUpdates}}); err != nil {
		t.Fatal(err)
	}
	run, _ := h.svc.rulesFor(h.app, h.acc)
	if chip, by := Chip(Msg{FromAddr: "oma@x.test", Family: true}, "", false, false, run); chip != ChipUpdates || by == old.Id {
		t.Errorf("Grandma's mail is under %q by %q, want Updates by her rule", chip, by)
	}
	old.Set("action", RuleAction{Folder: "f-family"})
	if err := h.app.Save(old); err != nil {
		t.Fatal(err)
	}
	if rules, _ := h.svc.ListRules(p); len(rules) != 3 || rules[0].ID != old.Id {
		t.Errorf("a Family rule with a folder is not listed first: %+v", rules)
	}
}

func TestBuiltinRulesSortTheInbox(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.cards["info@school.test"] = &SenderCard{UID: "urn:uuid:school", Org: true}
	h.deliver(mailSpec{from: "noreply@shop.test", subject: "Your order", id: "o@x.test"})
	h.deliver(mailSpec{from: "info@school.test", subject: "Sports day", id: "s@x.test"})
	h.deliver(mailSpec{from: "mila@example.com", fromName: "Mila", subject: "Dentist", id: "d@x.test"})
	h.deliver(mailSpec{from: "koos@bakker.test", subject: "Car pool", id: "c@x.test"})
	h.start()
	h.waitIndexed(4)
	h.eventually(3*time.Second, "the chips", func() bool { return h.threadBySubject("Your order").GetString("chip") == ChipUpdates })
	// Family mail and the rest are in the Inbox.
	for subject, want := range map[string]string{"Your order": ChipUpdates, "Sports day": "", "Dentist": "", "Car pool": ""} {
		if got := h.threadBySubject(subject).GetString("chip"); got != want {
			t.Errorf("%s is under %q, want %q", subject, got, want)
		}
	}
	// A household member's mail counts as unread for the account's people.
	if d := h.threadBySubject("Dentist"); !d.GetBool("inbox") || d.GetInt("unread") != 1 {
		t.Errorf("Mila's mail: inbox %v unread %d", d.GetBool("inbox"), d.GetInt("unread"))
	}
}

// Moving a newsletter from the Inbox to Updates with "always" makes a rule beside the
// built-in one, and turning off the built-in Updates rule puts automated mail back in the Inbox.
func TestAlwaysRuleBesideBuiltinsAndTurningOffUpdates(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	ctx, p := context.Background(), h.adminP()
	h.cards["nieuws@school.test"] = &SenderCard{UID: "urn:uuid:school", Org: true}
	// Each letter has its own date: the list is newest first, and a date has whole seconds only.
	h.deliver(mailSpec{from: "nieuws@school.test", subject: "School newsletter", id: "nl@x.test", body: "This month at school.", date: time.Now().Add(-2 * time.Hour)})
	h.deliver(mailSpec{from: "noreply@shop.test", subject: "Your receipt", id: "rc@x.test", date: time.Now().Add(-90 * time.Minute)})
	h.start()
	h.waitIndexed(2)
	h.eventually(3*time.Second, "the chips", func() bool { return h.threadBySubject("Your receipt").GetString("chip") == ChipUpdates })
	letter := h.threadBySubject("School newsletter")
	if letter.GetString("chip") != "" {
		t.Fatalf("the newsletter is under %q, want the Inbox", letter.GetString("chip"))
	}
	if _, err := h.svc.MoveChip(ctx, p, letter.Id, ChipUpdates, true); err != nil {
		t.Fatal(err)
	}
	rules, _ := h.svc.ListRules(p)
	if len(rules) != 2 || rules[0].Builtin != "" || rules[0].Match.From[0] != "nieuws@school.test" || rules[0].Action.Chip != ChipUpdates || rules[1].Builtin != BuiltinUpdates {
		t.Fatalf("the overview = %+v", rules)
	}
	// The rule holds without the move by hand: a new letter from the school is Updates too.
	h.deliver(mailSpec{from: "nieuws@school.test", subject: "School newsletter December", id: "nl2@x.test"})
	h.svc.SyncNow(h.acc.Id)
	h.eventually(3*time.Second, "the second letter", func() bool { return h.count("mail_messages") == 3 })
	h.eventually(3*time.Second, "the rule to sort it", func() bool { return h.threadBySubject("School newsletter December").GetString("chip") == ChipUpdates })

	if _, err := h.svc.SaveRule(ctx, p, rules[1].ID, ruleInput{Enabled: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if got := h.threadBySubject("Your receipt").GetString("chip"); got != "" {
		t.Errorf("with the built-in Updates rule off, the receipt is under %q, want the Inbox", got)
	}
	if got := h.threadBySubject("School newsletter December").GetString("chip"); got != ChipUpdates {
		t.Errorf("the person's own rule no longer holds: %q", got)
	}
	all, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipAll, limit: 50})
	up, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipUpdates, limit: 50})
	if len(all.Threads) != 3 || subjectsOf(up) != "School newsletter December,School newsletter" {
		t.Errorf("all %v, updates %v", subjects(all), subjects(up))
	}
	// A rule above the person's that keeps the school in the Inbox puts the letters back there.
	keep, err := h.svc.SaveRule(ctx, p, "", ruleInput{Name: ptr("School"), Match: &RuleMatch{From: []string{"@school.test"}}, Action: &RuleAction{Chip: ChipInbox}})
	if err != nil || keep.Action.Chip != ChipInbox {
		t.Fatalf("keep rule = %+v %v", keep, err)
	}
	if _, err := h.svc.OrderRules(ctx, p, []string{keep.ID, rules[0].ID, rules[1].ID}); err != nil {
		t.Fatal(err)
	}
	if got := h.threadBySubject("School newsletter December").GetString("chip"); got != "" {
		t.Errorf("after ordering, the letter is under %q", got)
	}
	if again, _ := h.svc.ListRules(p); again[0].ID != keep.ID || again[0].Order != 1 || again[2].Order != 3 {
		t.Errorf("order = %+v", again)
	}
}

func TestRuleFolderActionMovesAtTheProvider(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	p := h.adminP()
	h.start()
	h.waitState("ok")
	junk, _ := h.svc.roleFolder(h.acc.Id, "junk")
	if _, err := h.svc.SaveRule(context.Background(), p, "", ruleInput{Match: &RuleMatch{Subject: "discount"}, Action: &RuleAction{Folder: junk.Id}}); err != nil {
		t.Fatal(err)
	}
	h.deliver(mailSpec{from: "shop@x.test", subject: "Big DISCOUNT today", id: "d@x.test"})
	h.eventually(3*time.Second, "the message to be moved", func() bool { return h.box.Count("Junk") == 1 })
	if h.box.Count("INBOX") != 0 {
		t.Error("the message is still in the Inbox")
	}
}

func TestApplyRuleToTheLast30Days(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	ctx, p := context.Background(), h.adminP()
	h.deliver(mailSpec{from: "info@school.test", subject: "Letter one", id: "l1@x.test"})
	h.deliver(mailSpec{from: "info@school.test", subject: "Letter two", id: "l2@x.test"})
	h.deliver(mailSpec{from: "friend@x.test", subject: "Hello", id: "h@x.test"})
	h.start()
	h.waitIndexed(3)
	kept := h.makeFolder("School")
	rule, err := h.svc.SaveRule(ctx, p, "", ruleInput{Match: &RuleMatch{From: []string{"info@school.test"}}, Action: &RuleAction{Folder: kept.Id}})
	if err != nil {
		t.Fatal(err)
	}
	// An old message must not be touched: age it beyond 30 days.
	old := h.message("Letter two")
	old.Set("date", time.Now().AddDate(0, 0, -40))
	if err := h.app.Save(old); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.ApplyRule(ctx, rule.ID); err != nil {
		t.Fatal(err)
	}
	if h.box.Count("School") != 1 || h.box.Count("INBOX") != 2 {
		t.Errorf("school %d, inbox %d", h.box.Count("School"), h.box.Count("INBOX"))
	}
}

func TestRuleJobsAreRegistered(t *testing.T) {
	h := newHarness(t, Config{})
	m := jobs.New(h.app, 1)
	RegisterJobs(m, h.svc)
	ctx := context.Background()
	if err := h.svc.QueueApplyRule(ctx, h.adminP(), "missing"); err == nil {
		t.Error("a missing rule was queued")
	}
	rule, err := h.svc.SaveRule(ctx, h.adminP(), "", ruleInput{Match: &RuleMatch{Subject: "x"}, Action: &RuleAction{Chip: ChipUpdates}})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.svc.QueueApplyRule(ctx, h.adminP(), rule.ID); err != nil {
		t.Errorf("queue: %v", err)
	}
	var n int
	_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM jobs WHERE type IN ('mail-rule-apply', 'mail-rechip')").Row(&n)
	if n != 2 {
		t.Errorf("%d jobs queued, want the apply and one sort of the Inbox", n)
	}
}

func TestRuleValidationAndOwnership(t *testing.T) {
	h := newHarness(t, Config{})
	ctx, p, mila := context.Background(), h.adminP(), h.person(h.mila)
	bad := []ruleInput{
		{},
		{Match: &RuleMatch{}, Action: &RuleAction{Chip: ChipFamily}},
		{Match: &RuleMatch{Subject: "x"}, Action: &RuleAction{}},
		{Match: &RuleMatch{Subject: "x"}, Action: &RuleAction{Chip: "needs-you"}},
		{Match: &RuleMatch{Subject: "x"}, Action: &RuleAction{Chip: ChipFamily}, Account: ptr("nope")},
	}
	for i, in := range bad {
		if _, err := h.svc.SaveRule(ctx, p, "", in); err == nil {
			t.Errorf("bad[%d] was accepted", i)
		}
	}
	// An older client's "family" is the Inbox.
	mine, err := h.svc.SaveRule(ctx, p, "", ruleInput{Name: ptr("Mine"), Match: &RuleMatch{Subject: "x"}, Action: &RuleAction{Chip: ChipFamily}})
	if err != nil || mine.Action.Chip != ChipInbox {
		t.Fatalf("mine = %+v %v", mine, err)
	}
	if _, err := h.svc.SaveRule(ctx, mila, mine.ID, ruleInput{Name: ptr("Hijacked")}); err == nil {
		t.Error("Mila changed Jelle's rule")
	}
	if err := h.svc.DeleteRule(ctx, mila, mine.ID); err == nil {
		t.Error("Mila deleted Jelle's rule")
	}
	if _, err := h.svc.OrderRules(ctx, mila, []string{mine.ID}); err == nil {
		t.Error("Mila ordered Jelle's rules")
	}
	// The Home mailbox's rules belong to the adults together.
	home := h.addAccount("", "home@mail.test", testPassword)
	shared, err := h.svc.SaveRule(ctx, p, "", ruleInput{Name: ptr("Home"), Account: &home.Id, Match: &RuleMatch{From: []string{"@bank.test"}}, Action: &RuleAction{Chip: ChipUpdates}})
	if err != nil || shared.Owner != "" {
		t.Fatalf("home rule: %+v %v", shared, err)
	}
	rules, _ := h.svc.ListRules(mila)
	var names []string
	for _, r := range rules {
		if r.Builtin == "" {
			names = append(names, r.Name)
		}
	}
	if len(names) != 1 || names[0] != "Home" {
		t.Errorf("Mila sees %v of her own and shared rules, want only the Home mailbox's", names)
	}
	if _, err := h.svc.SaveRule(ctx, mila, shared.ID, ruleInput{Enabled: ptr(false)}); err != nil {
		t.Errorf("an adult changes the Home mailbox's rule: %v", err)
	}
	if _, err := h.svc.OrderRules(ctx, p, []string{mine.ID, shared.ID}); err == nil {
		t.Error("rules of two lists were ordered together")
	}
	if err := h.svc.DeleteRule(ctx, p, mine.ID); err != nil {
		t.Error(err)
	}
	if rules, _ := h.svc.ListRules(p); len(rules) != 3 {
		t.Errorf("Jelle sees %d rules after deleting his own, want his built-in one and the Home mailbox's two", len(rules))
	}
}

// Every job type of mail has a deadline, so a hung server cannot hold a worker for ever.
func TestMailJobsHaveDeadlines(t *testing.T) {
	h := newHarness(t, Config{})
	m := jobs.New(h.app, 1)
	RegisterJobs(m, h.svc)
	for _, typ := range []string{sendJob, draftSyncJob, ruleApplyJob, rechipJob, cacheEmptyJob} {
		if m.Timeout(typ) <= 0 {
			t.Errorf("job %s has no deadline", typ)
		}
	}
}

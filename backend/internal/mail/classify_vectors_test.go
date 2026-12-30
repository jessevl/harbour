// @file classify_vectors_test.go
// @description Runs every message and thread case of shared/extract-vectors.json through the built-in rules (Chip, IsAutomated, WantsReader, IsFamily), with the vectors' senders as Family-book cards: a case whose `tray` is "updates" is under Updates and only those, and the rest (a `tray` of "family" too) are in the Inbox (`forPeople` is not read here). Also the chip's order of precedence, the rule match, IsAutomated, WantsReader and AsksReader.
package mail

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type vecPerson struct {
	ID, Name, Role string
	Group          *string
	Addresses      []string
}

type vecSender struct {
	Address  string
	Name     string
	Kind     string
	Folder   string
	Home     *string
	KnowsVia []string
}

type vecMessage struct {
	From    struct{ Name, Address string }
	Subject string
	Headers map[string]string
	Text    string
	// Calendar is the iCalendar text of an iMIP message, or null.
	Calendar *string
}

type vecFinding struct {
	State string
	For   []string
}

type vecCase struct {
	Name     string
	Kind     string
	Messages []vecMessage
	Expect   struct {
		Findings  []vecFinding
		Tray      *string
		ForPeople *[]string
	}
}

func loadVectors(t *testing.T) (people []vecPerson, cards MapCards, cases []vecCase) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "shared", "extract-vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Context struct {
			People  []vecPerson
			Senders []vecSender
		}
		Cases []vecCase
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	people = doc.Context.People
	cards = MapCards{}
	for _, s := range doc.Context.Senders {
		cards[strings.ToLower(s.Address)] = &SenderCard{UID: s.Address, Org: s.Kind == "org", Member: s.Home != nil, Folder: s.Folder, KnowsVia: s.KnowsVia}
	}
	return people, cards, doc.Cases
}

func isOwn(people []vecPerson, addr string) bool {
	for _, p := range people {
		if slices.Contains(p.Addresses, strings.ToLower(addr)) {
			return true
		}
	}
	return false
}

// builtins are the built-in rules as a person has them out of the box.
func builtins() []Rule {
	var out []Rule
	for _, b := range builtinRules {
		out = append(out, Rule{ID: b.key, Builtin: b.key, Match: b.match, Action: RuleAction{Chip: b.chip}, Enabled: true})
	}
	return out
}

func TestVectorsUnderTheBuiltinRules(t *testing.T) {
	people, cards, cases := loadVectors(t)
	ran := 0
	for _, c := range cases {
		if c.Kind == "compose" || c.Expect.Tray == nil {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			// The newest message from someone else decides the chip.
			var last *vecMessage
			for i := range c.Messages {
				if !isOwn(people, c.Messages[i].From.Address) {
					last = &c.Messages[i]
				}
			}
			if last == nil {
				t.Skip("no incoming message")
			}
			imip := ""
			if last.Calendar != nil {
				if _, after, ok := strings.Cut(*last.Calendar, "METHOD:"); ok {
					imip, _, _ = strings.Cut(after, "\r")
				}
			}
			m := Msg{
				FromAddr: last.From.Address, FromName: last.From.Name, Subject: last.Subject, ListID: last.Headers["List-Id"],
				Automated: IsAutomated(last.Headers, imip, last.From.Address),
				Wants:     WantsReader(last.From.Address, last.Subject, imip),
				Family:    IsFamily(false, cards.Sender(context.Background(), last.From.Address)),
			}
			got, rule := Chip(m, "", false, false, builtins())
			switch *c.Expect.Tray {
			case "updates":
				if got != ChipUpdates {
					t.Errorf("chip = %q (rule %q), want updates", got, rule)
				}
			default: // family mail and the rest are in the Inbox
				if got == ChipUpdates {
					t.Errorf("a case that was not automated is under Updates (rule %q)", rule)
				}
			}
			ran++
		})
	}
	if ran < 50 {
		t.Errorf("only %d vector cases ran", ran)
	}
}

func TestChipInOrder(t *testing.T) {
	robot := Msg{FromAddr: "noreply@shop.test", Automated: true}
	school := Msg{FromAddr: "info@school.test", Family: true}
	club := []Rule{{ID: "r1", Enabled: true, Match: RuleMatch{From: []string{"@club.test"}}, Action: RuleAction{Chip: ChipFamily}}}
	cases := []struct {
		name      string
		m         Msg
		manual    string
		hasManual bool
		muted     bool
		rules     []Rule
		want, by  string
	}{
		{"by hand beats everything", robot, ChipInbox, true, true, builtins(), "", ""},
		{"an older move by hand to Family is the Inbox", robot, ChipFamily, true, false, builtins(), "", ""},
		{"all by hand is no chip", robot, ChipAll, true, false, builtins(), "", ""},
		{"muted is updates", school, "", false, true, builtins(), ChipUpdates, ""},
		{"a person's rule first; an older Family rule keeps mail in the Inbox", Msg{FromAddr: "x@club.test", Automated: true}, "", false, false, append(club, builtins()...), "", "r1"},
		{"automated is updates", robot, "", false, false, builtins(), ChipUpdates, BuiltinUpdates},
		{"automated family mail is updates", Msg{FromAddr: "news@school.test", Automated: true, Family: true}, "", false, false, builtins(), ChipUpdates, BuiltinUpdates},
		{"automated mail that asks something is in the Inbox", Msg{FromAddr: "noreply@shop.test", Automated: true, Wants: true}, "", false, false, builtins(), "", ""},
		{"a person's own automated rule takes it", Msg{FromAddr: "noreply@shop.test", Automated: true, Wants: true}, "", false, false, []Rule{{ID: "mine", Enabled: true, Match: RuleMatch{Automated: true}, Action: RuleAction{Chip: ChipUpdates}}}, ChipUpdates, "mine"},
		{"a family sender is in the Inbox", school, "", false, false, builtins(), "", ""},
		{"a stranger is in the Inbox", Msg{FromAddr: "someone@x.test"}, "", false, false, builtins(), "", ""},
		{"a rule turned off is skipped", robot, "", false, false, []Rule{{Enabled: false, Match: RuleMatch{Automated: true}, Action: RuleAction{Chip: ChipUpdates}}}, "", ""},
		{"a rule that says all stops the others", robot, "", false, false, append([]Rule{{ID: "keep", Enabled: true, Match: RuleMatch{From: []string{"noreply@shop.test"}}, Action: RuleAction{Chip: ChipAll}}}, builtins()...), "", "keep"},
		{"a folder rule sets no chip", robot, "", false, false, []Rule{{Enabled: true, Match: RuleMatch{Automated: true}, Action: RuleAction{Folder: "f1"}}}, "", ""},
		{"an empty rule matches nothing", Msg{FromAddr: "a@b.test"}, "", false, false, []Rule{{Enabled: true, Action: RuleAction{Chip: ChipUpdates}}}, "", ""},
	}
	for _, c := range cases {
		got, by := Chip(c.m, c.manual, c.hasManual, c.muted, c.rules)
		if got != c.want || by != c.by {
			t.Errorf("%s: %q (%q), want %q (%q)", c.name, got, by, c.want, c.by)
		}
	}
	if a, ok := moveTarget(robot, []Rule{{Enabled: true, Match: RuleMatch{Automated: true}, Action: RuleAction{Folder: "f1"}}}); !ok || a.Folder != "f1" {
		t.Error("a folder rule does not move")
	}
	// A Spam rule (Block sender) moves; a chip-only rule before it does not stop it, and a turned-off one is skipped.
	rules := []Rule{
		{Enabled: true, Match: RuleMatch{Automated: true}, Action: RuleAction{Chip: ChipUpdates}},
		{Enabled: false, Match: RuleMatch{Automated: true}, Action: RuleAction{Folder: "f1"}},
		{Enabled: true, Match: RuleMatch{Automated: true}, Action: RuleAction{To: "spam"}},
	}
	if a, ok := moveTarget(robot, rules); !ok || a.To != "spam" || a.Folder != "" {
		t.Errorf("a Spam rule: %+v %v", a, ok)
	}
	if _, ok := moveTarget(robot, rules[:2]); ok {
		t.Error("a chip rule moved mail")
	}
	if !IsFamily(true, nil) || !IsFamily(false, &SenderCard{}) || IsFamily(false, nil) {
		t.Error("IsFamily")
	}
}

func TestWantsReader(t *testing.T) {
	cases := []struct {
		from, subject, imip string
		want                bool
	}{
		{"noreply@shop.test", "Payment request from the football club", "", true},
		{"noreply@bank.test", "Betaalverzoek van Noor", "", true},
		{"noreply@energy.test", "Uw factuur staat klaar", "", true},
		{"noreply@energy.test", "Your bill is ready", "", true},
		{"billing@host.test", "November", "", true},
		{"noreply@library.test", "Two books are due next week", "", true},
		{"noreply@school.test", "Herinnering: vul het formulier in", "", true},
		{"noreply@account.test", "Your password was changed", "", true},
		{"noreply@account.test", "Your verification code", "", true},
		{"noreply@clinic.test", "Bevestiging van uw afspraak", "", true},
		{"noreply@sign.test", "Please sign the rental agreement", "", true},
		{"noreply@calendar.test", "Coffee", "REQUEST", true},
		{"noreply@calendar.test", "Coffee", "CANCEL", true},
		{"wil@people.test", "Accepted: Appointment", "REPLY", false},
		{"noreply@people.test", "Automatic reply: payment reminder", "", false},
		{"noreply@people.test", "Automatisch antwoord: factuur", "", false},
		{"noreply@parcels.test", "Your parcel has shipped", "", false},
		{"noreply@pool.test", "New opening hours from December", "", false},
		{"noreply@forum.test", "3 new replies in your topic", "", false},
		{"noreply@shop.test", "Reminder: 20% off everything", "", false},
		{"noreply@shop.test", "Laatste kans: de korting verloopt", "", false},
		{"newsletter@bank.test", "How payments work", "", false},
		{"nieuwsbrief@school.test", "Afspraken voor de herfst", "", false},
	}
	for _, c := range cases {
		if got := WantsReader(c.from, c.subject, c.imip); got != c.want {
			t.Errorf("WantsReader(%q, %q, %q) = %v", c.from, c.subject, c.imip, got)
		}
	}
}

func TestRuleMatchParts(t *testing.T) {
	m := Msg{FromAddr: "Jeugd@VVParkland.example", Subject: "Wedstrijd op zaterdág", ListID: "<nieuws.vv.example>", Automated: true}
	yes := []RuleMatch{
		{From: []string{"@vvparkland.example"}},
		{From: []string{"jeugd@vvparkland.example"}},
		{ListID: "NIEUWS.VV"},
		{Subject: "zaterdag"},
		{Automated: true},
		{From: []string{"@vvparkland.example"}, Subject: "wedstrijd", Automated: true},
	}
	for i, mt := range yes {
		if !(Rule{Match: mt}).matches(m) {
			t.Errorf("yes[%d] did not match", i)
		}
	}
	no := []RuleMatch{{From: []string{"@other.example"}}, {From: []string{"vvparkland.example"}}, {Subject: "training"}, {Family: true}, {From: []string{"@vvparkland.example"}, Subject: "training"}, {}}
	for i, mt := range no {
		if (Rule{Match: mt}).matches(m) {
			t.Errorf("no[%d] matched", i)
		}
	}
}

func TestIsAutomated(t *testing.T) {
	cases := []struct {
		h    map[string]string
		imip string
		from string
		want bool
	}{
		{map[string]string{"List-Id": "<x>"}, "", "a@b.test", true},
		{map[string]string{"List-Unsubscribe": "<mailto:x>"}, "", "a@b.test", true},
		{map[string]string{"Precedence": "Bulk"}, "", "a@b.test", true},
		{map[string]string{"Precedence": "first-class"}, "", "a@b.test", false},
		{map[string]string{"Auto-Submitted": "auto-replied"}, "", "a@b.test", true},
		{map[string]string{"Auto-Submitted": "no"}, "", "a@b.test", false},
		{nil, "REPLY", "a@b.test", true},
		{nil, "REQUEST", "a@b.test", false},
		{nil, "", "No-Reply@b.test", true},
		{nil, "", "factuur@b.test", true},
		{nil, "", "info@school.test", false},
	}
	for i, c := range cases {
		if got := IsAutomated(c.h, c.imip, c.from); got != c.want {
			t.Errorf("case %d: %v, want %v", i, got, c.want)
		}
	}
}

func TestAsksReader(t *testing.T) {
	yes := []string{"Can you pick up Nina on Friday?", "Kun je morgen komen?", "Hello.\nWould your family like to join us?", "Heb jij tijd? Laat het weten."}
	no := []string{"Great, see you then!", "Nothing to ask here.", "Is the weather nice?", "Great!\n\nOn Mon 9 Nov 2026 at 07:21, Jelle wrote:\n> Can you come?", "> Can you come?\nOk"}
	for _, s := range yes {
		if !AsksReader(s) {
			t.Errorf("%q should ask", s)
		}
	}
	for _, s := range no {
		if AsksReader(s) {
			t.Errorf("%q should not ask", s)
		}
	}
}

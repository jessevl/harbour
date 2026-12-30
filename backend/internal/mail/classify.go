// @file classify.go
// @description Whether a thread is under Updates or in the Inbox: pure functions over a message's facts and the rules (docs/api/mail.md, "Inbox and Updates"). The first that applies wins: a move by hand, muted, the rules in their order (the built-in "Automated and bulk mail" among them); otherwise the Inbox. Also the facts the rules read: whether mail is automated or from the family (the test of a stored "Family senders" rule), and the rule match itself.
// Used by: refresh.go (every thread refresh), worker.go (folder moves of new mail), rules.go, classify_vectors_test.go.
//
// No database, no clock, no network: the inputs are values, so a table test pins every case. There is no
// classification outside the rules: what puts a thread under Updates is a rule a person can see and change.
package mail

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"harbour/internal/extract"
)

// The chips. A thread is under Updates or in the Inbox (stored as ""); the Family chip is gone.
const (
	ChipUpdates = "updates"
	// ChipInbox is a listing's, a move's and a rule's way of saying "in the Inbox, not under Updates".
	ChipInbox = "inbox"
	// ChipAll lists every Inbox thread; a rule or a move that says it means the Inbox.
	ChipAll = "all"
	// ChipFamily is an older name that stored rules and moves may hold; it means the Inbox.
	ChipFamily = "family"
)

// chipInput is how a rule's or a move's chip is kept: "updates", or "all" for the Inbox (the older "all" and
// "family" included); ok is false for anything else.
func chipInput(chip string) (string, bool) {
	switch chip {
	case ChipUpdates:
		return ChipUpdates, true
	case ChipInbox, ChipAll, ChipFamily:
		return ChipAll, true
	}
	return "", false
}

// chipOut is a kept rule chip as the API shows it: "updates", "inbox", or "" for none.
func chipOut(chip string) string {
	switch chip {
	case "":
		return ""
	case ChipUpdates:
		return ChipUpdates
	}
	return ChipInbox
}

// The built-in rules (mail_rules.builtin). The Family one is not made for new
// households; a stored one that only keeps mail in the Inbox is neither listed nor run (rules.go, retired).
const (
	BuiltinUpdates = "updates"
	BuiltinFamily  = "family"
)

// SenderCard is what the Family book says about a sender.
type SenderCard struct {
	UID    string
	Org    bool   // KIND:org, a school or a club
	Member bool   // a member of a home (a group card)
	Folder string // the card's folder in the book ("School and friends", "Clubs")
	// Photo is the card's id when it holds its own picture (an inline PHOTO; a remote one is never fetched), else "".
	Photo string
	// KnowsVia lists the people the sender is known through (their own and their home's), usually children.
	KnowsVia []string
}

// Msg is the part of a message, and of its thread, that the rules read.
type Msg struct {
	FromAddr, FromName, Subject, ListID string
	// Automated is the built-in Updates rule's test (IsAutomated).
	Automated bool
	// Wants is automated mail that still asks something of the reader (WantsReader): the built-in Updates rule leaves it.
	Wants bool
	// Family is the built-in Family rule's test (IsFamily), read by a stored one with another action.
	Family bool
}

// RuleMatch holds the parts of a rule that must all hold (mail.md, Rules).
type RuleMatch struct {
	From      []string `json:"from"`
	ListID    string   `json:"listId"`
	Subject   string   `json:"subject"`
	Automated bool     `json:"automated"`
	Family    bool     `json:"family"`
}

// RuleAction is what a matching rule does: put the thread under Updates or keep it in the Inbox (chip "updates" or
// "all"; an older "family" is the Inbox too) and/or
// move the message to a folder, or to the account's Spam or Trash (To: "spam" or "trash", the folder of that role in
// whichever account the mail arrives in, so a rule for all of a person's accounts can file mail too; Block sender).
type RuleAction struct {
	Chip   string `json:"chip"`
	Folder string `json:"folder"`
	To     string `json:"to"`
}

// moves reports whether the action moves the message somewhere.
func (a RuleAction) moves() bool { return a.Folder != "" || a.To != "" }

// Rule is one rule of a person or of the Home mailbox.
type Rule struct {
	ID, Owner, Account, Builtin string
	Order                       int
	Match                       RuleMatch
	Action                      RuleAction
	Enabled                     bool
}

// IsAutomated says whether mail is automated or bulk (what the built-in Updates rule takes, but for WantsReader):
// List-Id, List-Unsubscribe, Precedence bulk, list or junk, Auto-Submitted other than "no", an iMIP REPLY, or a robot's local part. `info@` is
// not a robot.
func IsAutomated(headers map[string]string, imip, fromAddr string) bool {
	m := extract.Message{From: extract.Address{Address: fromAddr}, Headers: headers}
	if imip != "" {
		cal := "BEGIN:VCALENDAR\r\nMETHOD:" + imip + "\r\nEND:VCALENDAR\r\n"
		m.Calendar = &cal
	}
	return extract.Automated(m)
}

// IsFamily is the built-in Family rule's test: the sender is a household member, or the sender's address is on a card
// in the Family book.
func IsFamily(household bool, card *SenderCard) bool {
	return household || card != nil
}

// Chip returns the chip of a thread ("updates", or "" for the Inbox) and the id of the rule that set it ("" for a
// move by hand, muted or none). manual is the person's own move, when hasManual; m describes the newest message from someone else (or
// only the thread, when there is none).
func Chip(m Msg, manual string, hasManual, muted bool, rules []Rule) (chip, ruleID string) {
	if hasManual {
		return stored(manual), ""
	}
	if muted {
		return ChipUpdates, ""
	}
	for _, r := range rules {
		if r.Enabled && r.Action.Chip != "" && r.matches(m) {
			return stored(r.Action.Chip), r.ID
		}
	}
	return "", ""
}

// stored is how a chip is kept on a thread: "updates", or "" for the Inbox (whatever older word a rule or a move
// kept for it).
func stored(chip string) string {
	if chip == ChipUpdates {
		return ChipUpdates
	}
	return ""
}

// moveTarget returns the move of the first matching rule that moves mail (a folder, or Spam or Trash), and false
// when no rule moves the message.
func moveTarget(m Msg, rules []Rule) (RuleAction, bool) {
	for _, r := range rules {
		if r.Enabled && r.Action.moves() && r.matches(m) {
			return r.Action, true
		}
	}
	return RuleAction{}, false
}

// empty reports a match that names nothing, which would match everything.
func (mt RuleMatch) empty() bool {
	return len(mt.From) == 0 && mt.ListID == "" && mt.Subject == "" && !mt.Automated && !mt.Family
}

// matches reports whether every given part of the rule holds for the message. The built-in Updates rule also leaves
// mail that asks something of the reader (WantsReader) alone; a rule a person made with `automated` takes it like any other.
func (r Rule) matches(m Msg) bool {
	mt := r.Match
	if mt.empty() || (mt.Automated && !m.Automated) || (mt.Family && !m.Family) || (r.Builtin == BuiltinUpdates && m.Wants) {
		return false
	}
	if len(mt.From) > 0 {
		addr := strings.ToLower(m.FromAddr)
		ok := false
		for _, f := range mt.From {
			f = strings.ToLower(strings.TrimSpace(f))
			if f != "" && (f == addr || (strings.HasPrefix(f, "@") && strings.HasSuffix(addr, f))) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if mt.ListID != "" && !strings.Contains(strings.ToLower(m.ListID), strings.ToLower(mt.ListID)) {
		return false
	}
	if mt.Subject != "" && !strings.Contains(fold(m.Subject), fold(mt.Subject)) {
		return false
	}
	return true
}

// fold lower-cases, removes accents and apostrophes.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) || r == '\'' || r == '’' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// quoteHeaderRe finds the line a reply's quote starts with ("On … wrote:", "Op … schreef …:"); bodytext.go uses it.
var quoteHeaderRe = regexp.MustCompile(`(?i)^(on .{5,200} wrote:|op .{5,200} (schreef|heeft .{0,100} geschreven).*:|-{3,}\s*(original message|oorspronkelijk bericht)\s*-{3,})\s*$`)

// AsksReader says whether a message asks the reader something, answered by the extraction package.
func AsksReader(text string) bool { return extract.AsksReader(extract.Message{Text: text}) }

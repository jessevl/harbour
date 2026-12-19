// @file block.go
// @description Block sender (docs/api/mail.md, "Block sender"): one action that makes an ordinary rule sending a sender's mail to Spam ("Block koos@example.org": `from` the address, `to` spam, first in the list) and moves the thread it was chosen on to Spam at the provider. The rule is the block: the Rules page lists it, and deleting it unblocks.
// Used by: routes_index.go (POST /api/mail/threads/{id}/block).
//
// The rule belongs where "Always for this sender" puts one: the caller's list for their own accounts (all of them),
// the Home mailbox's for a Home mailbox thread. Blocking a sender who is blocked already reuses (and turns on) the
// rule there is, so a second press makes no second rule.
package mail

import (
	"context"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

// BlockResult is the answer of a block: the thread as it is now, and the rule that blocks the sender.
type BlockResult struct {
	Thread ThreadView `json:"thread"`
	Rule   ruleView   `json:"rule"`
}

// blockSender picks the address to block in a thread: `address` when it wrote one of the thread's incoming messages,
// else (address empty) the newest such sender. The account's own addresses are never blocked.
func (s *Service) blockSender(acc *core.Record, threadID, address string) (string, error) {
	msgs, roles, err := s.threadMsgs(threadID)
	if err != nil {
		return "", err
	}
	want := strings.ToLower(strings.TrimSpace(address))
	mine := s.accountAddresses(s.app, acc)
	for i := len(msgs) - 1; i >= 0; i-- {
		role, from := roles[msgs[i].GetString("folder")], strings.ToLower(msgs[i].GetString("fromAddr"))
		if role == mailsrc.RoleSent || role == mailsrc.RoleDrafts || from == "" || mine[from] {
			continue
		}
		if want == "" || want == from {
			return from, nil
		}
	}
	if want != "" {
		return "", &FieldError{"address", "That address did not write to you in this conversation."}
	}
	return "", &FieldError{"address", "This conversation has no sender to block."}
}

// existingBlock finds the rule of a list that blocks exactly this address already.
func (s *Service) existingBlock(owner, scope, address string) *core.Record {
	filter := "owner = {:o} && account = ''"
	if owner == "" {
		filter = "owner = '' && account = {:a}"
	}
	recs, err := s.app.FindRecordsByFilter("mail_rules", filter+" && builtin = ''", "order,created", 0, 0, dbx.Params{"o": owner, "a": scope})
	if err != nil {
		return nil
	}
	for _, r := range recs {
		rule := ruleFromRecord(r)
		m := rule.Match
		if rule.Action.To == "spam" && len(m.From) == 1 && strings.EqualFold(m.From[0], address) && m.ListID == "" && m.Subject == "" && !m.Automated && !m.Family {
			return r
		}
	}
	return nil
}

// BlockSender moves the thread to Spam at the provider, then makes (or turns on) the rule that sends the sender's
// later mail there too. A provider that refuses the move answers 502 and no rule is made.
func (s *Service) BlockSender(ctx context.Context, p *household.Person, threadID, address string) (BlockResult, error) {
	_, acc, err := s.loadThreadOfAccount(p, threadID)
	if err != nil {
		return BlockResult{}, err
	}
	sender, err := s.blockSender(acc, threadID, address)
	if err != nil {
		return BlockResult{}, err
	}
	if junk, _ := s.roleFolder(acc.Id, mailsrc.RoleJunk); junk == nil {
		return BlockResult{}, &FieldError{"thread", "This account has no Spam folder, so there is nowhere to send this sender's mail."}
	}
	thread, err := s.MoveThread(ctx, p, threadID, "", "spam")
	if err != nil {
		return BlockResult{}, err
	}
	owner, scope := p.ID, ""
	in := ruleInput{Name: ptr("Block " + sender), Match: &RuleMatch{From: []string{sender}}, Action: &RuleAction{To: "spam"}}
	if isHome(acc) {
		owner, scope = "", acc.Id
		in.Account = &acc.Id
	}
	id := ""
	if rec := s.existingBlock(owner, scope, sender); rec != nil {
		id, in = rec.Id, ruleInput{Enabled: ptr(true)}
	}
	rule, err := s.SaveRule(ctx, p, id, in)
	if err != nil {
		return BlockResult{}, fmt.Errorf("make the rule that blocks %s: %w", sender, err)
	}
	return BlockResult{Thread: thread, Rule: rule}, nil
}

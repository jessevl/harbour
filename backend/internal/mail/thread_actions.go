// @file thread_actions.go
// @description The actions on a whole thread (docs/api/mail.md, "Thread actions"): moving a thread to a folder, the Inbox, Spam or Trash at the provider; putting it under a chip by hand, with "Always for this sender" making an ordinary rule; and its star and read state, written to the provider.
// Used by: routes_index.go (the thread and message actions).
//
// Moves and flags go to the provider first through the message actions of actions.go; the chip lives in Harbour only.
package mail

import (
	"context"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

// moveRoles maps the `to` of a thread move to the folder role it names.
var moveRoles = map[string]string{"inbox": mailsrc.RoleInbox, "spam": mailsrc.RoleJunk, "trash": mailsrc.RoleTrash}

// threadMsgs returns a thread's messages (drafts left out), oldest first, with the role of each one's folder.
func (s *Service) threadMsgs(threadID string) ([]*core.Record, map[string]string, error) {
	recs, err := s.app.FindRecordsByFilter("mail_messages", "thread = {:t} && draft = FALSE", "date,created", 0, 0, dbx.Params{"t": threadID})
	if err != nil {
		return nil, nil, fmt.Errorf("list messages of thread %s: %w", threadID, err)
	}
	roles := map[string]string{}
	for _, m := range recs {
		fid := m.GetString("folder")
		if _, ok := roles[fid]; !ok {
			if fr, err := s.app.FindRecordById("mail_folders", fid); err == nil {
				roles[fid] = fr.GetString("role")
			}
		}
	}
	return recs, roles, nil
}

// movable picks the messages a move of a whole thread takes to the folder dest: those not in Sent or Drafts (a reply
// of the person's own stays in Sent when the conversation is archived or put in Trash) and not there already. A
// thread of nothing but Sent messages (its row is in the Sent box) moves them instead, since nothing else could, and
// a move that did nothing must never be reported as done.
func movable(msgs []*core.Record, roles map[string]string, dest string) []*core.Record {
	var moving, sent []*core.Record
	others := false
	for _, m := range msgs {
		role := roles[m.GetString("folder")]
		if role == mailsrc.RoleSent {
			if m.GetString("folder") != dest {
				sent = append(sent, m)
			}
			continue
		}
		others = others || role != mailsrc.RoleDrafts
		if role != mailsrc.RoleDrafts && m.GetString("folder") != dest {
			moving = append(moving, m)
		}
	}
	if !others {
		return sent
	}
	return moving
}

// MoveThread moves every message of a thread that is not in Sent or Drafts to a folder of its account (folderID), or
// to its Inbox, Spam or Trash (to); a thread of Sent messages only moves those. A thread moved out of the Inbox leaves it.
func (s *Service) MoveThread(ctx context.Context, p *household.Person, threadID, folderID, to string) (ThreadView, error) {
	t, acc, err := s.loadThreadOfAccount(p, threadID)
	if err != nil {
		return ThreadView{}, err
	}
	var dest *core.Record
	switch {
	case folderID != "":
		dest, err = s.app.FindRecordById("mail_folders", folderID)
		if err != nil || dest.GetString("account") != acc.Id {
			return ThreadView{}, router.NewNotFoundError("That folder does not exist.", nil)
		}
	case moveRoles[to] != "":
		if dest, _ = s.roleFolder(acc.Id, moveRoles[to]); dest == nil {
			return ThreadView{}, router.NewNotFoundError("This account has no such folder.", nil)
		}
	default:
		return ThreadView{}, &FieldError{"folder", "Choose a folder, or inbox, spam or trash."}
	}
	msgs, roles, err := s.threadMsgs(t.Id)
	if err != nil {
		return ThreadView{}, err
	}
	moving := movable(msgs, roles, dest.Id)
	if len(moving) > 0 {
		if err := s.moveMessagesTo(ctx, acc, moving, dest); err != nil {
			return ThreadView{}, err
		}
	}
	if t, err := s.app.FindRecordById("mail_threads", threadID); err == nil {
		return s.threadViewFor(p, t)
	}
	return ThreadView{ID: threadID}, nil
}

// MoveChip puts a thread under Updates or in the Inbox by hand ("inbox"; the older "all" and "family" say the same);
// it holds until a newer message arrives. With
// always, a rule for the newest sender other than the account itself is made too, first in the caller's rules (the
// Home mailbox's for a Home mailbox thread), so it wins over the built-in ones.
func (s *Service) MoveChip(ctx context.Context, p *household.Person, threadID, chip string, always bool) (ThreadView, error) {
	chip, ok := chipInput(chip)
	if !ok {
		return ThreadView{}, &FieldError{"chip", "Use inbox or updates."}
	}
	t, acc, err := s.loadThreadOfAccount(p, threadID)
	if err != nil {
		return ThreadView{}, err
	}
	sender := ""
	if always {
		msgs, roles, err := s.threadMsgs(t.Id)
		if err != nil {
			return ThreadView{}, err
		}
		mine := s.accountAddresses(s.app, acc)
		for i := len(msgs) - 1; i >= 0 && sender == ""; i-- {
			role, from := roles[msgs[i].GetString("folder")], strings.ToLower(msgs[i].GetString("fromAddr"))
			if role != mailsrc.RoleSent && role != mailsrc.RoleDrafts && from != "" && !mine[from] {
				sender = from
			}
		}
		if sender == "" {
			return ThreadView{}, &FieldError{"always", "This conversation has no sender to remember."}
		}
	}
	t.Set("chip", stored(chip))
	t.Set("manualChip", true)
	if err := s.app.Save(t); err != nil {
		return ThreadView{}, fmt.Errorf("move thread %s to a chip: %w", threadID, err)
	}
	if always {
		in := ruleInput{Name: ptr("From " + sender), Match: &RuleMatch{From: []string{sender}}, Action: &RuleAction{Chip: chip}}
		if isHome(acc) {
			in.Account = &acc.Id
		}
		if _, err := s.SaveRule(ctx, p, "", in); err != nil {
			return ThreadView{}, err
		}
	}
	return s.afterThreadChange(ctx, p, acc, threadID)
}

// SetThreadFlags stars a thread (its newest message) or takes the star off (every message), and marks it read (every
// message) or unread (its newest message from someone else), at the provider first.
func (s *Service) SetThreadFlags(ctx context.Context, p *household.Person, threadID string, seen, flagged *bool) (ThreadView, error) {
	if seen == nil && flagged == nil {
		return ThreadView{}, &FieldError{"seen", "Say seen or flagged."}
	}
	t, acc, err := s.loadThreadOfAccount(p, threadID)
	if err != nil {
		return ThreadView{}, err
	}
	msgs, roles, err := s.threadMsgs(t.Id)
	if err != nil {
		return ThreadView{}, err
	}
	if len(msgs) == 0 {
		return ThreadView{}, &FieldError{"thread", "This conversation has no messages."}
	}
	flagIDs, seenIDs := s.flagTargets(acc, msgs, roles, seen, flagged)
	if len(flagIDs) > 0 {
		if err := s.SetFlags(ctx, p, flagIDs, nil, flagged); err != nil {
			return ThreadView{}, err
		}
	}
	if len(seenIDs) > 0 {
		if err := s.SetFlags(ctx, p, seenIDs, seen, nil); err != nil {
			return ThreadView{}, err
		}
	}
	if t, err = s.app.FindRecordById("mail_threads", threadID); err != nil {
		return ThreadView{ID: threadID}, nil //nolint:nilerr // the thread went with its messages meanwhile
	}
	return s.threadViewFor(p, t)
}

// flagTargets picks the messages of a thread (oldest first, with the role of each one's folder) that a star or a read
// change touches: a star goes on the newest message and comes off every starred one; read marks every unread message,
// and unread marks the newest message from someone else.
func (s *Service) flagTargets(acc *core.Record, msgs []*core.Record, roles map[string]string, seen, flagged *bool) (flagIDs, seenIDs []string) {
	newest := msgs[len(msgs)-1]
	if flagged != nil {
		for _, m := range msgs {
			if !*flagged && m.GetBool("flagged") {
				flagIDs = append(flagIDs, m.Id)
			}
		}
		if *flagged && !newest.GetBool("flagged") {
			flagIDs = []string{newest.Id}
		}
	}
	if seen != nil {
		if *seen {
			for _, m := range msgs {
				if !m.GetBool("seen") {
					seenIDs = append(seenIDs, m.Id)
				}
			}
		} else {
			mine, pick := s.accountAddresses(s.app, acc), newest
			for i := len(msgs) - 1; i >= 0; i-- {
				role := roles[msgs[i].GetString("folder")]
				if role != mailsrc.RoleSent && !mine[strings.ToLower(msgs[i].GetString("fromAddr"))] {
					pick = msgs[i]
					break
				}
			}
			if pick.GetBool("seen") {
				seenIDs = []string{pick.Id}
			}
		}
	}
	return flagIDs, seenIDs
}

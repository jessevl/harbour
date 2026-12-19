// @file move_home.go
// @description "Move to Home mailbox" (docs/api/mail.md): a thread of a personal account moves for real into the household's Home mailbox. Every message of the thread that sits in the Inbox, Archive or a folder of the person's own is fetched from the source account, appended to the Home mailbox's Inbox with its flags (its Date header keeps the original date), and only then are the originals moved to the source account's Trash. Messages in Sent, Drafts, Trash and Spam stay where they are, and so do later replies: there is no follow rule. Both accounts' locks are held, taken in the order of their ids so two moves in opposite directions cannot deadlock. A message is copied once per Message-ID (the Home index and a short ledger of recent copies are asked first), so a retry after a partial failure makes no duplicates; if a copy fails, the copies of this call are removed again and nothing goes to Trash. Undo (HomeUndo) puts the originals back and removes the copies; it is kept in memory for a short while, as a sync of either account may make its ids stale.
// Used by: routes_home.go (the routes), thread_bulk.go (the `home` action).
package mail

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

// homeUndoTTL is how long a move can be undone.
const homeUndoTTL = 15 * time.Minute

// HomeMove is the answer of a move: how many messages went, and the token that undoes it.
type HomeMove struct {
	Thread  string `json:"thread"`
	Moved   int    `json:"moved"`
	Already int    `json:"already"` // messages the Home mailbox held already (from an earlier, interrupted move)
	Undo    string `json:"undo"`
}

// homeEntry is one message of a move, as the journal remembers it.
type homeEntry struct {
	key        string // the ledger key
	messageID  string // the Message-ID header ("" for none)
	copyID     string // the copy's id in the Home Inbox; "" when the provider did not say
	copied     bool   // the copy is Harbour's (an earlier copy by Message-ID in the Home index is not, and Undo leaves it)
	origFolder string // the original's folder row
	trashID    string // the original's id in Trash; "" when the provider did not say
}

type homeJournal struct {
	person, thread, source, home string
	entries                      []homeEntry
	at                           time.Time
}

// homeMoves holds the undo journals and the ledger of copies; the zero value is ready.
type homeMoves struct {
	mu      sync.Mutex
	journal map[string]*homeJournal
	ledger  map[string]ledgerCopy // home account + Message-ID -> the copy
}

type ledgerCopy struct {
	id string
	at time.Time
}

func (h *homeMoves) prune(now time.Time) {
	for k, j := range h.journal {
		if now.Sub(j.at) > homeUndoTTL {
			delete(h.journal, k)
		}
	}
	for k, c := range h.ledger {
		if now.Sub(c.at) > time.Hour {
			delete(h.ledger, k)
		}
	}
}

func (h *homeMoves) copyOf(key string) (ledgerCopy, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.ledger[key]
	return c, ok
}

func (h *homeMoves) setCopy(key string, c ledgerCopy) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ledger == nil {
		h.ledger = map[string]ledgerCopy{}
	}
	h.prune(c.at)
	h.ledger[key] = c
}

func (h *homeMoves) dropCopy(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.ledger, key)
}

// movesHome lists the folder roles whose messages go to the Home mailbox: everything but Sent, Drafts, Trash and Spam.
func movesHome(role string) bool {
	return !slices.Contains([]string{mailsrc.RoleSent, mailsrc.RoleDrafts, mailsrc.RoleTrash, mailsrc.RoleJunk}, role)
}

// homeAccount returns the household's Home mailbox, or nil.
func (s *Service) homeAccount() (*core.Record, error) {
	var recs []*core.Record
	err := s.app.RecordQuery("mail_accounts").AndWhere(dbx.NewExp("owner = ''")).OrderBy("created ASC").Limit(1).All(&recs)
	if err != nil {
		return nil, fmt.Errorf("find the Home mailbox: %w", err)
	}
	if len(recs) == 0 {
		return nil, nil
	}
	return recs[0], nil
}

// lockBoth locks two accounts in the order of their ids and returns the unlock.
func (s *Service) lockBoth(a, b string) func() {
	if a > b {
		a, b = b, a
	}
	u1 := s.lockAccount(a)
	u2 := s.lockAccount(b)
	return func() { u2(); u1() }
}

// homeKey is what a message is known by in the ledger: its Message-ID, else where it came from.
func homeKey(home string, m *core.Record) string {
	if id := m.GetString("messageId"); id != "" {
		return home + "\x00" + id
	}
	return home + "\x00src:" + m.Id
}

// heldAtHome says whether the Home mailbox's index holds a message with this Message-ID outside Trash.
func (s *Service) heldAtHome(home, messageID string) (bool, error) {
	if messageID == "" {
		return false, nil
	}
	n := 0
	err := s.app.DB().NewQuery(`SELECT COUNT(*) FROM mail_messages m JOIN mail_folders f ON f.id = m.folder
		WHERE m.account = {:a} AND m.messageId = {:m} AND COALESCE(f.role, '') != 'trash'`).Bind(dbx.Params{"a": home, "m": messageID}).Row(&n)
	if err != nil {
		return false, fmt.Errorf("look for %s in the Home mailbox: %w", messageID, err)
	}
	return n > 0, nil
}

// MoveToHome moves a thread of one of p's own accounts into the Home mailbox (see the file header).
func (s *Service) MoveToHome(ctx context.Context, p *household.Person, threadID string) (HomeMove, error) {
	t, acc, err := s.loadThreadOfAccount(p, threadID)
	if err != nil {
		return HomeMove{}, err
	}
	if isHome(acc) {
		return HomeMove{}, conflict("This conversation is in the Home mailbox already.")
	}
	home, err := s.homeAccount()
	if err != nil {
		return HomeMove{}, err
	}
	if home == nil {
		return HomeMove{}, conflict("There is no Home mailbox yet. Add one in Settings, Mail accounts.")
	}
	defer s.lockBoth(acc.Id, home.Id)()
	// Read again under the locks: a sync or a move that ran while this waited may have changed the rows.
	msgs, roles, err := s.threadMsgs(t.Id)
	if err != nil {
		return HomeMove{}, err
	}
	msgs = slices.DeleteFunc(msgs, func(m *core.Record) bool { return !movesHome(roles[m.GetString("folder")]) })
	if len(msgs) == 0 {
		return HomeMove{}, conflict("Nothing in this conversation can be moved: its mail is in Sent, Drafts, Trash or Spam.")
	}
	homeInbox, _ := s.roleFolder(home.Id, mailsrc.RoleInbox)
	if homeInbox == nil {
		return HomeMove{}, conflict("The Home mailbox has no Inbox yet. Wait for its first sync.")
	}
	trash, _ := s.roleFolder(acc.Id, mailsrc.RoleTrash)
	if trash == nil {
		return HomeMove{}, conflict("Your mailbox has no Trash folder, so the originals could not go there.")
	}

	j := &homeJournal{person: p.ID, thread: t.Id, source: acc.Id, home: home.Id, at: s.now()}
	res := HomeMove{Thread: t.Id}
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		return s.withSource(ctx, home, func(hsrc mailsrc.Source) error {
			entries, already, err := s.copyToHome(ctx, src, hsrc, home, homeInbox, msgs)
			if err != nil {
				return err
			}
			res.Already = already
			// Every copy is there: now the originals go to Trash, folder by folder.
			byFrom := map[string][]*core.Record{}
			for _, m := range msgs {
				byFrom[m.GetString("folder")] = append(byFrom[m.GetString("folder")], m)
			}
			for fid, group := range byFrom {
				from, ferr := s.app.FindRecordById("mail_folders", fid)
				if ferr != nil {
					return ferr
				}
				if _, err := s.moveRows(ctx, src, acc, from, trash, group); err != nil {
					return fmt.Errorf("the copies are in the Home mailbox but the originals did not go to Trash: %w", err)
				}
			}
			for i, m := range msgs {
				entries[i].origFolder = origFolderOf(byFrom, m)
				if m.GetString("folder") == trash.Id {
					entries[i].trashID = m.GetString("providerId")
				}
			}
			j.entries = entries
			return nil
		})
	})
	if err != nil {
		return HomeMove{}, wrapProvider(err)
	}
	res.Moved = len(msgs)
	res.Undo = security.RandomString(24)
	s.homeMoves.mu.Lock()
	if s.homeMoves.journal == nil {
		s.homeMoves.journal = map[string]*homeJournal{}
	}
	s.homeMoves.prune(j.at)
	s.homeMoves.journal[res.Undo] = j
	s.homeMoves.mu.Unlock()

	if _, err := s.settle(ctx, acc, t.Id); err != nil {
		return res, err
	}
	s.SyncNow(home.Id)
	return res, nil
}

// origFolderOf finds the folder a message was in before the move (byFrom is keyed by it).
func origFolderOf(byFrom map[string][]*core.Record, m *core.Record) string {
	for fid, group := range byFrom {
		if slices.Contains(group, m) {
			return fid
		}
	}
	return ""
}

// copyToHome appends each message that the Home mailbox does not hold to its Inbox, in the thread's order, and returns
// one journal entry per message (the origFolder and trashID are filled in once the originals moved). When a copy
// fails, the copies made by this call are removed again and the error says so; nothing else has changed by then.
func (s *Service) copyToHome(ctx context.Context, src, hsrc mailsrc.Source, home, homeInbox *core.Record, msgs []*core.Record) ([]homeEntry, int, error) {
	entries := make([]homeEntry, len(msgs))
	var made []string // keys of the copies this call made
	var madeIDs []string
	already := 0
	for i, m := range msgs {
		key := homeKey(home.Id, m)
		entries[i] = homeEntry{key: key, messageID: m.GetString("messageId")}
		if c, ok := s.homeMoves.copyOf(key); ok {
			entries[i].copyID, entries[i].copied = c.id, true
			already++
			continue
		}
		held, err := s.heldAtHome(home.Id, m.GetString("messageId"))
		if err != nil {
			s.undoCopies(ctx, hsrc, homeInbox, made, madeIDs)
			return nil, 0, err
		}
		if held {
			already++
			continue
		}
		copyID, err := s.copyOne(ctx, src, hsrc, homeInbox, m)
		if err != nil {
			s.undoCopies(ctx, hsrc, homeInbox, made, madeIDs)
			return nil, 0, providerErr(fmt.Errorf("message %d of %d could not be copied to the Home mailbox, so nothing was moved: %w", i+1, len(msgs), err))
		}
		entries[i].copyID, entries[i].copied = copyID, true
		s.homeMoves.setCopy(key, ledgerCopy{id: copyID, at: s.now()})
		made = append(made, key)
		if copyID != "" {
			madeIDs = append(madeIDs, copyID)
		}
	}
	return entries, already, nil
}

// copyOne fetches a message from its folder and appends it to the Home Inbox with its flags.
func (s *Service) copyOne(ctx context.Context, src, hsrc mailsrc.Source, homeInbox, m *core.Record) (string, error) {
	fr, err := s.app.FindRecordById("mail_folders", m.GetString("folder"))
	if err != nil {
		return "", fmt.Errorf("find the folder of message %s: %w", m.Id, err)
	}
	raw, err := src.Fetch(ctx, folderOf(fr), m.GetString("providerId"))
	if err != nil {
		return "", fmt.Errorf("fetch: %w", err)
	}
	copyID, err := hsrc.Append(ctx, folderOf(homeInbox), raw, mailsrc.Flags{Seen: m.GetBool("seen"), Flagged: m.GetBool("flagged")})
	if err != nil {
		return "", fmt.Errorf("append: %w", err)
	}
	return copyID, nil
}

// undoCopies removes the copies a failed call made (best effort: a copy that stays is in the ledger, so a retry skips it).
func (s *Service) undoCopies(ctx context.Context, hsrc mailsrc.Source, homeInbox *core.Record, keys, ids []string) {
	if len(ids) > 0 {
		if err := hsrc.Delete(ctx, folderOf(homeInbox), ids); err != nil {
			s.app.Logger().Warn("mail: could not remove the copies of an interrupted move", "error", err)
			return
		}
	}
	for _, k := range keys {
		s.homeMoves.dropCopy(k)
	}
}

// HomeUndo reverses a move: the originals come back from Trash to the folders they were in and the copies leave the
// Home mailbox. The originals come back first, so a failure in between loses nothing.
func (s *Service) HomeUndo(ctx context.Context, p *household.Person, threadID, token string) (HomeMove, error) {
	t, acc, err := s.loadThreadOfAccount(p, threadID)
	if err != nil {
		return HomeMove{}, err
	}
	s.homeMoves.mu.Lock()
	s.homeMoves.prune(s.now())
	j := s.homeMoves.journal[token]
	s.homeMoves.mu.Unlock()
	if j == nil || j.person != p.ID || j.thread != t.Id || j.source != acc.Id {
		return HomeMove{}, router.NewNotFoundError("There is nothing to undo any more.", nil)
	}
	home, err := s.app.FindRecordById("mail_accounts", j.home)
	if err != nil {
		return HomeMove{}, router.NewNotFoundError("There is nothing to undo any more.", nil)
	}
	defer s.lockBoth(acc.Id, home.Id)()
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		return s.withSource(ctx, home, func(hsrc mailsrc.Source) error {
			if err := s.restoreOriginals(ctx, src, acc, j); err != nil {
				return err
			}
			return s.removeCopies(ctx, hsrc, home, j)
		})
	})
	if err != nil {
		return HomeMove{}, wrapProvider(err)
	}
	s.homeMoves.mu.Lock()
	delete(s.homeMoves.journal, token)
	s.homeMoves.mu.Unlock()
	s.SyncNow(acc.Id)
	s.SyncNow(home.Id)
	if _, err := s.settle(ctx, acc, t.Id); err != nil {
		return HomeMove{}, err
	}
	return HomeMove{Thread: t.Id, Moved: len(j.entries)}, nil
}

// restoreOriginals moves the originals from Trash back to the folders they were in (the Inbox when that folder is gone).
func (s *Service) restoreOriginals(ctx context.Context, src mailsrc.Source, acc *core.Record, j *homeJournal) error {
	trash, _ := s.roleFolder(acc.Id, mailsrc.RoleTrash)
	inbox, _ := s.roleFolder(acc.Id, mailsrc.RoleInbox)
	if trash == nil {
		return providerErr(errors.New("the account has no Trash folder"))
	}
	type rowMove struct {
		to   *core.Record
		rows []*core.Record
	}
	rowMoves := map[string]*rowMove{}
	blind := map[string][]string{} // original folder -> ids in Trash that the index does not hold
	for _, e := range j.entries {
		to, _ := s.app.FindRecordById("mail_folders", e.origFolder)
		if to == nil {
			to = inbox
		}
		if to == nil {
			return providerErr(errors.New("the account has no folder to put the message back in"))
		}
		var row *core.Record
		if e.messageID != "" {
			row, _ = s.app.FindFirstRecordByFilter("mail_messages", "account = {:a} && folder = {:f} && messageId = {:m}",
				dbx.Params{"a": acc.Id, "f": trash.Id, "m": e.messageID})
		}
		switch {
		case row != nil:
			rm := rowMoves[to.Id]
			if rm == nil {
				rm = &rowMove{to: to}
				rowMoves[to.Id] = rm
			}
			rm.rows = append(rm.rows, row)
		case e.trashID != "":
			blind[to.Id] = append(blind[to.Id], e.trashID)
		}
	}
	for _, rm := range rowMoves {
		if _, err := s.moveRows(ctx, src, acc, trash, rm.to, rm.rows); err != nil {
			return err
		}
	}
	for fid, ids := range blind {
		to, err := s.app.FindRecordById("mail_folders", fid)
		if err != nil {
			continue
		}
		if _, err := src.Move(ctx, folderOf(trash), ids, folderOf(to)); err != nil {
			return providerErr(err)
		}
	}
	return nil
}

// removeCopies deletes the copies Harbour made, wherever they are now in the Home mailbox.
func (s *Service) removeCopies(ctx context.Context, hsrc mailsrc.Source, home *core.Record, j *homeJournal) error {
	inbox, _ := s.roleFolder(home.Id, mailsrc.RoleInbox)
	byFolder := map[string][]string{}
	var rowIDs []string
	for _, e := range j.entries {
		if !e.copied {
			continue
		}
		if e.messageID != "" {
			if row, _ := s.app.FindFirstRecordByFilter("mail_messages", "account = {:a} && messageId = {:m}", dbx.Params{"a": home.Id, "m": e.messageID}); row != nil {
				byFolder[row.GetString("folder")] = append(byFolder[row.GetString("folder")], row.GetString("providerId"))
				rowIDs = append(rowIDs, row.Id)
				continue
			}
		}
		if e.copyID != "" && inbox != nil {
			byFolder[inbox.Id] = append(byFolder[inbox.Id], e.copyID)
		}
	}
	for fid, ids := range byFolder {
		fr, err := s.app.FindRecordById("mail_folders", fid)
		if err != nil {
			continue
		}
		if err := hsrc.Delete(ctx, folderOf(fr), ids); err != nil {
			return providerErr(fmt.Errorf("the originals are back, but the copies in the Home mailbox could not be removed: %w", err))
		}
	}
	for _, e := range j.entries {
		s.homeMoves.dropCopy(e.key)
	}
	if len(rowIDs) > 0 {
		cenv, err := s.loadClassifyEnv(s.app, home)
		if err != nil {
			return err
		}
		res, err := s.removeMessages(ctx, rowIDs, cenv)
		if err != nil {
			return err
		}
		s.notify(home.Id, res.threads, res.removed)
	}
	return nil
}

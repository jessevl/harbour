// @file actions.go
// @description Thread and message actions (docs/api/mail.md, "Thread actions"): Archive and its Undo (move to Archive and back), mute, and the message actions: flags, move and trash. The thread moves, the chip by hand and the thread's star and read state are in thread_actions.go. Every action that changes the mailbox is applied at the provider first; the index follows the provider's answer, and a refusal is a 502 that changes nothing here.
// Used by: routes_index.go (the thread and message actions).
//
// Mute and the chip live only in Harbour (`mail_threads`); everything else lives at the provider and is
// written there before the row changes.
package mail

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

// ProviderError is a refusal or failure at the provider: the API answers 502 with Detail and changes nothing.
type ProviderError struct{ Detail string }

func (e *ProviderError) Error() string { return "provider: " + e.Detail }

func providerErr(err error) error {
	return &ProviderError{Detail: err.Error()}
}

// canReadThread reports whether p may read a thread: the account's people (every adult for the Home mailbox).
func (s *Service) canReadThread(p *household.Person, t *core.Record) bool {
	if p.Role != household.RoleAdult {
		return false
	}
	acc, err := s.app.FindRecordById("mail_accounts", t.GetString("account"))
	return err == nil && canUse(p, acc)
}

// loadThread returns a thread p may read, else a 404.
func (s *Service) loadThread(p *household.Person, id string) (*core.Record, error) {
	t, err := s.app.FindRecordById("mail_threads", id)
	if err != nil || !s.canReadThread(p, t) {
		return nil, router.NewNotFoundError("That conversation does not exist.", nil)
	}
	return t, nil
}

// loadThreadOfAccount returns a thread whose account p uses else a 404.
func (s *Service) loadThreadOfAccount(p *household.Person, id string) (*core.Record, *core.Record, error) {
	t, err := s.app.FindRecordById("mail_threads", id)
	if err != nil {
		return nil, nil, router.NewNotFoundError("That conversation does not exist.", nil)
	}
	acc, err := s.app.FindRecordById("mail_accounts", t.GetString("account"))
	if err != nil || !canUse(p, acc) {
		if s.canReadThread(p, t) {
			return nil, nil, router.NewApiError(http.StatusForbidden, "Only the people of this mail account can do that.", nil)
		}
		return nil, nil, router.NewNotFoundError("That conversation does not exist.", nil)
	}
	return t, acc, nil
}

func (s *Service) threadViewFor(p *household.Person, t *core.Record) (ThreadView, error) {
	v, err := s.newViewer(p)
	if err != nil {
		return ThreadView{}, err
	}
	return s.threadView(v, t)
}

// settle refreshes the thread and announces it.
func (s *Service) settle(ctx context.Context, acc *core.Record, threadID string) (*core.Record, error) {
	cenv, err := s.loadClassifyEnv(s.app, acc)
	if err != nil {
		return nil, err
	}
	var gone bool
	err = s.app.RunInTransaction(func(tx core.App) error {
		var e error
		gone, e = s.refreshThread(ctx, tx, threadID, cenv)
		return e
	})
	if err != nil {
		return nil, err
	}
	if gone {
		s.notify(acc.Id, nil, []string{threadID})
		return nil, nil
	}
	s.notify(acc.Id, []string{threadID}, nil)
	return s.app.FindRecordById("mail_threads", threadID)
}

// roleFolder finds the account's folder with a role.
func (s *Service) roleFolder(accountID, role string) (*core.Record, error) {
	rec, err := s.app.FindFirstRecordByFilter("mail_folders", "account = {:a} && role = {:r}", dbx.Params{"a": accountID, "r": role})
	if err != nil {
		return nil, nil //nolint:nilerr // no such folder is a normal answer
	}
	return rec, nil
}

// archiveFolder returns the account's Archive, creating "Archive" at the provider when it has none.
func (s *Service) archiveFolder(ctx context.Context, acc *core.Record, src mailsrc.Source) (*core.Record, error) {
	if f, _ := s.roleFolder(acc.Id, mailsrc.RoleArchive); f != nil {
		return f, nil
	}
	fs, err := src.Folders(ctx)
	if err != nil {
		return nil, providerErr(err)
	}
	if !slices.ContainsFunc(fs, func(f mailsrc.Folder) bool { return f.Role == mailsrc.RoleArchive || f.Path == "Archive" }) {
		if _, err := src.CreateFolder(ctx, "Archive", ""); err != nil {
			return nil, providerErr(err)
		}
		if fs, err = src.Folders(ctx); err != nil {
			return nil, providerErr(err)
		}
	}
	for i := range fs {
		if fs[i].Path == "Archive" && fs[i].Role == "" {
			fs[i].Role = mailsrc.RoleArchive
		}
	}
	if err := upsertFolders(s.app, acc.Id, fs); err != nil {
		return nil, err
	}
	f, _ := s.roleFolder(acc.Id, mailsrc.RoleArchive)
	if f == nil {
		return nil, providerErr(errors.New("the provider did not create an Archive folder"))
	}
	return f, nil
}

// moveRows moves messages (rows of one folder) at the provider and then updates the index: a row whose new id the
// provider reported follows the message; one without is dropped and the next sync indexes it again.
func (s *Service) moveRows(ctx context.Context, src mailsrc.Source, acc *core.Record, from, to *core.Record, msgs []*core.Record) ([]string, error) {
	if len(msgs) == 0 {
		return nil, nil
	}
	ids := make([]string, len(msgs))
	for i, m := range msgs {
		ids[i] = m.GetString("providerId")
	}
	newIDs, err := src.Move(ctx, folderOf(from), ids, folderOf(to))
	if err != nil {
		return nil, providerErr(err)
	}
	var dropped []string
	err = s.app.RunInTransaction(func(tx core.App) error {
		for _, m := range msgs {
			newID, ok := newIDs[m.GetString("providerId")]
			if !ok || newID == "" {
				dropped = append(dropped, m.Id)
				continue
			}
			m.Set("folder", to.Id)
			m.Set("providerId", newID)
			if err := tx.Save(m); err != nil {
				return fmt.Errorf("move message row %s: %w", m.Id, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(dropped) > 0 {
		s.cache.Delete(dropped...)
		for _, id := range dropped {
			if rec, err := s.app.FindRecordById("mail_messages", id); err == nil {
				_ = s.app.Delete(rec)
			}
		}
		s.SyncNow(acc.Id)
	}
	return dropped, nil
}

// messagesIn returns a thread's messages whose folder has one of the roles.
func (s *Service) messagesIn(threadID string, roles ...string) (map[string][]*core.Record, error) {
	recs, err := s.app.FindRecordsByFilter("mail_messages", "thread = {:t}", "date", 0, 0, dbx.Params{"t": threadID})
	if err != nil {
		return nil, fmt.Errorf("list messages of thread %s: %w", threadID, err)
	}
	out := map[string][]*core.Record{}
	folderRole := map[string]string{}
	for _, m := range recs {
		fid := m.GetString("folder")
		role, ok := folderRole[fid]
		if !ok {
			if fr, err := s.app.FindRecordById("mail_folders", fid); err == nil {
				role = fr.GetString("role")
			}
			folderRole[fid] = role
		}
		if slices.Contains(roles, role) {
			out[fid] = append(out[fid], m)
		}
	}
	return out, nil
}

// SetArchived moves the thread's Inbox messages to Archive (archived true) or its Archive messages back to the Inbox.
func (s *Service) SetArchived(ctx context.Context, p *household.Person, threadID string, archived bool) (ThreadView, error) {
	t, acc, err := s.loadThreadOfAccount(p, threadID)
	if err != nil {
		return ThreadView{}, err
	}
	defer s.lockAccount(acc.Id)()
	fromRole, toRole := mailsrc.RoleInbox, mailsrc.RoleArchive
	if !archived {
		fromRole, toRole = mailsrc.RoleArchive, mailsrc.RoleInbox
	}
	groups, err := s.messagesIn(t.Id, fromRole)
	if err != nil {
		return ThreadView{}, err
	}
	if len(groups) > 0 {
		err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
			var to *core.Record
			if archived {
				to, err = s.archiveFolder(ctx, acc, src)
			} else {
				to, err = s.roleFolder(acc.Id, toRole)
			}
			if err != nil {
				return err
			}
			if to == nil {
				return providerErr(errors.New("the account has no " + toRole + " folder"))
			}
			for fid, msgs := range groups {
				from, ferr := s.app.FindRecordById("mail_folders", fid)
				if ferr != nil {
					return ferr
				}
				if _, err := s.moveRows(ctx, src, acc, from, to, msgs); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return ThreadView{}, wrapProvider(err)
		}
	}
	return s.afterThreadChange(ctx, p, acc, t.Id)
}

// wrapProvider turns a failure to reach the provider into a ProviderError (502); other errors pass.
func wrapProvider(err error) error {
	var pe *ProviderError
	var apiErr *router.ApiError
	if errors.As(err, &pe) || errors.As(err, &apiErr) {
		return err
	}
	for _, target := range []error{mailsrc.ErrAuth, mailsrc.ErrConnect, mailsrc.ErrTLS, mailsrc.ErrTimeout, mailsrc.ErrProtocol, context.DeadlineExceeded} {
		if errors.Is(err, target) {
			return providerErr(err)
		}
	}
	return providerErr(err)
}

func (s *Service) afterThreadChange(ctx context.Context, p *household.Person, acc *core.Record, threadID string) (ThreadView, error) {
	t, err := s.settle(ctx, acc, threadID)
	if err != nil {
		return ThreadView{}, err
	}
	if t == nil {
		return ThreadView{ID: threadID}, nil
	}
	return s.threadViewFor(p, t)
}

// Mute sets or clears the thread's mute (Harbour only).
func (s *Service) Mute(ctx context.Context, p *household.Person, threadID string, muted bool) (ThreadView, error) {
	t, acc, err := s.loadThreadOfAccount(p, threadID)
	if err != nil {
		return ThreadView{}, err
	}
	t.Set("muted", muted)
	if err := s.app.Save(t); err != nil {
		return ThreadView{}, fmt.Errorf("mute thread %s: %w", threadID, err)
	}
	return s.afterThreadChange(ctx, p, acc, threadID)
}

func ptr[T any](v T) *T { return &v }

// messagesOfIDs loads messages by id, all of one account the caller uses; any other id is a 404 for the lot.
func (s *Service) messagesOfIDs(p *household.Person, ids []string) ([]*core.Record, *core.Record, error) {
	if len(ids) == 0 || len(ids) > 500 {
		return nil, nil, &FieldError{"ids", "Give between 1 and 500 messages."}
	}
	var msgs []*core.Record
	var acc *core.Record
	for _, id := range ids {
		m, err := s.app.FindRecordById("mail_messages", id)
		if err != nil {
			return nil, nil, router.NewNotFoundError("A message does not exist.", nil)
		}
		if acc == nil {
			if acc, err = s.loadAccount(p, m.GetString("account")); err != nil {
				return nil, nil, router.NewNotFoundError("A message does not exist.", nil)
			}
		} else if m.GetString("account") != acc.Id {
			return nil, nil, &FieldError{"ids", "Messages of one account at a time."}
		}
		msgs = append(msgs, m)
	}
	return msgs, acc, nil
}

func byFolder(msgs []*core.Record) map[string][]*core.Record {
	out := map[string][]*core.Record{}
	for _, m := range msgs {
		out[m.GetString("folder")] = append(out[m.GetString("folder")], m)
	}
	return out
}

// SetFlags sets or clears \Seen and \Flagged at the provider, then in the index.
//
// It runs under the account's lock, as a sync does: a sync that read the flags before the provider took this change
// would otherwise write the old flags back over it (the star that came off again).
func (s *Service) SetFlags(ctx context.Context, p *household.Person, ids []string, seen, flagged *bool) error {
	_, acc, err := s.messagesOfIDs(p, ids)
	if err != nil {
		return err
	}
	if seen == nil && flagged == nil {
		return &FieldError{"seen", "Say seen or flagged."}
	}
	defer s.lockAccount(acc.Id)()
	// Read again under the lock: a sync or a move that ran while this waited may have changed the rows (flags, folder, id).
	msgs, _, err := s.messagesOfIDs(p, ids)
	if err != nil {
		return err
	}
	var set, clr mailsrc.Flags
	if seen != nil {
		set.Seen, clr.Seen = *seen, !*seen
	}
	if flagged != nil {
		set.Flagged, clr.Flagged = *flagged, !*flagged
	}
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		for fid, group := range byFolder(msgs) {
			fr, err := s.app.FindRecordById("mail_folders", fid)
			if err != nil {
				return err
			}
			pids := make([]string, len(group))
			for i, m := range group {
				pids[i] = m.GetString("providerId")
			}
			if err := src.SetFlags(ctx, folderOf(fr), pids, set, clr); err != nil {
				return providerErr(err)
			}
		}
		return nil
	})
	if err != nil {
		return wrapProvider(err)
	}
	threads := map[string]bool{}
	for _, m := range msgs {
		if seen != nil {
			m.Set("seen", *seen)
		}
		if flagged != nil {
			m.Set("flagged", *flagged)
		}
		if err := s.app.Save(m); err != nil {
			return fmt.Errorf("save flags of %s: %w", m.Id, err)
		}
		threads[m.GetString("thread")] = true
	}
	for t := range threads {
		if _, err := s.settle(ctx, acc, t); err != nil {
			return err
		}
	}
	return nil
}

// MoveMessages moves messages to another folder of the same account.
func (s *Service) MoveMessages(ctx context.Context, p *household.Person, ids []string, folderID string) error {
	msgs, acc, err := s.messagesOfIDs(p, ids)
	if err != nil {
		return err
	}
	to, err := s.app.FindRecordById("mail_folders", folderID)
	if err != nil || to.GetString("account") != acc.Id {
		return router.NewNotFoundError("That folder does not exist.", nil)
	}
	return s.moveMessagesTo(ctx, acc, msgs, to)
}

func (s *Service) moveMessagesTo(ctx context.Context, acc *core.Record, msgs []*core.Record, to *core.Record) error {
	defer s.lockAccount(acc.Id)()
	err := s.withSource(ctx, acc, func(src mailsrc.Source) error {
		for fid, group := range byFolder(msgs) {
			if fid == to.Id {
				continue
			}
			from, err := s.app.FindRecordById("mail_folders", fid)
			if err != nil {
				return err
			}
			if _, err := s.moveRows(ctx, src, acc, from, to, group); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return wrapProvider(err)
	}
	return s.settleAll(ctx, acc, msgs)
}

// settleAll refreshes the threads of messages (some rows may be gone by now).
func (s *Service) settleAll(ctx context.Context, acc *core.Record, msgs []*core.Record) error {
	seen := map[string]bool{}
	for _, m := range msgs {
		t := m.GetString("thread")
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		if _, err := s.settle(ctx, acc, t); err != nil {
			return err
		}
	}
	return nil
}

// Trash moves messages to the account's Trash; messages already in Trash are deleted for good.
func (s *Service) Trash(ctx context.Context, p *household.Person, ids []string) error {
	msgs, acc, err := s.messagesOfIDs(p, ids)
	if err != nil {
		return err
	}
	trash, _ := s.roleFolder(acc.Id, mailsrc.RoleTrash)
	if trash == nil {
		return providerErr(errors.New("the account has no Trash folder"))
	}
	var inTrash, others []*core.Record
	for _, m := range msgs {
		if m.GetString("folder") == trash.Id {
			inTrash = append(inTrash, m)
		} else {
			others = append(others, m)
		}
	}
	if len(inTrash) > 0 {
		unlock := s.lockAccount(acc.Id)
		defer unlock()
		err := s.withSource(ctx, acc, func(src mailsrc.Source) error {
			pids := make([]string, len(inTrash))
			for i, m := range inTrash {
				pids[i] = m.GetString("providerId")
			}
			if err := src.Delete(ctx, folderOf(trash), pids); err != nil {
				return providerErr(err)
			}
			return nil
		})
		if err != nil {
			return wrapProvider(err)
		}
		cenv, err := s.loadClassifyEnv(s.app, acc)
		if err != nil {
			return err
		}
		idsGone := make([]string, len(inTrash))
		for i, m := range inTrash {
			idsGone[i] = m.Id
		}
		res, err := s.removeMessages(ctx, idsGone, cenv)
		if err != nil {
			return err
		}
		s.notify(acc.Id, res.threads, res.removed)
	}
	if len(others) > 0 {
		return s.moveMessagesTo(ctx, acc, others, trash)
	}
	return nil
}

// folderNamed is used by tests and rules to find a folder by path.
func (s *Service) folderNamed(accountID, path string) (*core.Record, error) {
	return s.app.FindFirstRecordByFilter("mail_folders", "account = {:a} && path = {:p}", dbx.Params{"a": accountID, "p": strings.TrimSpace(path)})
}

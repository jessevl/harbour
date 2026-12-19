// @file thread_bulk.go
// @description One action on several threads (docs/api/mail.md "Thread actions"): POST /api/mail/threads/bulk takes up to 100 thread ids and an action (archive, unarchive, move, flags, chip, snooze, trash, spam, home) and answers `{threads, failed}`. Each id is checked on its own (a thread the caller may not act on is a `failed` entry, never a refusal of the rest), the threads are grouped by account, and the provider is called once per account and source folder, not once per thread. A provider refusal fails the threads it concerned and leaves the others done.
// Used by: routes_index.go (registerIndexRoutes).
//
// Moves run under the account's lock, as a single Archive does. The chip, and waking a thread, are Harbour's own and
// go thread by thread.
package mail

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

// bulkMax is how many threads one request may name.
const bulkMax = 100

// bulkInput is the body of the route.
type bulkInput struct {
	IDs     []string `json:"ids"`
	Action  string   `json:"action"`
	Folder  string   `json:"folder"`
	To      string   `json:"to"`
	Chip    string   `json:"chip"`
	Always  bool     `json:"always"`
	Seen    *bool    `json:"seen"`
	Flagged *bool    `json:"flagged"`
	Until   *string  `json:"until"`
}

// BulkFailure is a thread the action did not reach, with the words to show.
type BulkFailure struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

// BulkResult is the answer: the threads as they are now (a thread that left every list has only its id) and the ones that failed.
type BulkResult struct {
	Threads []ThreadView  `json:"threads"`
	Failed  []BulkFailure `json:"failed"`
	Home    []HomeMove    `json:"home,omitempty"` // the moves to the Home mailbox that were made, each with its Undo token
}

// bulkWords is what a failure says; a provider's own words are not repeated.
func bulkWords(err error) string {
	var fe *FieldError
	var pe *ProviderError
	var apiErr *router.ApiError
	switch {
	case errors.As(err, &fe):
		return fe.Message
	case errors.As(err, &pe):
		return "The mail provider did not do that."
	case errors.As(err, &apiErr):
		return apiErr.Message
	}
	return "That did not work."
}

var bulkActions = []string{"archive", "unarchive", "move", "flags", "chip", "snooze", "trash", "spam", "home"}

// BulkThreads applies one action to up to 100 threads.
func (s *Service) BulkThreads(ctx context.Context, p *household.Person, in bulkInput) (BulkResult, error) {
	if len(in.IDs) == 0 || len(in.IDs) > bulkMax {
		return BulkResult{}, &FieldError{"ids", "Give between 1 and 100 conversations."}
	}
	if !slices.Contains(bulkActions, in.Action) {
		return BulkResult{}, &FieldError{"action", "Use archive, unarchive, move, flags, chip, snooze, trash, spam or home."}
	}
	if in.Action == "flags" && in.Seen == nil && in.Flagged == nil {
		return BulkResult{}, &FieldError{"seen", "Say seen or flagged."}
	}
	var until *time.Time
	if in.Action == "snooze" && in.Until != nil {
		t, err := time.Parse(time.RFC3339, *in.Until)
		if err != nil {
			return BulkResult{}, &FieldError{"until", "Give a time with an offset, like 2026-11-09T07:30:00+01:00, or null."}
		}
		if d := t.Sub(s.now()); d < snoozeMin || d > snoozeMax {
			return BulkResult{}, &FieldError{"until", "Choose a time between a minute and a year ahead."}
		}
		until = &t
	}
	if in.Action == "move" && in.Folder == "" && moveRoles[in.To] == "" {
		return BulkResult{}, &FieldError{"folder", "Choose a folder, or inbox, spam or trash."}
	}
	if in.Action == "chip" {
		chip, ok := chipInput(in.Chip)
		if !ok {
			return BulkResult{}, &FieldError{"chip", "Use inbox or updates."}
		}
		in.Chip = chip
	}
	res := BulkResult{Threads: []ThreadView{}, Failed: []BulkFailure{}}
	var order []string
	byAccount := map[string][]*core.Record{}
	accounts := map[string]*core.Record{}
	seenID := map[string]bool{}
	for _, id := range in.IDs {
		if seenID[id] {
			continue
		}
		seenID[id] = true
		t, acc, err := s.loadThreadOfAccount(p, id)
		if err != nil {
			res.Failed = append(res.Failed, BulkFailure{ID: id, Error: bulkWords(err)})
			continue
		}
		if _, ok := accounts[acc.Id]; !ok {
			order = append(order, acc.Id)
			accounts[acc.Id] = acc
		}
		byAccount[acc.Id] = append(byAccount[acc.Id], t)
	}
	for _, accID := range order {
		acc, threads := accounts[accID], byAccount[accID]
		var failed map[string]error
		var err error
		switch {
		case in.Action == "chip" || in.Action == "home" || (in.Action == "snooze" && until == nil):
			var homed []HomeMove
			failed, homed = s.bulkEach(ctx, p, acc, threads, in, until)
			res.Home = append(res.Home, homed...)
		case in.Action == "flags":
			failed, err = s.bulkFlags(ctx, p, acc, threads, in)
		default:
			failed, err = s.bulkMove(ctx, p.ID, acc, threads, in, until)
		}
		for _, t := range threads {
			if e := failed[t.Id]; e != nil {
				res.Failed = append(res.Failed, BulkFailure{ID: t.Id, Error: bulkWords(e)})
			} else if err != nil {
				res.Failed = append(res.Failed, BulkFailure{ID: t.Id, Error: bulkWords(err)})
			}
		}
	}
	// The threads as they are now, for those that were done.
	v, err := s.newViewer(p)
	if err != nil {
		return BulkResult{}, err
	}
	failedID := map[string]bool{}
	for _, f := range res.Failed {
		failedID[f.ID] = true
	}
	for _, id := range in.IDs {
		if failedID[id] || !seenID[id] {
			continue
		}
		seenID[id] = false // each id once
		t, err := s.app.FindRecordById("mail_threads", id)
		if err != nil {
			res.Threads = append(res.Threads, ThreadView{ID: id})
			continue
		}
		tv, err := s.threadView(v, t)
		if err != nil {
			return BulkResult{}, err
		}
		res.Threads = append(res.Threads, tv)
	}
	return res, nil
}

// bulkEach runs the actions that are Harbour's own, wake a thread or move it to the Home mailbox, one thread at a time.
func (s *Service) bulkEach(ctx context.Context, p *household.Person, _ *core.Record, threads []*core.Record, in bulkInput, until *time.Time) (map[string]error, []HomeMove) {
	failed := map[string]error{}
	var homed []HomeMove
	for _, t := range threads {
		var err error
		switch {
		case in.Action == "chip":
			_, err = s.MoveChip(ctx, p, t.Id, in.Chip, in.Always)
		case in.Action == "home":
			var mv HomeMove
			if mv, err = s.MoveToHome(ctx, p, t.Id); err == nil {
				homed = append(homed, mv)
			}
		default:
			_, err = s.Snooze(ctx, p, t.Id, until)
		}
		if err != nil {
			failed[t.Id] = err
		}
	}
	return failed, homed
}

// bulkFlags stars or reads the threads of one account: one SetFlags call per kind of change, which the provider
// receives once per folder.
func (s *Service) bulkFlags(ctx context.Context, p *household.Person, acc *core.Record, threads []*core.Record, in bulkInput) (map[string]error, error) {
	var flagIDs, seenIDs []string
	for _, t := range threads {
		msgs, roles, err := s.threadMsgs(t.Id)
		if err != nil {
			return nil, err
		}
		if len(msgs) == 0 {
			continue
		}
		f, r := s.flagTargets(acc, msgs, roles, in.Seen, in.Flagged)
		flagIDs, seenIDs = append(flagIDs, f...), append(seenIDs, r...)
	}
	for _, part := range []struct {
		ids  []string
		seen *bool
		star *bool
	}{{flagIDs, nil, in.Flagged}, {seenIDs, in.Seen, nil}} {
		for chunk := range slices.Chunk(part.ids, 400) {
			if err := s.SetFlags(ctx, p, chunk, part.seen, part.star); err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

// bulkJob is what one thread needs moved.
type bulkJob struct {
	thread *core.Record
	msgs   []*core.Record
	from   string // the folder a snoozed thread came from
}

// bulkMove moves what the action names for the threads of one account, one provider call per source folder. A
// folder that the provider refused fails the threads that had messages in it; a failure before that (no Archive, a
// provider that cannot be reached) is returned for all of them.
func (s *Service) bulkMove(ctx context.Context, by string, acc *core.Record, threads []*core.Record, in bulkInput, until *time.Time) (map[string]error, error) {
	defer s.lockAccount(acc.Id)()
	failed := map[string]error{}
	var dest *core.Record
	role := in.To
	switch in.Action {
	case "trash":
		role = "trash"
	case "spam":
		role = "spam"
	}
	if in.Action == "move" || in.Action == "trash" || in.Action == "spam" {
		var err error
		switch {
		case in.Action == "move" && in.Folder != "":
			dest, err = s.app.FindRecordById("mail_folders", in.Folder)
			if err != nil || dest.GetString("account") != acc.Id {
				return nil, router.NewNotFoundError("That folder does not exist.", nil)
			}
		default:
			if dest, _ = s.roleFolder(acc.Id, moveRoles[role]); dest == nil {
				return nil, router.NewNotFoundError("This account has no such folder.", nil)
			}
		}
	}
	var jobs []bulkJob
	total := 0
	for _, t := range threads {
		j := bulkJob{thread: t}
		var err error
		switch in.Action {
		case "archive":
			j.msgs, err = s.flatIn(t.Id, mailsrc.RoleInbox)
		case "unarchive":
			j.msgs, err = s.flatIn(t.Id, mailsrc.RoleArchive)
		default:
			var msgs []*core.Record
			var roles map[string]string
			if msgs, roles, err = s.threadMsgs(t.Id); err != nil {
				break
			}
			if in.Action != "snooze" {
				j.msgs = movable(msgs, roles, dest.Id)
				break
			}
			for _, m := range msgs {
				r := roles[m.GetString("folder")]
				if r == mailsrc.RoleSent || r == mailsrc.RoleDrafts || r == mailsrc.RoleSnoozed {
					continue
				}
				if r == mailsrc.RoleInbox || j.from == "" {
					j.from = m.GetString("folder")
				}
				j.msgs = append(j.msgs, m)
			}
		}
		if err != nil {
			failed[t.Id] = err
			continue
		}
		total += len(j.msgs)
		jobs = append(jobs, j)
	}
	if total > 0 {
		err := s.withSource(ctx, acc, func(src mailsrc.Source) error {
			to := dest
			var err error
			switch in.Action {
			case "archive":
				to, err = s.archiveFolder(ctx, acc, src)
			case "unarchive":
				if to, _ = s.roleFolder(acc.Id, mailsrc.RoleInbox); to == nil {
					err = providerErr(errors.New("the account has no inbox folder"))
				}
			case "snooze":
				to, err = s.snoozeFolder(ctx, acc, src)
			}
			if err != nil {
				return err
			}
			groups := map[string][]*core.Record{}
			threadsOf := map[string][]string{}
			for _, j := range jobs {
				for fid, g := range byFolder(j.msgs) {
					groups[fid] = append(groups[fid], g...)
					threadsOf[fid] = append(threadsOf[fid], j.thread.Id)
				}
			}
			for fid, msgs := range groups {
				from, ferr := s.app.FindRecordById("mail_folders", fid)
				if ferr == nil {
					_, ferr = s.moveRows(ctx, src, acc, from, to, msgs)
				}
				if ferr != nil {
					for _, id := range threadsOf[fid] {
						failed[id] = wrapProvider(ferr)
					}
				}
			}
			return nil
		})
		if err != nil {
			return nil, wrapProvider(err)
		}
	}
	for _, j := range jobs {
		if failed[j.thread.Id] != nil {
			continue
		}
		if in.Action == "snooze" {
			if err := s.markSnoozed(j.thread.Id, by, j.from, *until); err != nil {
				failed[j.thread.Id] = err
				continue
			}
		}
	}
	for _, j := range jobs {
		if _, err := s.settle(ctx, acc, j.thread.Id); err != nil && failed[j.thread.Id] == nil {
			failed[j.thread.Id] = err
		}
	}
	return failed, nil
}

// flatIn returns a thread's messages in folders with a role, across those folders.
func (s *Service) flatIn(threadID string, role string) ([]*core.Record, error) {
	groups, err := s.messagesIn(threadID, role)
	if err != nil {
		return nil, err
	}
	var out []*core.Record
	for _, g := range groups {
		out = append(out, g...)
	}
	return out, nil
}

// markSnoozed writes a snoozed thread's time, the person who snoozed it and where it came from.
func (s *Service) markSnoozed(threadID, by, from string, until time.Time) error {
	t, err := s.app.FindRecordById("mail_threads", threadID)
	if err != nil {
		return nil //nolint:nilerr // the thread went with its messages meanwhile
	}
	t.Set("snoozedUntil", until.UTC())
	t.Set("snoozedBy", by)
	if from != "" && t.GetString("snoozedFrom") == "" {
		t.Set("snoozedFrom", from)
	}
	t.Set("wokeAt", nil)
	return s.app.Save(t)
}

func (s *Service) bulkHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in bulkInput
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	res, err := s.BulkThreads(e.Request.Context(), p, in)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, res)
}

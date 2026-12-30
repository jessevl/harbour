// @file worker.go
// @description One account's sync worker: sign in, list and upsert the folders, sync each indexed folder from its stored state over a 12-month window in batches of 500 (the Inbox first), thread and classify what arrived, announce it in realtime, then fetch ahead the bodies of recent Needs you and Family mail into the cache (fetchahead.go). IDLE (or a 60-second poll without it) wakes the Inbox; the other folders are polled every HARBOUR_MAIL_POLL.
// Used by: supervisor.go.
//
// The index only follows the provider: every step can be run again from a fresh Sync, and a Reset drops a folder's rows
// before they are rebuilt. A sign-in refusal parks the account in `reconnect`; an error of the Inbox or the connection
// sets `failing` and the worker retries with backoff. A folder other than the Inbox that fails is skipped with a backoff
// of its own while the rest syncs (synctrouble.go), and a closed IDLE connection is opened again quietly.
package mail

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// backoffStart is the first retry delay after a failure (it doubles to 5 minutes); tests shorten it.
var backoffStart = 5 * time.Second

// syncWindow is how far back the first index reaches.
const syncWindow = 365 * 24 * time.Hour

// fetchAheadWindow is how recent a message must be to have its body fetched ahead.
const fetchAheadWindow = 30 * 24 * time.Hour

// maxExtractSize is the largest message whose text is read for snippets, word hashes and findings; bigger ones are
// cached only.
const maxExtractSize = 25 << 20

// inboxPoll is how often the Inbox is checked when the provider cannot tell us about changes.
const inboxPoll = 60 * time.Second

type worker struct {
	s  *Service
	id string

	restart chan struct{} // the account changed: end the session and start again
	nudge   chan struct{} // sync now
	// retryAll is set by a person's request (Check now, a folder indexed again): the next full sync tries every folder,
	// those resting after a failure included.
	retryAll atomic.Bool
	state    string // the state this worker last wrote
	errText  string // and its error text

	// troubles are the folders that failed, by folder id, and aheadErr why the last fetch-ahead stopped; only the
	// worker's goroutine touches them (synctrouble.go).
	troubles map[string]*folderTrouble
	aheadErr string
}

func newWorker(s *Service, id string) *worker {
	return &worker{s: s, id: id, restart: make(chan struct{}, 1), nudge: make(chan struct{}, 1), troubles: map[string]*folderTrouble{}}
}

func poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// run keeps the account's index until ctx ends, the account is deleted or the worker panics; it reports a panic, and
// the supervisor starts the account's worker again (supervisor.go).
func (w *worker) run(ctx context.Context) (panicked bool) {
	defer func() {
		// A worker must never take the server down; one that panics (a database closed under it at shutdown, say) ends.
		if r := recover(); r != nil {
			log.Printf("[mail] worker of account %s stopped: %v", w.id, r)
			panicked = true
		}
	}()
	backoff := backoffStart
	for ctx.Err() == nil && w.s.app.IsBootstrapped() {
		err := w.session(ctx)
		switch {
		case err == nil || ctx.Err() != nil:
			backoff = backoffStart
			continue
		case errors.Is(err, errAccountGone):
			return false
		case errors.Is(err, errRestart):
			backoff = backoffStart
			continue
		case errors.Is(err, mailsrc.ErrAuth):
			w.setState("reconnect", "The password was refused. Enter it again.")
			select { // parked until the account changes
			case <-ctx.Done():
			case <-w.restart:
			}
			continue
		case w.state == "ok" && connectionLost(err) && !errors.Is(err, errWatchGaveUp):
			// A connection that was working closed (a server restart, a network change): sign in again without
			// saying so. Only a reconnection that fails, which never reaches "ok", sets failing.
			select {
			case <-ctx.Done():
			case <-w.restart:
			case <-time.After(backoffStart):
			}
			continue
		}
		w.setState("failing", err.Error())
		select {
		case <-ctx.Done():
		case <-w.restart:
			backoff = backoffStart
		case <-time.After(backoff):
			backoff = min(backoff*2, 5*time.Minute)
		}
	}
	return false
}

var (
	errAccountGone = errors.New("mail: account deleted")
	errRestart     = errors.New("mail: account changed")
)

// setState writes the account's state when it changed and announces it. The read and the save are one transaction:
// a person's edit saved between them (a new signature) would otherwise be written back to what it was.
func (w *worker) setState(state, errText string) {
	changed := false
	err := w.s.app.RunInTransaction(func(tx core.App) error {
		rec, err := tx.FindRecordById("mail_accounts", w.id)
		if err != nil {
			return err
		}
		if w.state == state && rec.GetString("state") == state && rec.GetString("error") == errText {
			return nil
		}
		rec.Set("state", state)
		rec.Set("error", clip(errText, 500))
		if state == "ok" {
			rec.Set("lastSyncAt", time.Now())
		}
		changed = true
		return tx.Save(rec)
	})
	if err != nil {
		return
	}
	w.state, w.errText = state, errText
	if changed {
		w.s.pub.State(w.id, state, nil)
	}
}

// session is one connection's life: the first sync, then watching and polling.
func (w *worker) session(ctx context.Context) error {
	rec, err := w.s.app.FindRecordById("mail_accounts", w.id)
	if err != nil {
		return errAccountGone
	}
	if rec.GetString("state") == "disconnected" {
		select { // the connector was disconnected; the index stays, nothing is synced
		case <-ctx.Done():
			return nil
		case <-w.restart:
			return errRestart
		}
	}
	select { // a restart request that arrived before this session needs no second restart
	case <-w.restart:
	default:
	}
	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-w.restart:
			cancel()
		case <-sctx.Done():
		}
	}()

	first := rec.GetDateTime("lastSyncAt").IsZero()
	if first {
		w.setState("indexing", "")
	} else {
		w.setState("syncing", "")
	}
	src, err := w.s.openSource(sctx, rec)
	if err != nil {
		return w.sessionErr(sctx, ctx, err)
	}
	defer src.Close()
	if err := w.syncAll(sctx, src, rec, true); err != nil {
		return w.sessionErr(sctx, ctx, err)
	}
	w.setState("ok", w.troubleWords())

	inbox, err := w.s.inboxFolder(w.id)
	if err != nil {
		return err
	}
	inboxChanged := make(chan struct{}, 1)
	pollInbox := false
	watchDone := make(chan error, 1)
	go func() {
		watchDone <- w.watchInbox(sctx, src, folderOf(inbox), func() { poke(inboxChanged) })
	}()
	defer func() {
		// The watch ends with the session (and before src closes); a connection that does not answer its logout is
		// not waited for long.
		cancel()
		if watchDone != nil {
			select {
			case <-watchDone:
			case <-time.After(5 * time.Second):
			}
		}
	}()
	// A message that arrived between the sync and the watch starting would otherwise wait for the next poll.
	catchUp := time.AfterFunc(150*time.Millisecond, func() { poke(inboxChanged) })
	defer catchUp.Stop()
	poll := time.NewTicker(max(w.s.deps.Config.Poll, 50*time.Millisecond))
	defer poll.Stop()
	fast := time.NewTicker(inboxPoll)
	defer fast.Stop()
	for {
		select {
		case <-sctx.Done():
			return w.sessionErr(sctx, ctx, sctx.Err())
		case werr := <-watchDone:
			watchDone = nil // a nil channel blocks: this case is done
			switch {
			case errors.Is(werr, mailsrc.ErrNoWatch):
				pollInbox = true // no IDLE or push: the Inbox is polled every minute
			case sctx.Err() == nil:
				if werr == nil {
					werr = fmt.Errorf("%w: watching ended", mailsrc.ErrProtocol)
				}
				return werr
			}
		case <-inboxChanged:
			err = w.syncInbox(sctx, src, rec)
		case <-fast.C:
			if pollInbox {
				err = w.syncInbox(sctx, src, rec)
			}
		case <-w.nudge:
			err = w.syncAll(sctx, src, rec, false)
		case <-poll.C:
			err = w.syncAll(sctx, src, rec, false)
		}
		if err != nil {
			return w.sessionErr(sctx, ctx, err)
		}
		// Only a change in what failed is written: the row is otherwise left alone while the session runs (a
		// disconnect writes its own state just before it restarts the worker).
		if words := w.troubleWords(); words != w.errText {
			w.setState("ok", words)
		}
	}
}

// sessionErr tells a requested restart and a shutdown from a real failure.
func (w *worker) sessionErr(sctx, ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return nil
	case sctx.Err() != nil:
		return errRestart
	}
	return err
}

// inboxFolder finds the account's Inbox row.
func (s *Service) inboxFolder(account string) (*core.Record, error) {
	rec, err := s.app.FindFirstRecordByFilter("mail_folders", "account = {:a} && role = 'inbox'", dbx.Params{"a": account})
	if err != nil {
		return nil, fmt.Errorf("account %s has no Inbox: %w", account, err)
	}
	return rec, nil
}

// syncInbox syncs only the Inbox (what IDLE announced) and fetches ahead.
func (w *worker) syncInbox(ctx context.Context, src mailsrc.Source, acct *core.Record) error {
	cenv, err := w.s.loadClassifyEnv(w.s.app, acct)
	if err != nil {
		return err
	}
	inbox, err := w.s.inboxFolder(w.id)
	if err != nil {
		return err
	}
	res, err := w.syncFolder(ctx, src, acct, inbox, cenv)
	if err != nil {
		return err
	}
	w.s.notify(w.id, res.threads, res.removed)
	return w.fetchAheadNoted(ctx, src, acct, cenv)
}

// syncAll lists the folders and syncs every indexed one, the Inbox first. A failure of the Inbox, of the sign-in or of
// the connection ends the sync; another folder's failure is recorded and the folder skipped until its backoff passes
// (synctrouble.go). refreshFolders is false for polls, which still list them.
func (w *worker) syncAll(ctx context.Context, src mailsrc.Source, acct *core.Record, _ bool) error {
	fs, err := src.Folders(ctx)
	if err != nil {
		return fmt.Errorf("list folders: %w", err)
	}
	if err := upsertFolders(w.s.app, w.id, fs); err != nil {
		return err
	}
	cenv, err := w.s.loadClassifyEnv(w.s.app, acct)
	if err != nil {
		return err
	}
	folders, err := w.s.app.FindRecordsByFilter("mail_folders", "account = {:a} && indexed = TRUE", "", 0, 0, dbx.Params{"a": w.id})
	if err != nil {
		return fmt.Errorf("list indexed folders: %w", err)
	}
	slices.SortStableFunc(folders, func(a, b *core.Record) int {
		return cmp.Compare(boolRank(a.GetString("role") != mailsrc.RoleInbox), boolRank(b.GetString("role") != mailsrc.RoleInbox))
	})
	if w.retryAll.Swap(false) {
		clear(w.troubles)
	}
	w.forgetTroubles(folders)
	total := 0
	for _, f := range fs {
		total += f.Total
	}
	done := 0
	for _, fr := range folders {
		inbox := fr.GetString("role") == mailsrc.RoleInbox
		if !inbox && w.resting(fr.Id) {
			continue
		}
		res, err := w.syncFolder(ctx, src, acct, fr, cenv)
		if err != nil {
			if inbox || ctx.Err() != nil || sessionWide(err) {
				return err
			}
			w.folderFailed(fr, err)
			continue
		}
		w.folderSynced(fr.Id)
		done += len(res.messages)
		w.s.notify(w.id, res.threads, res.removed)
		if acct.GetString("state") == "indexing" || w.state == "indexing" {
			w.s.pub.State(w.id, "indexing", &Progress{Done: done, Total: total})
		}
	}
	if err := w.fetchAheadNoted(ctx, src, acct, cenv); err != nil {
		return err
	}
	_, _ = w.s.app.DB().NewQuery("UPDATE mail_accounts SET lastSyncAt = {:t} WHERE id = {:id}").Bind(dbx.Params{"t": ledgerTime(time.Now()), "id": w.id}).Execute()
	return nil
}

// syncFolder brings one folder's index up to date and returns what changed.
func (w *worker) syncFolder(ctx context.Context, src mailsrc.Source, acct, fr *core.Record, cenv *classifyEnv) (indexed, error) {
	defer w.s.lockAccount(w.id)()
	var total indexed
	merge := func(r indexed) {
		for _, t := range r.threads {
			total.addThread(t)
		}
		total.removed = append(total.removed, r.removed...)
		total.messages = append(total.messages, r.messages...)
	}
	hadSynced := fr.GetInt("lastUid") > 0 || fr.GetString("jmapState") != "" || !fr.GetDateTime("lastSyncAt").IsZero()
	for rounds := 0; rounds < 1000; rounds++ {
		modseq, _ := strconv.ParseUint(fr.GetString("highestModseq"), 10, 64)
		lastUID := uint32(fr.GetInt("lastUid"))
		state := mailsrc.SyncState{UIDValidity: uint32(fr.GetInt("uidValidity")), LastUID: lastUID, HighestModseq: modseq, JMAPState: fr.GetString("jmapState")}
		if rounds == 0 && (lastUID > 0 || state.JMAPState != "") { // later rounds only continue the listing of new mail
			known, err := w.s.knownIDs(fr)
			if err != nil {
				return total, err
			}
			state.Known = known
		}
		ch, err := src.Sync(ctx, folderOf(fr), state, time.Now().Add(-syncWindow), batchSize)
		if err != nil {
			return total, fmt.Errorf("sync %s: %w", fr.GetString("path"), err)
		}
		if ch.Reset {
			r, err := w.s.dropFolder(ctx, fr, cenv)
			if err != nil {
				return total, err
			}
			merge(r)
		}
		if len(ch.Gone) > 0 {
			r, err := w.s.removeProviderIDs(ctx, acct, fr, ch.Gone, cenv)
			if err != nil {
				return total, err
			}
			merge(r)
		}
		if r, err := w.s.applyFlags(ctx, acct, fr, ch.Flags, cenv); err != nil {
			return total, err
		} else {
			merge(r)
		}
		r, err := w.s.indexEnvelopes(ctx, acct, fr, ch.New, cenv)
		if err != nil {
			return total, err
		}
		merge(r)
		w.s.onIndexedIMIP(ctx, acct, r.messages)
		moved := w.moveByRules(ctx, src, acct, fr, ch.New, cenv)
		w.s.notifyNewMail(ctx, acct, fr, r.messages, hadSynced, moved)
		fr.Set("uidValidity", ch.State.UIDValidity)
		fr.Set("lastUid", ch.State.LastUID)
		fr.Set("highestModseq", strconv.FormatUint(ch.State.HighestModseq, 10))
		fr.Set("jmapState", ch.State.JMAPState)
		fr.Set("lastSyncAt", time.Now())
		var n int
		_ = w.s.app.DB().NewQuery("SELECT COUNT(*) FROM mail_messages WHERE folder = {:f}").Bind(dbx.Params{"f": fr.Id}).Row(&n)
		fr.Set("count", n)
		if err := w.s.app.Save(fr); err != nil {
			return total, fmt.Errorf("save folder state %s: %w", fr.GetString("path"), err)
		}
		if len(ch.New) > 0 {
			w.s.notify(w.id, r.threads, r.removed)
		}
		if len(ch.New) < batchSize {
			return total, nil
		}
	}
	return total, fmt.Errorf("sync %s did not finish", fr.GetString("path"))
}

// moveByRules moves new Inbox mail that a rule files in a folder, Spam or Trash, at the provider; the next sync sees
// the result.
func (w *worker) moveByRules(ctx context.Context, src mailsrc.Source, acct, fr *core.Record, envs []mailsrc.Envelope, cenv *classifyEnv) map[string]bool {
	if fr.GetString("role") != mailsrc.RoleInbox || len(cenv.rules) == 0 {
		return nil
	}
	moved := false
	movedIDs := map[string]bool{}
	for _, env := range envs {
		if cenv.ownAddress(env.From.Email) {
			continue
		}
		m := Msg{FromAddr: env.From.Email, FromName: env.From.Name, Subject: env.Subject, ListID: env.Headers["List-Id"],
			Automated: IsAutomated(env.Headers, env.Calendar, env.From.Email), Wants: WantsReader(env.From.Email, env.Subject, env.Calendar),
			Family: IsFamily(false, w.s.cards.Sender(ctx, env.From.Email))}
		target, ok := moveTarget(m, cenv.rules)
		if !ok {
			continue
		}
		dst := w.s.ruleDestination(acct, target)
		if dst == nil {
			continue
		}
		if _, err := src.Move(ctx, folderOf(fr), []string{env.ID}, folderOf(dst)); err == nil {
			moved = true
			movedIDs[env.ID] = true
		}
	}
	if moved {
		poke(w.nudge)
	}
	return movedIDs
}

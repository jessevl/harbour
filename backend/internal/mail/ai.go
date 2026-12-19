// @file ai.go
// @description What Compass writes about mail (docs/ai.md): the background worker that asks it, the sealed rows it
// keeps in `mail_ai`, and how the rows reach the API (a thread's gist, quick replies and recipe on GET
// /api/mail/threads/{id}; an Updates mail's line on the lists). Everything is made in the background at `later`
// priority and stored; opening mail never waits for Compass, and without Compass nothing here runs or shows.
// Used by: mail.go (SetAI), supervisor.go (runs the worker), trays.go (the thread's answer), boxes.go (the lists),
// hooks (a body that arrives queues its thread). The tasks themselves are in ai_tasks.go.
//
// Rows are sealed with the household key (context `mailai:<key>`) because they are derived from bodies, which never
// reach the database in the clear (cache.go). Emptying the mail cache empties `mail_ai` too (emptyCache); a row whose
// thread is gone (its account removed included) is removed by the worker's sweep, with Compass on or off. Backups keep
// the rows: after a restore they show as they were, and only a row of an old version is made
// again (ai_backup_test.go).
package mail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/compass"
)

// AI states of a `mail_ai` row.
const (
	aiOK     = "ok"     // Compass wrote something; output holds it
	aiNone   = "none"   // asked, and there is nothing (no recipe, no question)
	aiFailed = "failed" // the call failed; tried again after retryAt
)

// aiWindow is how old a thread's newest mail may be for the worker to look at it.
const aiWindow = 14 * 24 * time.Hour

// aiSweepEvery is how often the worker looks over recent threads for work, besides the bodies that arrive.
const aiSweepEvery = 5 * time.Minute

// aiLaterTimeout bounds one background Compass call: on a CPU a long mail takes tens of seconds, and a `later` call
// waits behind every `now` call of the suite. aiNowTimeout bounds a call a person waits for (an older thread opened).
const (
	aiLaterTimeout = 10 * time.Minute
	aiNowTimeout   = 2 * time.Minute
)

// aiMaxTries is how many times a failed piece is asked for (backoff 1 minute, doubling): after that it is left until
// its version changes. Compass being away does not count (unavailable).
const aiMaxTries = 8

// aiPauseDefault is how long the worker leaves Compass alone after it was away or busy without saying how long.
const aiPauseDefault = time.Minute

// AIText is a line Compass wrote, with the model that wrote it (the AI mark names it).
type AIText struct {
	Text  string `json:"text"`
	Model string `json:"model"`
}

// AIReplies are short replies to a thread's newest mail, written as the reader.
type AIReplies struct {
	Message string   `json:"message"`
	Replies []string `json:"replies"`
	Model   string   `json:"model"`
}

// AIRecipe is a recipe found in one of a thread's mails.
type AIRecipe struct {
	Message     string   `json:"message"`
	Title       string   `json:"title"`
	Servings    int      `json:"servings,omitempty"`
	Ingredients []string `json:"ingredients"`
	Steps       []string `json:"steps"`
	Model       string   `json:"model"`
}

// ThreadAI is what Compass wrote about a thread, as GET /api/mail/threads/{id} gives it (`ai`, absent when empty).
type ThreadAI struct {
	Gist    *AIText    `json:"gist,omitempty"`
	Replies *AIReplies `json:"replies,omitempty"`
	Recipe  *AIRecipe  `json:"recipe,omitempty"`
}

// SetAI plugs in Compass. Call before StartOnServe; without it Harbour has no AI features.
func (s *Service) SetAI(ai *compass.Service) {
	s.ai = ai
	s.aiw = newAIWorker(s)
	ai.OnChange(s.aiw.settingsChanged)
	s.OnBody(func(_ context.Context, msg *core.Record, _ []byte, _ string) {
		if t := msg.GetString("thread"); t != "" {
			s.aiw.add(t, false)
		}
	})
}

// AI is the Compass service SetAI plugged in (its routes are the server's).
func (s *Service) AI() *compass.Service { return s.ai }

// aiOn reports whether a feature's switch is on (what is stored shows only while it is).
func (s *Service) aiOn(feature string) bool { return s.ai != nil && s.ai.Switch(feature) }

// aiRow is one row of `mail_ai`.
type aiRow struct {
	Key     string `db:"key"`
	Kind    string `db:"kind"`
	Thread  string `db:"thread"`
	Message string `db:"message"`
	Version string `db:"version"`
	State   string `db:"state"`
	Output  []byte `db:"output"`
	Model   string `db:"model"`
	Tries   int    `db:"tries"`
	RetryAt int64  `db:"retryAt"`
}

const aiCols = "key, kind, thread, message, version, state, output, model, tries, retryAt"

func aiContext(key string) string { return "mailai:" + key }

// aiGet reads a row; ok is false when there is none.
func (s *Service) aiGet(key string) (aiRow, bool) {
	var r aiRow
	err := s.app.DB().NewQuery("SELECT " + aiCols + " FROM mail_ai WHERE key = {:k}").Bind(dbx.Params{"k": key}).One(&r)
	return r, err == nil
}

// aiDone reports whether a row needs no new call: it is for this version and either made, empty, failed and not yet
// due again, or failed aiMaxTries times.
func aiDone(r aiRow, ok bool, version string, now time.Time) bool {
	if !ok || r.Version != version {
		return false
	}
	return r.State != aiFailed || now.Unix() < r.RetryAt || r.Tries >= aiMaxTries
}

// aiPut stores what a task gave: out (sealed as JSON) with state ok, or state none when out is nil.
func (s *Service) aiPut(r aiRow, out any) error {
	r.State = aiNone
	if out != nil {
		plain, err := json.Marshal(out)
		if err != nil {
			return err
		}
		box, err := s.box()
		if err != nil {
			return err
		}
		if r.Output, err = box.Seal(plain, aiContext(r.Key)); err != nil {
			return err
		}
		r.State = aiOK
	}
	r.Tries, r.RetryAt = 0, 0
	return s.aiWrite(r)
}

// aiFail records a failed call and when to try again: a minute, doubling, at most six hours.
func (s *Service) aiFail(r aiRow, prev aiRow, had bool, now time.Time) error {
	r.State, r.Output = aiFailed, nil
	r.Tries = 1
	if had && prev.Version == r.Version && prev.State == aiFailed {
		r.Tries = prev.Tries + 1
	}
	wait := time.Minute << min(r.Tries-1, 9)
	r.RetryAt = now.Add(min(wait, 6*time.Hour)).Unix()
	return s.aiWrite(r)
}

func (s *Service) aiWrite(r aiRow) error {
	_, err := s.app.DB().NewQuery(`INSERT INTO mail_ai (key, kind, thread, message, version, state, output, model, tries, retryAt, createdAt)
		VALUES ({:key}, {:kind}, {:thread}, {:message}, {:version}, {:state}, {:output}, {:model}, {:tries}, {:retryAt}, {:at})
		ON CONFLICT(key) DO UPDATE SET kind = excluded.kind, thread = excluded.thread, message = excluded.message, version = excluded.version,
		state = excluded.state, output = excluded.output, model = excluded.model, tries = excluded.tries, retryAt = excluded.retryAt, createdAt = excluded.createdAt`).
		Bind(dbx.Params{"key": r.Key, "kind": r.Kind, "thread": r.Thread, "message": r.Message, "version": r.Version, "state": r.State,
			"output": r.Output, "model": r.Model, "tries": r.Tries, "retryAt": r.RetryAt, "at": time.Now().Unix()}).Execute()
	if err != nil {
		return fmt.Errorf("save mail_ai %s: %w", r.Key, err)
	}
	return nil
}

// aiOpen unseals a made row into out.
func (s *Service) aiOpen(r aiRow, out any) bool {
	if r.State != aiOK || len(r.Output) == 0 {
		return false
	}
	box, err := s.box()
	if err != nil {
		return false
	}
	plain, err := box.Open(r.Output, aiContext(r.Key))
	if err != nil {
		return false
	}
	return json.Unmarshal(plain, out) == nil
}

// emptyCache empties the mail cache and, with it, what Compass wrote about mail: a gist, a line, replies or a recipe
// quote mail, so they go when the bodies go (the worker makes them again as bodies come back).
func (s *Service) emptyCache() error {
	if err := s.cache.Empty(); err != nil {
		return err
	}
	if _, err := s.app.DB().NewQuery("DELETE FROM mail_ai").Execute(); err != nil {
		return fmt.Errorf("empty mail_ai: %w", err)
	}
	if s.aiw != nil {
		s.aiw.unsettle()
	}
	return nil
}

// shortHash is the first 16 hex digits of the SHA-256 of the parts.
func shortHash(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// addAI fills a thread's answer with what Compass wrote (only the current version of each piece, and only for the
// features still switched on) and queues the thread, first in line, so a thread opened before the worker came to it
// is looked at next. One indexed read; nothing here calls Compass.
func (s *Service) addAI(t *core.Record, d *ThreadDetail) {
	if s.ai == nil {
		return
	}
	s.aiw.add(t.Id, true)
	var rows []aiRow
	if err := s.app.DB().NewQuery("SELECT " + aiCols + " FROM mail_ai WHERE thread = {:t} AND state = 'ok'").Bind(dbx.Params{"t": t.Id}).All(&rows); err != nil || len(rows) == 0 {
		return
	}
	var ai ThreadAI
	ids, newest := s.aiMessageIDs(t.Id)
	for _, r := range rows {
		switch r.Kind {
		case "gist":
			var g AIText
			if s.aiOn("gist") && r.Version == gistVersionOf(ids) && s.aiOpen(r, &g) {
				g.Model = r.Model
				ai.Gist = &g
			}
		case "replies":
			var rp AIReplies
			if s.aiOn("replies") && newest != "" && r.Message == newest && s.aiOpen(r, &rp) && len(rp.Replies) > 0 {
				rp.Message, rp.Model = r.Message, r.Model
				ai.Replies = &rp
			}
		case "recipe":
			var rc AIRecipe
			if s.aiOn("recipe") && s.aiOpen(r, &rc) && rc.Title != "" && (ai.Recipe == nil || r.Message > ai.Recipe.Message) {
				rc.Message, rc.Model = r.Message, r.Model
				ai.Recipe = &rc
			}
		}
	}
	if ai.Gist != nil || ai.Replies != nil || ai.Recipe != nil {
		d.AI = &ai
	}
}

// aiMessageIDs lists a thread's messages without drafts, oldest first (the gist's version is made of them), and the
// newest one when someone else wrote it ("" when the reader wrote it): quick replies answer only that one.
func (s *Service) aiMessageIDs(thread string) ([]string, string) {
	var rows []struct {
		ID  string `db:"id"`
		Own bool   `db:"own"`
	}
	_ = s.app.DB().NewQuery("SELECT id, own FROM mail_messages WHERE thread = {:t} AND draft = FALSE ORDER BY date ASC, created ASC").
		Bind(dbx.Params{"t": thread}).All(&rows)
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	if len(rows) == 0 || rows[len(rows)-1].Own {
		return ids, ""
	}
	return ids, rows[len(rows)-1].ID
}

// addLines puts the line Compass wrote on each Updates thread of a list (one query for the page).
func (s *Service) addLines(threads []ThreadView) {
	if !s.aiOn("lines") {
		return
	}
	at := map[string]int{}
	params := dbx.Params{}
	var holes []string
	for i, t := range threads {
		if t.Chip == ChipUpdates {
			at[t.ID] = i
			name := fmt.Sprintf("t%d", len(holes))
			params[name] = t.ID
			holes = append(holes, "{:"+name+"}")
		}
	}
	if len(holes) == 0 {
		return
	}
	// The line is the newest mail's: its version is the thread's lastDate when it was made.
	var rows []aiRow
	err := s.app.DB().NewQuery(`SELECT a.key, a.kind, a.thread, a.message, a.version, a.state, a.output, a.model, a.tries, a.retryAt
		FROM mail_ai a JOIN mail_threads t ON t.id = a.thread
		WHERE a.kind = 'line' AND a.state = 'ok' AND a.version = t.lastDate AND a.thread IN (` + strings.Join(holes, ", ") + ")").Bind(params).All(&rows)
	if err != nil {
		return
	}
	for _, r := range rows {
		var line AIText
		if s.aiOpen(r, &line) && line.Text != "" {
			line.Model = r.Model
			threads[at[r.Thread]].AILine = &line
		}
	}
}

// aiWorker asks Compass for what threads need, one call at a time. It works in two stages so what a person sees
// soonest comes first: the first stage (Updates line, quick replies, recipe; ai_tasks.go) of every queued thread, newest
// thread first (a mail that just arrived goes ahead of the sweep's older threads), then the gists of the long threads
// among them. A thread someone opens goes first of all and gets everything at once.
type aiWorker struct {
	s      *Service
	wakeCh chan struct{}

	mu     sync.Mutex
	first  []string          // threads waiting for their first stage (or, opened, for everything): opened ones, then newest first
	dates  map[string]string // the newest date of each thread in first, which orders it
	gists  []string          // threads whose first stage is done, waiting for their gist
	queued map[string]bool
	opened map[string]bool // queued because someone opened it: an older thread gets its gist and replies then
	// firstSettled notes a thread whose first stage left nothing for later, while it waits for its gist.
	firstSettled map[string]bool
	// settled is each thread the worker has done everything for, with its newest date then: the sweep leaves it alone
	// until that date changes (a body that arrives, a person opening it or a change in Settings still queues it).
	settled map[string]string
	sweep   bool
	// pausedUntil is when Compass may be asked again after it was away or busy (its Retry-After, else a minute):
	// bodies that arrive and threads that are opened meanwhile only queue.
	pausedUntil time.Time
}

func newAIWorker(s *Service) *aiWorker {
	return &aiWorker{s: s, wakeCh: make(chan struct{}, 1), queued: map[string]bool{}, opened: map[string]bool{},
		dates: map[string]string{}, firstSettled: map[string]bool{}, settled: map[string]string{}}
}

// without returns l without thread.
func without(l []string, thread string) []string {
	for i, t := range l {
		if t == thread {
			return append(l[:i:i], l[i+1:]...)
		}
	}
	return l
}

// add queues a thread for its first stage and wakes the worker. front means someone opened it: it goes first in line
// and gets everything at once; otherwise it takes its place by its newest date. A thread waiting for its gist goes back
// to the first stage (its newest mail may need replies now). It never blocks on the worker.
func (w *aiWorker) add(thread string, front bool) {
	var date string
	_ = w.s.app.DB().NewQuery("SELECT lastDate FROM mail_threads WHERE id = {:t}").Bind(dbx.Params{"t": thread}).Row(&date)
	w.queue(thread, date, front)
}

// queue puts a thread whose newest date is date in the first stage: opened ones first, then newest first.
func (w *aiWorker) queue(thread, date string, front bool) {
	w.mu.Lock()
	if front {
		w.opened[thread] = true
	}
	w.gists = without(w.gists, thread)
	delete(w.firstSettled, thread)
	w.first = without(w.first, thread)
	w.dates[thread] = date
	i := 0
	if !w.opened[thread] {
		for i < len(w.first) && (w.opened[w.first[i]] || w.dates[w.first[i]] >= date) {
			i++
		}
	}
	w.first = append(w.first[:i:i], append([]string{thread}, w.first[i:]...)...)
	w.queued[thread] = true
	w.mu.Unlock()
	w.wake()
}

// settingsChanged ends a pause (the admin may just have fixed the address), forgets which threads were done (a feature
// switched on has work again) and looks over recent threads.
func (w *aiWorker) settingsChanged() {
	w.mu.Lock()
	w.pausedUntil = time.Time{}
	w.settled = map[string]string{}
	w.mu.Unlock()
	w.sweepSoon()
}

// unsettle forgets which threads were done (the mail cache and mail_ai were emptied).
func (w *aiWorker) unsettle() {
	w.mu.Lock()
	w.settled = map[string]string{}
	w.mu.Unlock()
}

// sweepSoon asks for a look over recent threads.
func (w *aiWorker) sweepSoon() {
	w.mu.Lock()
	w.sweep = true
	w.mu.Unlock()
	w.wake()
}

func (w *aiWorker) wake() {
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
}

// next takes the next thread and its stage: the first stage of any queued thread before any gist.
func (w *aiWorker) next() (string, aiStage, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.first) > 0 {
		t := w.first[0]
		w.first = w.first[1:]
		delete(w.queued, t)
		delete(w.dates, t)
		stage := stageFirst
		if w.opened[t] {
			stage = stageAll
		}
		delete(w.opened, t)
		return t, stage, true
	}
	if len(w.gists) > 0 {
		t := w.gists[0]
		w.gists = w.gists[1:]
		delete(w.queued, t)
		return t, stageGist, true
	}
	return "", stageFirst, false
}

// finished records a turn: after the first stage a long thread waits for its gist; a thread with nothing left for later
// is settled for its newest date.
func (w *aiWorker) finished(thread string, stage aiStage, turn aiTurn) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.queued[thread] {
		return // queued again meanwhile (a body arrived): that turn decides
	}
	switch {
	case stage == stageFirst && turn.gists:
		w.queued[thread] = true
		w.gists = append(w.gists, thread)
		if turn.settled {
			w.firstSettled[thread] = true
		}
		return
	case stage == stageGist:
		turn.settled = turn.settled && w.firstSettled[thread]
		delete(w.firstSettled, thread)
	}
	if turn.settled {
		w.settled[thread] = turn.lastDate
	} else {
		delete(w.settled, thread)
	}
}

// putBack queues a thread first again, in its stage, after Compass stopped the run.
func (w *aiWorker) putBack(thread string, stage aiStage) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.queued[thread] {
		return
	}
	w.queued[thread] = true
	switch stage {
	case stageGist:
		w.gists = append([]string{thread}, w.gists...)
	case stageAll:
		w.opened[thread] = true
		w.first = append([]string{thread}, w.first...)
	default:
		w.first = append([]string{thread}, w.first...)
	}
	w.dates[thread] = "~" // first again: it was the next one
}

// pause leaves Compass alone for as long as it asked (Retry-After), else aiPauseDefault.
func (w *aiWorker) pause(err error) {
	if errors.Is(err, compass.ErrOff) || errors.Is(err, context.Canceled) {
		return
	}
	wait := aiPauseDefault
	var ce *compass.Error
	if errors.As(err, &ce) && ce.RetryAfter > 0 {
		wait = min(ce.RetryAfter, time.Hour)
	}
	w.mu.Lock()
	w.pausedUntil = time.Now().Add(wait)
	w.mu.Unlock()
}

// pauseLeft is how long the worker still leaves Compass alone (0 when it may ask).
func (w *aiWorker) pauseLeft() time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	return max(time.Until(w.pausedUntil), 0)
}

// run works until ctx ends: the queue first, a sweep of recent threads every few minutes.
func (w *aiWorker) run(ctx context.Context) {
	w.sweepSoon()
	tick := time.NewTicker(aiSweepEvery)
	defer tick.Stop()
	for {
		w.mu.Lock()
		sweep := w.sweep
		w.sweep = false
		w.mu.Unlock()
		if sweep {
			w.sweepRecent()
		}
		w.drain(ctx)
		var resume <-chan time.Time
		if left := w.pauseLeft(); left > 0 {
			resume = time.After(left)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			w.sweepSoon()
		case <-w.wakeCh:
		case <-resume:
		}
	}
}

// drain works through the queue; a Compass that is off, down or busy ends it and pauses the worker (pause). The
// provider connections it opens for Updates bodies are reused for the whole drain and closed at its end.
func (w *aiWorker) drain(ctx context.Context) {
	srcs := newAISources(w.s)
	defer srcs.close()
	for ctx.Err() == nil {
		if !w.s.ai.Configured() {
			w.mu.Lock()
			w.first, w.gists, w.queued, w.opened, w.firstSettled, w.dates = nil, nil, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]string{}
			w.mu.Unlock()
			return
		}
		if w.pauseLeft() > 0 {
			return
		}
		t, stage, ok := w.next()
		if !ok {
			return
		}
		turn, err := w.s.aiThread(ctx, t, stage, srcs)
		if err != nil {
			if stop(err) {
				w.putBack(t, stage)
				w.pause(err)
				return
			}
			w.s.app.Logger().Warn("mail: AI for thread", "thread", t, "error", err)
			turn.settled = false
		}
		w.finished(t, stage, turn)
	}
}

// stop reports whether an error means Compass cannot be asked now (rather than that one mail failed).
func stop(err error) bool {
	if errors.Is(err, compass.ErrOff) || errors.Is(err, context.Canceled) {
		return true
	}
	var ce *compass.Error
	if errors.As(err, &ce) {
		return ce.Status == http.StatusServiceUnavailable || ce.Status == http.StatusUnauthorized
	}
	var ue *url.Error
	return errors.As(err, &ue) // no answer at all: the connection failed or timed out
}

// unavailable reports whether a failure is Compass's state (off, down, busy, the token refused) rather than this
// mail's: such a failure is not recorded on the row, so a Compass away for a night does not use up its tries. A call
// that timed out counts against the mail (a mail too long for the model would otherwise be asked for ever).
func unavailable(err error) bool {
	if errors.Is(err, compass.ErrOff) {
		return true
	}
	var ce *compass.Error
	if errors.As(err, &ce) {
		return ce.Status == http.StatusServiceUnavailable || ce.Status == http.StatusUnauthorized
	}
	var ue *url.Error
	return errors.As(err, &ue) && !ue.Timeout()
}

// aiSweepMax is how many threads one sweep queues for the whole household: the newest 200 of the last 14 days. A
// busier household's older threads in the window wait until they are opened or a body of theirs arrives.
const aiSweepMax = 200

// sweepRecent removes rows of threads that are gone (a removed account's included, with Compass on or off) and queues
// the threads whose newest mail is recent, newest first, leaving out those already queued and those settled for their
// current newest date (nothing to ask, nothing waiting for a retry), so a sweep never asks again for what is made.
func (w *aiWorker) sweepRecent() {
	s := w.s
	_, _ = s.app.DB().NewQuery("DELETE FROM mail_ai WHERE thread NOT IN (SELECT id FROM mail_threads)").Execute()
	if !s.ai.Configured() {
		return
	}
	var rows []struct {
		ID       string `db:"id"`
		LastDate string `db:"lastDate"`
	}
	err := s.app.DB().NewQuery("SELECT id, lastDate FROM mail_threads WHERE lastDate >= {:from} ORDER BY lastDate DESC LIMIT {:max}").
		Bind(dbx.Params{"from": ledgerTime(calendar.Now().Add(-aiWindow)), "max": aiSweepMax}).All(&rows)
	if err != nil {
		return
	}
	w.mu.Lock()
	settled := make(map[string]string, len(rows))
	var todo []struct{ ID, LastDate string }
	for _, r := range rows {
		if d, ok := w.settled[r.ID]; ok && d == r.LastDate {
			settled[r.ID] = d
		} else if !w.queued[r.ID] {
			todo = append(todo, struct{ ID, LastDate string }{r.ID, r.LastDate})
		}
	}
	w.settled = settled // threads that left the window are forgotten
	w.mu.Unlock()
	for _, r := range todo {
		w.queue(r.ID, r.LastDate, false)
	}
}

// aiQueued reports how many threads wait for the worker (both stages), for tests.
func (w *aiWorker) aiQueued() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.first) + len(w.gists)
}

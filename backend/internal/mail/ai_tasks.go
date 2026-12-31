// @file ai_tasks.go
// @description What the AI worker asks Compass about one thread (docs/ai.md): the line of an Updates mail or of a longer one, quick
// replies to a mail that may ask the reader something, a recipe in a mail that looks like one, and the gist of a thread
// of four or more mails. Each piece is asked once per version (the thread's messages, the newest mail) at `later`
// priority and stored; a failed call is tried again with backoff, at most aiMaxTries times. The worker makes what a
// person sees soonest first: the first stage (line, replies, recipe) of every queued thread before any gist. A thread
// older than the worker's 14 days gets only its gist, quick replies and line, and only when someone opens it, at `now`
// priority (a person is waiting). Mail in Spam or Trash gets no quick replies and no recipe.
// Used by: ai.go (the worker).
package mail

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/compass"
	"harbour/internal/mailsrc"
)

// gistMin is how many mails a thread needs before it gets a gist.
const gistMin = 4

// lineMin is how many letters a mail in the Inbox needs, quotes left out, before it gets a line: a shorter one is told
// by its snippet, and each line costs Compass a call.
const lineMin = 280

// aiMsg is one message of a thread with what the worker reads of it.
type aiMsg struct {
	messageRow
	Snippet string
	cached  bool   // the body is in the mail cache
	role    string // the role of its folder ("junk", "trash", ...)

	s      *Service
	text   string // the readable body, read from the cache the first time it is needed
	loaded bool
}

// asks says whether the mail asks the reader something, in its text (found when it was fetched) or in its subject
// alone ("Can you take Tim to the dentist on Tuesday?" over a body of details).
func (m *aiMsg) asks() bool {
	return m.Asks || AsksReader(m.Subject)
}

// body is the readable text of a cached message ("" when it is not cached), unsealed once.
func (m *aiMsg) body() string {
	if !m.loaded && m.cached {
		m.loaded = true
		if raw, ok := m.s.cache.Get(m.ID); ok && len(raw) <= maxExtractSize {
			m.text = bodyText(raw)
		}
	}
	return m.text
}

// binned reports whether the mail is in Spam or Trash: nobody answers it, and its dates are not plans.
func (m *aiMsg) binned() bool { return m.role == mailsrc.RoleJunk || m.role == mailsrc.RoleTrash }

// aiStage is which of a thread's pieces one turn of the worker makes.
type aiStage int

const (
	// stageFirst is what a person sees soonest, in the lists and under the reading pane: the line, quick
	// replies and a recipe. The worker makes it for every queued thread before it writes any gist.
	stageFirst aiStage = iota
	// stageGist is a long thread's gist, made once the first stage of every queued thread is done.
	stageGist
	// stageAll is a thread someone opened: everything at once.
	stageAll
)

// aiJob is one thread the worker looks at, with what its steps share.
type aiJob struct {
	t, acc   *core.Record
	msgs     []*aiMsg
	me       string     // the reader's name
	priority string     // compass.Later, or compass.Now for an older thread someone opened
	srcs     *aiSources // the run's provider connections (Updates bodies)
	// pending is set when a piece is left for later: Compass could not do the feature yet (loading), or a failed call
	// waits for its next try. A thread with nothing pending is not looked at again until it changes (aiWorker.settled).
	pending bool
}

// can reports whether a feature may run now; a feature switched on that Compass cannot do yet is pending.
func (j *aiJob) can(ctx context.Context, s *Service, feature string) bool {
	if s.ai.Can(ctx, feature) {
		return true
	}
	if s.ai.Switch(feature) {
		j.pending = true
	}
	return false
}

// done reports whether a row needs no call now (made, empty, or failed and not yet due; the last is pending).
func (j *aiJob) done(s *Service, key, version string) bool {
	prev, had := s.aiGet(key)
	if !aiDone(prev, had, version, time.Now()) {
		return false
	}
	if prev.State == aiFailed && prev.Tries < aiMaxTries {
		j.pending = true
	}
	return true
}

// aiTurn is what one turn of the worker did for a thread.
type aiTurn struct {
	settled  bool   // nothing is left for later in this stage
	lastDate string // the thread's newest date when it was looked at
	gists    bool   // the thread may need a gist (four mails or more), made in the gist stage
}

// aiThread does one stage of what a thread needs. srcs are the run's provider connections (nil: its own, closed at the
// end). It returns an error that stops the worker (Compass off, down, busy) or that is logged; per-mail failures are
// recorded on their rows.
func (s *Service) aiThread(ctx context.Context, threadID string, stage aiStage, srcs *aiSources) (aiTurn, error) {
	t, err := s.app.FindRecordById("mail_threads", threadID)
	if err != nil {
		return aiTurn{settled: true}, nil // gone meanwhile
	}
	turn := aiTurn{lastDate: t.GetString("lastDate")}
	type stepFn = func(context.Context, *aiJob) (bool, error)
	var steps []stepFn
	switch stage {
	case stageFirst:
		steps = []stepFn{s.aiLine, s.aiReplies, s.aiRecipe}
	case stageGist:
		steps = []stepFn{s.aiGist}
	default:
		steps = []stepFn{s.aiGist, s.aiReplies, s.aiLine, s.aiRecipe}
	}
	priority := compass.Later
	if t.GetDateTime("lastDate").Time().Before(calendar.Now().Add(-aiWindow)) {
		if stage != stageAll {
			turn.settled = true
			return turn, nil
		}
		steps, priority = []stepFn{s.aiGist, s.aiReplies, s.aiLine}, compass.Now
	}
	if srcs == nil {
		srcs = newAISources(s)
		defer srcs.close()
	}
	acc, err := s.app.FindRecordById("mail_accounts", t.GetString("account"))
	if err != nil {
		return aiTurn{settled: true}, nil
	}
	rows, err := s.threadMessages(threadID)
	if err != nil || len(rows) == 0 {
		return aiTurn{settled: err == nil}, err
	}
	turn.gists = len(rows) >= gistMin
	msgs := make([]*aiMsg, len(rows))
	info := s.aiMessageInfo(threadID)
	for i, r := range rows {
		in := info[r.ID]
		msgs[i] = &aiMsg{messageRow: r, Snippet: in.Snippet, cached: in.Cached, role: in.Role, s: s}
	}
	job := &aiJob{t: t, acc: acc, msgs: msgs, me: s.readerName(acc), priority: priority, srcs: srcs}
	changed := false
	for _, step := range steps {
		did, err := step(ctx, job)
		changed = changed || did
		if err != nil {
			if changed {
				s.pub.Threads(acc.Id, []string{threadID}, nil)
			}
			return turn, err
		}
	}
	if changed {
		s.pub.Threads(acc.Id, []string{threadID}, nil) // not s.notify: that would queue the thread again
	}
	turn.settled = !job.pending
	return turn, nil
}

// aiInfo is what the worker reads of a message besides its row: the snippet (the text of a mail whose body is not
// cached), whether the body is in the cache, and its folder's role.
type aiInfo struct {
	ID      string `db:"id"`
	Snippet string `db:"snippet"`
	Cached  bool   `db:"cached"`
	Role    string `db:"role"`
}

func (s *Service) aiMessageInfo(threadID string) map[string]aiInfo {
	var rows []aiInfo
	_ = s.app.DB().NewQuery(`SELECT m.id, COALESCE(m.snippet, '') AS snippet, EXISTS (SELECT 1 FROM mail_cache c WHERE c.message = m.id) AS cached,
		COALESCE((SELECT f.role FROM mail_folders f WHERE f.id = m.folder), '') AS role
		FROM mail_messages m WHERE m.thread = {:t}`).Bind(map[string]any{"t": threadID}).All(&rows)
	out := make(map[string]aiInfo, len(rows))
	for _, r := range rows {
		out[r.ID] = r
	}
	return out
}

// readerName is the name of an account's reader ("" for the Home mailbox, which has none).
func (s *Service) readerName(acc *core.Record) string {
	if owner := acc.GetString("owner"); owner != "" {
		if u, err := s.app.FindRecordById("users", owner); err == nil {
			return strings.TrimSpace(u.GetString("name"))
		}
	}
	return ""
}

// ask runs one task for a row at the job's priority: on an answer, keep(out) turns the output into what is stored
// (nil: nothing there); a 422 is "nothing there"; another failure of the mail's own is recorded for a retry (Compass
// being away is not, see unavailable), and a failure that stops the worker is returned.
func (s *Service) ask(ctx context.Context, j *aiJob, row aiRow, task string, input any, keep func(raw []byte) (any, error)) (bool, error) {
	prev, had := s.aiGet(row.Key)
	now := time.Now()
	if aiDone(prev, had, row.Version, now) {
		return false, nil
	}
	fail := func() error {
		j.pending = j.pending || prevTries(prev, had, row.Version)+1 < aiMaxTries
		return s.aiFail(row, prev, had, now)
	}
	timeout := aiLaterTimeout
	if j.priority == compass.Now {
		timeout = aiNowTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res, err := s.ai.Text(cctx, task, input, j.priority)
	if err != nil {
		var ce *compass.Error
		if errors.As(err, &ce) && ce.Status == http.StatusUnprocessableEntity {
			return false, s.aiPut(row, nil)
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if unavailable(err) {
			j.pending = true
		} else if ferr := fail(); ferr != nil {
			return false, ferr
		}
		if stop(err) {
			return false, err
		}
		return false, nil
	}
	out, err := keep(res.Output)
	if err != nil {
		return false, fail()
	}
	row.Model = res.Model
	return out != nil, s.aiPut(row, out)
}

// prevTries is how many times a row's version has failed so far.
func prevTries(prev aiRow, had bool, version string) int {
	if had && prev.Version == version && prev.State == aiFailed {
		return prev.Tries
	}
	return 0
}

func fromLine(m *aiMsg, me string) string {
	name := m.FromName
	if m.Own && me != "" {
		name = me // Compass calls the reader "you" when the sender's name is theirs
	}
	if name == "" {
		return m.FromAddr
	}
	return name + " <" + m.FromAddr + ">"
}

func sentOf(m *aiMsg) string {
	if t, err := time.Parse("2006-01-02 15:04:05.000Z", m.Date); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	return m.Date
}

// gistVersion is the form of the gist Harbour asks for, part of a gist row's version: v2 is two or three sentences
// (Compass thread_gist 4), so a one-line gist of v1 is made again.
const gistVersion = "gist-v2"

// gistVersionOf is the version of a thread's gist: the form and the thread's messages.
func gistVersionOf(ids []string) string { return shortHash(append([]string{gistVersion}, ids...)...) }

// aiGist makes the gist of a thread of four or more mails, for the thread's current messages.
func (s *Service) aiGist(ctx context.Context, j *aiJob) (bool, error) {
	t, msgs, me := j.t, j.msgs, j.me
	if len(msgs) < gistMin || !msgs[len(msgs)-1].cached || !j.can(ctx, s, "gist") {
		return false, nil
	}
	ids := make([]string, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	row := aiRow{Key: "gist:" + t.Id, Kind: "gist", Thread: t.Id, Version: gistVersionOf(ids)}
	if j.done(s, row.Key, row.Version) {
		return false, nil
	}
	type one struct {
		From string `json:"from"`
		Sent string `json:"sent"`
		Text string `json:"text"`
	}
	in := make([]one, 0, len(msgs))
	for _, m := range msgs {
		text := m.body()
		if text == "" {
			text = m.Snippet
		}
		in = append(in, one{From: fromLine(m, me), Sent: sentOf(m), Text: text})
	}
	return s.ask(ctx, j, row, "thread_gist", map[string]any{"messages": in, "me": me}, func(raw []byte) (any, error) {
		var out struct {
			Gist string `json:"gist"`
		}
		if err := jsonOut(raw, &out); err != nil {
			return nil, err
		}
		if g := strings.TrimSpace(out.Gist); g != "" {
			return AIText{Text: g}, nil
		}
		return nil, nil
	})
}

func jsonOut(raw []byte, out any) error { return json.Unmarshal(raw, out) }

// updatesBody makes sure the body of an Updates thread's newest mail is at hand: Updates are not fetched ahead, so it
// is fetched here (and so cached), over the run's connection, unless it is bigger than fetch-ahead would fetch. ok is
// false when there is no body to read (too big, or the fetch failed: the error is the fetch's, ctx's when it ended).
func (j *aiJob) updatesBody(ctx context.Context, m *aiMsg) (bool, error) {
	if m.cached {
		return true, nil
	}
	rec, err := m.s.app.FindRecordById("mail_messages", m.ID)
	if err != nil || rec.GetInt("size") > fetchAheadMax {
		return false, nil
	}
	raw, err := j.srcs.fetch(ctx, rec)
	if err != nil {
		return false, err
	}
	m.cached, m.loaded = true, true
	if len(raw) <= maxExtractSize {
		m.text = bodyText(raw)
	}
	return true, nil
}

// wantsLine says whether the newest mail of a thread outside Updates gets a line: someone else's, in the cache, not in
// Spam or Trash, and with more text than the snippet shows.
func wantsLine(m *aiMsg) bool {
	return !m.Own && m.cached && !m.binned() && utf8.RuneCountInString(ownText(m.body())) >= lineMin
}

// aiLine writes what is in the newest mail of a thread. Under Updates every mail gets one and its body is fetched when
// needed (updatesBody; a mail too big gets no line); elsewhere wantsLine decides, and nothing is fetched for it. A fetch that fails is recorded on the row like a failed call: backoff, at most aiMaxTries.
func (s *Service) aiLine(ctx context.Context, j *aiJob) (bool, error) {
	t, msgs := j.t, j.msgs
	m := msgs[len(msgs)-1]
	updates := stored(t.GetString("chip")) == ChipUpdates
	if (!updates && (m.Own || !m.cached || m.binned())) || !j.can(ctx, s, "lines") {
		return false, nil
	}
	row := aiRow{Key: "line:" + t.Id, Kind: "line", Thread: t.Id, Message: m.ID, Version: t.GetString("lastDate")}
	prev, had := s.aiGet(row.Key)
	if j.done(s, row.Key, row.Version) || (!updates && !wantsLine(m)) {
		return false, nil
	}
	ok, err := j.updatesBody(ctx, m)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		j.pending = j.pending || prevTries(prev, had, row.Version)+1 < aiMaxTries
		return false, s.aiFail(row, prev, had, time.Now())
	}
	if !ok {
		return false, s.aiPut(row, nil)
	}
	return s.ask(ctx, j, row, "mail_line", map[string]any{"subject": m.Subject, "from": fromLine(m, ""), "text": m.body()}, func(raw []byte) (any, error) {
		var out struct {
			Line string `json:"line"`
		}
		if err := jsonOut(raw, &out); err != nil {
			return nil, err
		}
		if l := strings.TrimSpace(out.Line); l != "" {
			return AIText{Text: l}, nil
		}
		return nil, nil
	})
}

// requestRe finds a request without a question mark ("Laat je even weten of je kunt.", "Let me know by Friday.").
var requestRe = regexp.MustCompile(`(?i)\b(let (me|us) know|could you|can you|would you|will you|please|rsvp|laat (je |jij |u |het |even |me |ons )*weten|kun je|kan je|kunt u|wil je|wilt u|zou je|zou u|graag (je|jouw|uw) )`)

// mayAsk is the cheap test before quick replies are asked for: the mail's own text (quotes left out) holds a question
// or a request. Compass answers "nothing to reply to" when it is not the reader who is asked.
func mayAsk(m *aiMsg) bool {
	own := ownText(m.body())
	return m.asks() || AsksReader(own) || strings.Contains(own, "?") || requestRe.MatchString(own)
}

// aiReplies writes two or three short replies to the newest mail when someone else wrote it and it may ask the reader
// something (mayAsk). Not for Updates, Spam or Trash.
func (s *Service) aiReplies(ctx context.Context, j *aiJob) (bool, error) {
	t, me := j.t, j.me
	m := j.msgs[len(j.msgs)-1]
	if m.Own || !m.cached || m.Automated || m.binned() || stored(t.GetString("chip")) == ChipUpdates || !mayAsk(m) || !j.can(ctx, s, "replies") {
		return false, nil
	}
	row := aiRow{Key: "replies:" + m.ID, Kind: "replies", Thread: t.Id, Message: m.ID, Version: m.ID}
	if j.done(s, row.Key, row.Version) {
		return false, nil
	}
	return s.ask(ctx, j, row, "quick_replies", map[string]any{"subject": m.Subject, "from": fromLine(m, me), "text": m.body(), "me": me}, func(raw []byte) (any, error) {
		var out struct {
			Replies []string `json:"replies"`
		}
		if err := jsonOut(raw, &out); err != nil {
			return nil, err
		}
		replies := cleanReplies(out.Replies)
		if len(replies) == 0 {
			return nil, nil
		}
		return AIReplies{Replies: replies}, nil
	})
}

// cleanReplies keeps at most three non-empty, distinct replies.
func cleanReplies(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range in {
		r = strings.TrimSpace(r)
		k := strings.ToLower(r)
		if r == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, r)
		if len(out) == 3 {
			break
		}
	}
	return out
}

var (
	recipeWordRe = regexp.MustCompile(`(?i)\b(ingredients|ingrediënten|ingredienten|recipe|recept|zutaten|ingrédients)\b`)
	recipeStepRe = regexp.MustCompile(`(?i)\b(method|instructions|directions|preparation|bereiding|bereidingswijze|werkwijze|zubereitung|préparation)\b`)
	quantityRe   = regexp.MustCompile(`(?im)^\s*[-•*·]?\s*(\d+([.,/]\d+)?|½|¼|¾)\s*(g|gr|gram|grams|kg|ml|cl|dl|l|el|tl|eetlepels?|theelepels?|tbsp|tsp|cups?|oz|lb|stuks?|tenen|teentjes?|cloves?|blikjes?|cans?|snufje|pinch)?\b`)
)

// looksLikeRecipe is the cheap test before a recipe is asked for: a recipe word and either a method or a few lines
// that start with a quantity.
func looksLikeRecipe(text string) bool {
	if !recipeWordRe.MatchString(text) {
		return false
	}
	return recipeStepRe.MatchString(text) || len(quantityRe.FindAllStringIndex(text, 4)) >= 3
}

// aiRecipe reads a recipe out of the newest mail someone else wrote, when it looks like one (a mail that does not is
// noted as having none, so it is not read again). Under Updates its body is fetched as for the line (updatesBody), so
// a recipe newsletter is found with the lines switched off too.
func (s *Service) aiRecipe(ctx context.Context, j *aiJob) (bool, error) {
	t := j.t
	m := j.msgs[len(j.msgs)-1]
	updates := stored(t.GetString("chip")) == ChipUpdates
	if m.Own || m.binned() || (!m.cached && !updates) || !j.can(ctx, s, "recipe") {
		return false, nil
	}
	row := aiRow{Key: "recipe:" + m.ID, Kind: "recipe", Thread: t.Id, Message: m.ID, Version: m.ID}
	prev, had := s.aiGet(row.Key)
	if j.done(s, row.Key, row.Version) {
		return false, nil
	}
	ok, err := j.updatesBody(ctx, m)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		j.pending = j.pending || prevTries(prev, had, row.Version)+1 < aiMaxTries
		return false, s.aiFail(row, prev, had, time.Now())
	}
	if !ok || !looksLikeRecipe(m.Subject+"\n"+m.body()) {
		return false, s.aiPut(row, nil)
	}
	return s.ask(ctx, j, row, "recipe", map[string]any{"text": m.body()}, func(raw []byte) (any, error) {
		var out AIRecipe
		if err := jsonOut(raw, &out); err != nil {
			return nil, err
		}
		out.Title = strings.TrimSpace(out.Title)
		if out.Title == "" || len(out.Ingredients) == 0 {
			return nil, nil
		}
		if len([]rune(out.Title)) > 200 { // a dinner's dish holds 200 characters
			out.Title = string([]rune(out.Title)[:200])
		}
		return out, nil
	})
}

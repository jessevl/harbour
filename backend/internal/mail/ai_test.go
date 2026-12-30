// @file ai_test.go
// @description Tests of the Compass features in mail against a fake Compass: a thread of four mails gets a gist
// for its current messages and a new mail makes a new one; an Updates mail gets its line on the list; a mail that asks
// gets quick replies, a recipe mail its recipe (a 422 is "no recipe"); switched off, nothing shows; Compass busy pauses
// the worker for its Retry-After and costs the mail nothing, a mail's own failure is retried with backoff up to a cap;
// the rows are sealed; Harbour never asks for events.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"harbour/internal/compass"
	"harbour/internal/compass/compasstest"
)

const aiToken = "test-token"

func withCompass(t *testing.T, h *harness) *compasstest.Fake {
	t.Helper()
	f := compasstest.New(aiToken)
	t.Cleanup(f.Close)
	f.Answer("thread_gist", func(in json.RawMessage) compasstest.Answer {
		var v struct {
			Messages []any `json:"messages"`
		}
		_ = json.Unmarshal(in, &v)
		return compasstest.Answer{Output: map[string]any{"gist": "Koos asks who drives; you answered. " + strings.Repeat("+", len(v.Messages))}}
	})
	f.Answer("mail_line", func(json.RawMessage) compasstest.Answer {
		return compasstest.Answer{Output: map[string]any{"line": "New opening hours and a December sale"}}
	})
	f.Answer("quick_replies", func(json.RawMessage) compasstest.Answer {
		return compasstest.Answer{Output: map[string]any{"replies": []string{"Yes, I can drive", "Sorry, not this week", "yes, i can drive"}}}
	})
	f.Answer("recipe", func(in json.RawMessage) compasstest.Answer {
		if !bytes.Contains(in, []byte("Ingredients")) {
			return compasstest.Answer{Status: http.StatusUnprocessableEntity, Code: "unsupported"}
		}
		return compasstest.Answer{Output: map[string]any{"title": "Pumpkin soup", "servings": 4, "ingredients": []string{"1 pumpkin", "1 onion"}, "steps": []string{"Cook", "Blend"}}}
	})
	h.svc.SetAI(compass.New(h.app, f.URL, aiToken))
	return f
}

func (h *harness) aiRows(kind string) []aiRow {
	var rows []aiRow
	if err := h.app.DB().NewQuery("SELECT " + aiCols + " FROM mail_ai WHERE kind = {:k}").Bind(map[string]any{"k": kind}).All(&rows); err != nil {
		h.t.Fatal(err)
	}
	return rows
}

func TestAIGistRepliesAndRecipe(t *testing.T) {
	h := newHarness(t, Config{})
	f := withCompass(t, h)
	now := time.Now()
	h.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Car pool", id: "c1@x", date: now.Add(-4 * time.Hour), body: "Who drives on Wednesday?"})
	h.deliver(mailSpec{from: "mila@example.com", fromName: "Mila", subject: "Re: Car pool", id: "c2@x", inReplyTo: "c1@x", refs: "c1@x", date: now.Add(-3 * time.Hour), body: "Not me."})
	h.deliver(mailSpec{from: "anna@example.com", fromName: "Anna", subject: "Re: Car pool", id: "c3@x", inReplyTo: "c2@x", refs: "c1@x c2@x", date: now.Add(-2 * time.Hour), body: "Nor me."})
	h.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Re: Car pool", id: "c4@x", inReplyTo: "c3@x", refs: "c1@x c2@x c3@x", date: now.Add(-1 * time.Hour), body: "Jelle, could you drive on Wednesday? Let me know."})
	h.deliver(mailSpec{from: "oma@example.com", fromName: "Oma", subject: "The soup", date: now.Add(-30 * time.Minute), body: "Here it is.\n\nIngredients\n1 pumpkin\n1 onion\n2 tbsp oil\n\nMethod\nCook and blend."})
	h.start()
	h.waitIndexed(5)

	thread := h.threadBySubject("Car pool")
	var d ThreadDetail
	h.eventually(20*time.Second, "the gist and the replies", func() bool {
		var err error
		d, err = h.svc.GetThread(h.person(h.jelle), thread.Id)
		return err == nil && d.AI != nil && d.AI.Gist != nil && d.AI.Replies != nil
	})
	if d.AI.Gist.Text != "Koos asks who drives; you answered. ++++" || d.AI.Gist.Model != "Fake-4B" {
		t.Errorf("gist = %+v", d.AI.Gist)
	}
	if got := d.AI.Replies.Replies; len(got) != 2 || got[0] != "Yes, I can drive" || d.AI.Replies.Message != d.Messages[len(d.Messages)-1].ID {
		t.Errorf("replies = %+v (a duplicate in other case is dropped)", d.AI.Replies)
	}
	var gin struct {
		Me       string `json:"me"`
		Messages []struct{ From, Text string }
	}
	_ = json.Unmarshal(f.Inputs("thread_gist")[0], &gin)
	if len(gin.Messages) != 4 || gin.Me != h.jelle.GetString("name") || !strings.Contains(gin.Messages[3].Text, "could you drive") {
		t.Errorf("gist input = %+v", gin)
	}

	soup := h.threadBySubject("The soup")
	h.eventually(20*time.Second, "the recipe", func() bool {
		sd, err := h.svc.GetThread(h.person(h.jelle), soup.Id)
		return err == nil && sd.AI != nil && sd.AI.Recipe != nil && sd.AI.Recipe.Title == "Pumpkin soup" && len(sd.AI.Recipe.Ingredients) == 2
	})
	if f.Calls("recipe") != 1 {
		t.Errorf("recipe asked %d times; only the soup looks like one", f.Calls("recipe"))
	}

	// The rows are sealed: no machine text in the database in the clear.
	for _, r := range h.aiRows("gist") {
		if bytes.Contains(r.Output, []byte("Koos asks")) {
			t.Error("the gist is stored in the clear")
		}
	}

	// A new mail makes a new gist; the old one is not shown meanwhile.
	calls := f.Calls("thread_gist")
	h.deliver(mailSpec{from: "anna@example.com", fromName: "Anna", subject: "Re: Car pool", id: "c5@x", inReplyTo: "c4@x", refs: "c1@x c2@x c3@x c4@x", date: now.Add(-10 * time.Minute), body: "I can after all."})
	h.eventually(20*time.Second, "a new gist", func() bool { return f.Calls("thread_gist") > calls })
	h.eventually(20*time.Second, "the new gist shown", func() bool {
		d, err := h.svc.GetThread(h.person(h.jelle), thread.Id)
		return err == nil && d.AI != nil && d.AI.Gist != nil && strings.HasSuffix(d.AI.Gist.Text, "+++++")
	})
}

func TestAISwitchesHideWhatIsStored(t *testing.T) {
	h := newHarness(t, Config{})
	withCompass(t, h)
	now := time.Now()
	h.deliver(mailSpec{from: "oma@example.com", fromName: "Oma", subject: "The soup", date: now.Add(-30 * time.Minute), body: "Ingredients\n1 pumpkin\n1 onion\n2 tbsp oil\nMethod\nCook."})
	h.start()
	h.waitIndexed(1)
	soup := h.threadBySubject("The soup")
	h.eventually(20*time.Second, "the recipe", func() bool {
		d, err := h.svc.GetThread(h.person(h.jelle), soup.Id)
		return err == nil && d.AI != nil && d.AI.Recipe != nil
	})
	if err := h.svc.AI().Save(compass.Patch{Switches: map[string]bool{"recipe": false}}); err != nil {
		t.Fatal(err)
	}
	if d, _ := h.svc.GetThread(h.person(h.jelle), soup.Id); d.AI != nil {
		t.Errorf("switched off, the recipe still shows: %+v", d.AI)
	}
}

func TestAIUpdatesLine(t *testing.T) {
	h := newHarness(t, Config{})
	f := withCompass(t, h)
	h.deliver(mailSpec{from: "news@shop.example", fromName: "Shop", subject: "December news", date: time.Now().Add(-time.Hour), headers: map[string]string{"List-Id": "<news.shop.example>", "List-Unsubscribe": "<mailto:u@shop.example>"}, body: "We open longer in December, and there is a sale."})
	h.start()
	h.waitIndexed(1)
	th := h.threadBySubject("December news")
	if stored(th.GetString("chip")) != ChipUpdates {
		t.Fatalf("chip = %q", th.GetString("chip"))
	}
	h.eventually(20*time.Second, "the line on the list", func() bool {
		l, err := h.svc.ListBox(h.person(h.jelle), "inbox", listOpts{chip: ChipUpdates, limit: 20})
		return err == nil && len(l.Threads) == 1 && l.Threads[0].AILine != nil && l.Threads[0].AILine.Text == "New opening hours and a December sale"
	})
	if f.Calls("quick_replies") != 0 {
		t.Error("Updates get no quick replies")
	}
	if d, err := h.svc.GetThread(h.person(h.jelle), th.Id); err != nil || d.Thread.AILine == nil || d.Thread.AILine.Model == "" {
		t.Errorf("the opened mail has no line: %+v, %v", d.Thread.AILine, err)
	}
}

func TestAILineInTheInboxOnlyForALongerMail(t *testing.T) {
	h := newHarness(t, Config{})
	long := strings.Repeat("The swimming lessons move to another pool after the holidays. ", 6)
	h.deliver(mailSpec{from: "anna@example.com", fromName: "Anna", subject: "Long", date: time.Now().Add(-time.Hour), body: long})
	h.deliver(mailSpec{from: "anna@example.com", fromName: "Anna", subject: "Short", date: time.Now().Add(-2 * time.Hour), body: "See you there."})
	h.deliver(mailSpec{from: "anna@example.com", fromName: "Anna", subject: "Quote", date: time.Now().Add(-3 * time.Hour), body: "Fine.\n\nOn Mon 2 Nov 2026 at 07:21, Jelle wrote:\n> " + long})
	h.start()
	h.waitIndexed(3)
	h.eventually(10*time.Second, "bodies in the cache", func() bool { return h.count("mail_cache") == 3 })
	f := withCompass(t, h) // the worker is not running: the test turns it by hand
	h.svc.aiw.sweepRecent()
	h.svc.aiw.drain(context.Background())
	if f.Calls("mail_line") != 1 {
		t.Errorf("mail_line asked %d times, want once, for the long mail", f.Calls("mail_line"))
	}
	l, err := h.svc.ListBox(h.person(h.jelle), "inbox", listOpts{chip: ChipInbox, limit: 20})
	if err != nil || len(l.Threads) != 3 {
		t.Fatalf("inbox = %+v, %v", l.Threads, err)
	}
	for _, th := range l.Threads {
		if got := th.AILine != nil; got != (th.Subject == "Long") {
			t.Errorf("%s has a line: %v", th.Subject, got)
		}
	}
}

func TestAICompassBusyPausesTheWorker(t *testing.T) {
	h := newHarness(t, Config{})
	f := withCompass(t, h)
	f.Answer("quick_replies", func(json.RawMessage) compasstest.Answer {
		return compasstest.Answer{Status: http.StatusServiceUnavailable, Code: "busy", RetryAfter: 600}
	})
	h.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Question", date: time.Now().Add(-time.Hour), body: "Could you send me the photos? Let me know."})
	h.start()
	h.waitIndexed(1)
	th := h.threadBySubject("Question")
	h.eventually(20*time.Second, "a busy answer", func() bool { return f.Calls("quick_replies") > 0 && h.svc.aiw.pauseLeft() > 0 })
	if left := h.svc.aiw.pauseLeft(); left < 9*time.Minute {
		t.Errorf("paused %v; Compass asked for 10 minutes", left)
	}
	// Busy is Compass's state, not the mail's: nothing is recorded against it.
	if rows := h.aiRows("replies"); len(rows) != 0 {
		t.Errorf("rows = %+v", rows)
	}
	// Opening the thread meanwhile queues it but asks nothing.
	calls := f.Calls("quick_replies")
	if _, err := h.svc.GetThread(h.person(h.jelle), th.Id); err != nil {
		t.Errorf("opening mail fails with Compass busy: %v", err)
	}
	h.svc.aiw.drain(context.Background())
	if f.Calls("quick_replies") != calls {
		t.Error("Compass was asked again during its Retry-After")
	}
	// A change in Settings ends the pause.
	h.svc.aiw.settingsChanged()
	if h.svc.aiw.pauseLeft() != 0 {
		t.Error("the pause outlived a change of settings")
	}
}

func TestAIFailureOfAMailIsRetriedWithBackoffAndACap(t *testing.T) {
	h := newHarness(t, Config{})
	f := withCompass(t, h)
	f.Answer("quick_replies", func(json.RawMessage) compasstest.Answer {
		return compasstest.Answer{Status: http.StatusInternalServerError, Code: "internal"}
	})
	h.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Question", date: time.Now().Add(-time.Hour), body: "Could you send me the photos? Let me know."})
	h.start()
	h.waitIndexed(1)
	th := h.threadBySubject("Question")
	var rows []aiRow
	h.eventually(20*time.Second, "a failed row", func() bool {
		rows = h.aiRows("replies")
		return len(rows) == 1
	})
	if rows[0].State != aiFailed || rows[0].RetryAt <= time.Now().Unix() || rows[0].Tries != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	// Not yet due: not asked.
	calls := f.Calls("quick_replies")
	turn, err := h.svc.aiThread(context.Background(), th.Id, stageFirst, nil)
	if err != nil {
		t.Fatal(err)
	}
	if turn.settled {
		t.Error("a thread waiting for a retry is settled, so the sweep would leave it")
	}
	if f.Calls("quick_replies") != calls {
		t.Error("asked before the retry was due")
	}
	// Due again, but tried aiMaxTries times: left until the mail changes.
	r := rows[0]
	r.RetryAt, r.Tries = 0, aiMaxTries
	if !aiDone(r, true, r.Version, time.Now()) {
		t.Error("a piece that failed aiMaxTries times is asked again")
	}
	r.Tries = aiMaxTries - 1
	if aiDone(r, true, r.Version, time.Now()) {
		t.Error("a due piece under the cap is not asked again")
	}
}

func TestAIUnavailableIsNotTheMailsFault(t *testing.T) {
	for err, want := range map[error]bool{
		compass.ErrOff: true,
		&compass.Error{Status: http.StatusServiceUnavailable, Code: "busy"}:     true,
		&compass.Error{Status: http.StatusUnauthorized}:                         true,
		&compass.Error{Status: http.StatusInternalServerError}:                  false,
		&url.Error{Op: "Post", URL: "x", Err: errors.New("connection refused")}: true,
		&url.Error{Op: "Post", URL: "x", Err: context.DeadlineExceeded}:         false, // a timeout counts against the mail
	} {
		if got := unavailable(err); got != want {
			t.Errorf("unavailable(%v) = %v, want %v", err, got, want)
		}
	}
}

func TestAINothingWithoutCompass(t *testing.T) {
	h := newHarness(t, Config{})
	h.svc.SetAI(compass.New(h.app, "", ""))
	h.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Question", date: time.Now().Add(-time.Hour), body: "Could you drive? Let me know."})
	h.start()
	h.waitIndexed(1)
	th := h.threadBySubject("Question")
	d, err := h.svc.GetThread(h.person(h.jelle), th.Id)
	if err != nil || d.AI != nil {
		t.Errorf("detail = %+v, %v", d.AI, err)
	}
	if h.count("mail_ai") != 0 {
		t.Error("rows without Compass")
	}
}

// What a person sees soonest comes first: the Updates lines and quick replies of every queued thread before any gist,
// a mail that asks without "you?" gets replies, Harbour never asks for events, and a second sweep queues nothing that
// is already made.
func TestAIFirstStageBeforeGistsAndSweepsDoNotRepeat(t *testing.T) {
	h := newHarness(t, Config{})
	now := time.Now()
	for i, id := range []string{"p1@x", "p2@x", "p3@x", "p4@x"} {
		spec := mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Re: Car pool", id: id, date: now.Add(time.Duration(i-10) * time.Hour), body: "Fine."}
		if i == 0 {
			spec.subject, spec.body = "Car pool", "Who drives on Wednesday?"
		} else {
			spec.inReplyTo, spec.refs = []string{"p1@x", "p2@x", "p3@x"}[i-1], "p1@x"
		}
		h.deliver(spec)
	}
	// Newer than the car pool: a Dutch request without a question mark or "you?", and two Updates.
	h.deliver(mailSpec{from: "anna@example.com", fromName: "Anna", subject: "Zaterdag", date: now.Add(-2 * time.Hour), body: "Laat even weten of jullie zaterdag komen eten."})
	for i, subject := range []string{"Week news", "Opening hours"} {
		h.deliver(mailSpec{from: "news@shop.example", fromName: "Shop", subject: subject, date: now.Add(time.Duration(-3-i) * time.Hour), headers: map[string]string{"List-Id": "<news.shop.example>"}, body: "We open longer in December."})
	}
	h.start()
	h.waitIndexed(7)
	h.eventually(10*time.Second, "bodies in the cache", func() bool { return h.count("mail_cache") >= 5 })
	f := withCompass(t, h) // the worker is not running: the test turns it by hand
	h.svc.aiw.sweepRecent()
	h.svc.aiw.drain(context.Background())
	order := f.Order()
	if len(order) == 0 || order[len(order)-1] != "thread_gist" || f.Calls("thread_gist") != 1 || f.Calls("mail_line") != 2 || f.Calls("quick_replies") != 1 {
		t.Errorf("calls in order %v: one gist, after every line and reply", order)
	}
	var in struct{ Text string }
	_ = json.Unmarshal(f.Inputs("quick_replies")[0], &in)
	if !strings.Contains(in.Text, "Laat even weten") {
		t.Errorf("the first replies were for %q, not the newest mail that asks", in.Text)
	}
	calls := len(order)
	h.svc.aiw.sweepRecent()
	if n := h.svc.aiw.aiQueued(); n != 0 {
		t.Errorf("a second sweep queued %d threads that are done", n)
	}
	h.svc.aiw.drain(context.Background())
	if len(f.Order()) != calls {
		t.Errorf("a second sweep asked Compass again: %v", f.Order()[calls:])
	}
	// A new mail in a thread queues it again, at the next sweep too.
	h.deliver(mailSpec{from: "news@shop.example", fromName: "Shop", subject: "Week news", date: now.Add(-time.Hour), headers: map[string]string{"List-Id": "<news.shop.example>"}, body: "Now open on Sundays."})
	h.eventually(10*time.Second, "the new mail indexed", func() bool { return h.count("mail_messages") == 8 })
	h.svc.aiw.sweepRecent()
	h.svc.aiw.drain(context.Background())
	if got := f.Order()[calls:]; len(got) != 1 || got[0] != "mail_line" {
		t.Errorf("after a new Updates mail: %v, want one new line", got)
	}
}

// A mail that arrives goes ahead of the sweep's older threads; an opened thread goes ahead of everything.
func TestAIQueueNewestFirstOpenedFirstOfAll(t *testing.T) {
	h := newHarness(t, Config{})
	withCompass(t, h)
	w := h.svc.aiw
	w.queue("old", "2026-11-02 08:00:00.000Z", false)
	w.queue("older", "2026-11-01 08:00:00.000Z", false)
	w.queue("new", "2026-11-09 08:00:00.000Z", false)
	w.queue("opened", "2026-10-01 08:00:00.000Z", true)
	w.queue("newer", "2026-11-10 08:00:00.000Z", false)
	var got []string
	for {
		t, _, ok := w.next()
		if !ok {
			break
		}
		got = append(got, t)
	}
	if strings.Join(got, " ") != "opened newer new old older" {
		t.Errorf("order %v", got)
	}
}

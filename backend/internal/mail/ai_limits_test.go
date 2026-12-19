// @file ai_limits_test.go
// @description Tests of the bounds of the Compass worker: Updates bodies are fetched over one connection per
// run, never above fetch-ahead's size cap, and a fetch that fails is recorded with backoff; an older thread gets its
// gist only when opened, at `now`; Spam and Trash get no quick replies and no recipe; emptying the mail cache empties
// `mail_ai`, and rows of gone threads are removed with Compass off.
package mail

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/compass"
	"harbour/internal/mailsrc"
)

// fetchLog wraps the harness's IMAP dialer: it records which connection fetched which message and can fail fetches.
type fetchLog struct {
	mu   sync.Mutex
	by   map[string]*loggedSource
	fail bool
}

type loggedSource struct {
	mailsrc.Source
	log *fetchLog
}

func (s *loggedSource) Fetch(ctx context.Context, fo mailsrc.Folder, id string) ([]byte, error) {
	s.log.mu.Lock()
	fail := s.log.fail
	s.log.by[id] = s
	s.log.mu.Unlock()
	if fail {
		return nil, errors.New("connection reset")
	}
	return s.Source.Fetch(ctx, fo, id)
}

func (h *harness) logFetches() *fetchLog {
	l := &fetchLog{by: map[string]*loggedSource{}}
	dial := h.svc.deps.Dial.IMAP
	h.svc.deps.Dial.IMAP = func(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
		src, err := dial(ctx, a)
		if err != nil {
			return nil, err
		}
		return &loggedSource{Source: src, log: l}, nil
	}
	return l
}

func updates(subject, list string) mailSpec {
	return mailSpec{from: "news@" + list, fromName: "Shop", subject: subject, date: time.Now().Add(-time.Hour),
		headers: map[string]string{"List-Id": "<news." + list + ">", "List-Unsubscribe": "<mailto:u@" + list + ">"}, body: "We open longer in December."}
}

func TestAIUpdatesLinesFetchOverOneConnectionWithinTheCap(t *testing.T) {
	h := newHarness(t, Config{})
	log := h.logFetches()
	h.deliver(updates("Shop one", "one.example"))
	h.deliver(updates("Shop two", "two.example"))
	h.deliver(updates("Shop big", "big.example"))
	h.deliver(updates("Shop away", "away.example"))
	h.start()
	h.waitIndexed(4)
	h.waitFirstSync()      // it queues a line for each thread it announces: "Shop away" would be asked about too
	f := withCompass(t, h) // after start: the worker does not run, the test drives it
	big := h.message("Shop big")
	if _, err := h.app.DB().NewQuery("UPDATE mail_messages SET size = {:s} WHERE id = {:id}").Bind(dbx.Params{"s": fetchAheadMax + 1, "id": big.Id}).Execute(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Shop one", "Shop two", "Shop big"} {
		h.svc.aiw.add(h.threadBySubject(s).Id, false)
	}
	h.svc.aiw.drain(context.Background())
	if f.Calls("mail_line") != 2 {
		t.Errorf("mail_line asked %d times, want 2 (not for the big one)", f.Calls("mail_line"))
	}
	one, two := h.message("Shop one").GetString("providerId"), h.message("Shop two").GetString("providerId")
	log.mu.Lock()
	same, fetchedBig := log.by[one] != nil && log.by[one] == log.by[two], log.by[big.GetString("providerId")] != nil
	log.mu.Unlock()
	if !same {
		t.Error("the run opened a connection per mail")
	}
	if fetchedBig {
		t.Error("a mail above fetch-ahead's cap was fetched for its line")
	}
	if r, ok := h.svc.aiGet("line:" + h.threadBySubject("Shop big").Id); !ok || r.State != aiNone {
		t.Errorf("the big mail's row = %+v, %v", r, ok)
	}

	// A fetch that fails is recorded: not asked again before its retry, and no Compass call.
	log.mu.Lock()
	log.fail = true
	log.mu.Unlock()
	away := h.threadBySubject("Shop away")
	if _, err := h.svc.aiThread(context.Background(), away.Id, stageFirst, nil); err != nil {
		t.Fatal(err)
	}
	r, ok := h.svc.aiGet("line:" + away.Id)
	if !ok || r.State != aiFailed || r.Tries != 1 || r.RetryAt <= time.Now().Unix() || f.Calls("mail_line") != 2 {
		t.Errorf("a failed fetch = %+v, %v (%d calls)", r, ok, f.Calls("mail_line"))
	}
}

func TestAIOlderThreadGetsItsGistWhenOpened(t *testing.T) {
	h := newHarness(t, Config{})
	old := time.Now().Add(-20 * 24 * time.Hour)
	h.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Old pool", id: "o1@x", date: old, body: "Who drives?"})
	for i, id := range []string{"o2@x", "o3@x", "o4@x"} {
		prev := []string{"o1@x", "o2@x", "o3@x"}[i]
		h.deliver(mailSpec{from: "anna@example.com", fromName: "Anna", subject: "Re: Old pool", id: id, inReplyTo: prev, refs: "o1@x", date: old.Add(time.Duration(i+1) * time.Hour), body: "Not me."})
	}
	h.start()
	h.waitIndexed(4)
	// The gist needs the newest body in the cache; fetch-ahead fills it after indexing, later on a slow runner.
	h.eventually(10*time.Second, "bodies in the cache", func() bool { return h.count("mail_cache") == 4 })
	f := withCompass(t, h)
	th := h.threadBySubject("Old pool")
	if _, err := h.svc.aiThread(context.Background(), th.Id, stageGist, nil); err != nil || f.Calls("thread_gist") != 0 {
		t.Fatalf("an older thread nobody opened was asked about: %v, %d", err, f.Calls("thread_gist"))
	}
	if _, err := h.svc.aiThread(context.Background(), th.Id, stageAll, nil); err != nil {
		t.Fatal(err)
	}
	if p := f.Priorities("thread_gist"); len(p) != 1 || p[0] != compass.Now {
		t.Errorf("gist priorities = %v, want one at now", p)
	}
	if d, err := h.svc.GetThread(h.person(h.jelle), th.Id); err != nil || d.AI == nil || d.AI.Gist == nil {
		t.Errorf("the gist is not kept: %+v, %v", d.AI, err)
	}
}

func TestAINoRepliesOrRecipeInSpamOrTrash(t *testing.T) {
	for _, role := range []string{mailsrc.RoleJunk, mailsrc.RoleTrash} {
		t.Run(role, func(t *testing.T) {
			h := newHarness(t, Config{})
			h.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Question", date: time.Now().Add(-time.Hour), body: "Could you drive on Friday 13 November at 9:00? Let me know.\n\nIngredients\n1 pumpkin\n1 onion\n2 tbsp oil\nMethod\nCook."})
			h.start()
			h.waitIndexed(1)
			f := withCompass(t, h)
			msg := h.message("Question")
			if _, err := h.app.DB().NewQuery("UPDATE mail_folders SET role = {:r} WHERE id = {:id}").Bind(dbx.Params{"r": role, "id": msg.GetString("folder")}).Execute(); err != nil {
				t.Fatal(err)
			}
			if _, err := h.svc.aiThread(context.Background(), msg.GetString("thread"), stageAll, nil); err != nil {
				t.Fatal(err)
			}
			if f.Calls("quick_replies") != 0 || f.Calls("recipe") != 0 {
				t.Errorf("asked %d replies, %d recipes", f.Calls("quick_replies"), f.Calls("recipe"))
			}
		})
	}
}

func TestAIRowsGoWithTheCacheAndWithTheirThread(t *testing.T) {
	h := newHarness(t, Config{})
	h.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Question", date: time.Now().Add(-time.Hour), body: "Hello."})
	h.start()
	h.waitIndexed(1)
	h.svc.SetAI(compass.New(h.app, "", "")) // Compass off
	th := h.threadBySubject("Question")
	for _, r := range []aiRow{{Key: "gist:" + th.Id, Kind: "gist", Thread: th.Id}, {Key: "gist:gone", Kind: "gist", Thread: "gone"}} {
		if err := h.svc.aiPut(r, AIText{Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	h.svc.aiw.sweepRecent()
	if h.count("mail_ai") != 1 {
		t.Errorf("with Compass off the row of a gone thread stays: %d rows", h.count("mail_ai"))
	}
	if err := h.svc.emptyCache(); err != nil {
		t.Fatal(err)
	}
	if h.count("mail_ai") != 0 {
		t.Errorf("emptying the mail cache left %d AI rows", h.count("mail_ai"))
	}
}

func TestMayAsk(t *testing.T) {
	for text, want := range map[string]bool{
		"Could you drive on Wednesday?":                            true,
		"Wie neemt de taart mee?":                                  true, // a question without "you"
		"Laat even weten of jullie zaterdag komen eten.":           true,
		"Let me know by Friday.":                                   true,
		"Kunt u het formulier ondertekend terugsturen.":            true,
		"The match is at ten. See you there!":                      false,
		"Thanks!\n\nOn Monday Koos wrote:\n> Can you drive?":       false, // the question is quoted
		"Hierbij de foto's van zaterdag.\n> Heb je de foto's nog?": false,
	} {
		m := &aiMsg{loaded: true, text: text}
		if got := mayAsk(m); got != want {
			t.Errorf("mayAsk(%q) = %v, want %v", text, got, want)
		}
	}
}

// A recipe newsletter under Updates is found with the lines switched off: its body is fetched for the recipe.
func TestAIRecipeUnderUpdates(t *testing.T) {
	h := newHarness(t, Config{})
	h.deliver(mailSpec{from: "news@recipes.example", fromName: "Recipes", subject: "This week's soup", date: time.Now().Add(-time.Hour),
		headers: map[string]string{"List-Id": "<recipes.example>"}, body: "Pumpkin soup\n\nIngredients\n1 pumpkin\n1 onion\n2 tbsp oil\n\nMethod\nCook and blend."})
	h.start()
	h.waitIndexed(1)
	f := withCompass(t, h)
	if err := h.svc.AI().Save(compass.Patch{Switches: map[string]bool{"lines": false}}); err != nil {
		t.Fatal(err)
	}
	th := h.threadBySubject("This week's soup")
	if stored(th.GetString("chip")) != ChipUpdates {
		t.Fatalf("chip = %q", th.GetString("chip"))
	}
	if _, err := h.svc.aiThread(context.Background(), th.Id, stageFirst, nil); err != nil {
		t.Fatal(err)
	}
	if f.Calls("recipe") != 1 || f.Calls("mail_line") != 0 {
		t.Errorf("%d recipe calls, %d line calls", f.Calls("recipe"), f.Calls("mail_line"))
	}
	if d, err := h.svc.GetThread(h.person(h.jelle), th.Id); err != nil || d.AI == nil || d.AI.Recipe == nil {
		t.Errorf("no recipe on the newsletter: %+v, %v", d.AI, err)
	}
}

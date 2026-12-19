// @file realtime.go
// @description Realtime for mail (docs/api/mail.md, "Realtime"): topic `mail/<account id>` for an account's people. A message names threads, a state and the new versions of drafts (ids and numbers), never a subject or a body, and at most one message per account goes out every 250 ms.
// Used by: index.go (after a batch is indexed), worker.go (state and progress), actions.go (after a thread action).
//
// What a message says is the same for every viewer; who receives it is the account's people (adults only), so a kid
// subscribed to the topic receives nothing.
package mail

import (
	"log"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/realtime"
)

// foldDelay is how long changes are gathered into one message.
const foldDelay = 250 * time.Millisecond

// emitFunc delivers one message to the viewers visible accepts.
type emitFunc func(topic string, visible func(viewer *core.Record) bool, data any)

type pending struct {
	threads, removed map[string]bool
	state            string
	progress         *Progress
	flags            map[string]bool // "drafts" and "outbox": the pane's Drafts and Scheduled should reload
	drafts           map[string]int  // draft id -> its newest version, 0 once it is gone
	timer            *time.Timer
}

// publisher folds changes per topic and emits them.
type publisher struct {
	app  core.App
	emit emitFunc

	mu      sync.Mutex
	waiting map[string]*pending // keyed by topic
	owners  map[string]string   // account id -> owner ("" for the Home mailbox)
	closed  bool
	runMu   sync.RWMutex // held (read) while a message is built and emitted, so stop can wait for it
}

func newPublisher(app core.App) *publisher {
	p := &publisher{app: app, waiting: map[string]*pending{}, owners: map[string]string{}}
	p.emit = func(topic string, visible func(*core.Record) bool, data any) {
		realtime.Publish(app, topic, func(viewer *core.Record) (any, bool) {
			if !visible(viewer) {
				return nil, false
			}
			return data, true
		})
	}
	return p
}

// adult reports whether the viewer is an adult.
func adult(viewer *core.Record) bool { return viewer.GetString("role") == "adult" }

// accountVisible reports whether the viewer may read the account's mail.
func (p *publisher) accountVisible(account string) func(*core.Record) bool {
	owner, ok := p.ownerOf(account)
	return func(v *core.Record) bool { return ok && adult(v) && (owner == "" || owner == v.Id) }
}

func (p *publisher) ownerOf(account string) (string, bool) {
	p.mu.Lock()
	owner, ok := p.owners[account]
	p.mu.Unlock()
	if ok {
		return owner, true
	}
	rec, err := p.app.FindRecordById("mail_accounts", account)
	if err != nil {
		return "", false
	}
	p.mu.Lock()
	p.owners[account] = rec.GetString("owner")
	p.mu.Unlock()
	return rec.GetString("owner"), true
}

// forget drops what is known about an account (it was deleted or changed hands).
func (p *publisher) forget(account string) {
	p.mu.Lock()
	delete(p.owners, account)
	p.mu.Unlock()
}

func (p *publisher) add(topic string, threads, removed []string, state string, progress *Progress) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	w := p.waiting[topic]
	if w == nil {
		w = &pending{threads: map[string]bool{}, removed: map[string]bool{}}
		p.waiting[topic] = w
		w.timer = time.AfterFunc(foldDelay, func() { p.flushTopic(topic) })
	}
	for _, id := range threads {
		delete(w.removed, id)
		w.threads[id] = true
	}
	for _, id := range removed {
		delete(w.threads, id)
		w.removed[id] = true
	}
	if state != "" {
		w.state, w.progress = state, progress
	}
}

// Threads announces changed and removed threads of an account.
func (p *publisher) Threads(account string, changed, removed []string) {
	if len(changed) == 0 && len(removed) == 0 {
		return
	}
	p.add("mail/"+account, changed, removed, "", nil)
}

// State announces the account's sync state (and progress while it indexes).
func (p *publisher) State(account, state string, progress *Progress) {
	p.add("mail/"+account, nil, nil, state, progress)
}

// Flag announces that an account's drafts or outbox changed (compose.md, "Realtime").
func (p *publisher) Flag(account, key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.flagLocked(account, key)
}

// flagLocked sets a flag on the account's waiting message and returns it (nil once the publisher stopped); p.mu is held.
func (p *publisher) flagLocked(account, key string) *pending {
	if p.closed {
		return nil
	}
	topic := "mail/" + account
	w := p.waiting[topic]
	if w == nil {
		w = &pending{threads: map[string]bool{}, removed: map[string]bool{}}
		p.waiting[topic] = w
		w.timer = time.AfterFunc(foldDelay, func() { p.flushTopic(topic) })
	}
	if w.flags == nil {
		w.flags = map[string]bool{}
	}
	w.flags[key] = true
	return w
}

// Draft announces a draft's new version (0: the draft is gone, sent or discarded); it also flags "drafts".
func (p *publisher) Draft(account, id string, version int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w := p.flagLocked(account, "drafts")
	if w == nil {
		return
	}
	if w.drafts == nil {
		w.drafts = map[string]int{}
	}
	w.drafts[id] = version
}

// Flush emits everything that waits, without waiting for the timers (tests call it).
func (p *publisher) Flush() {
	p.mu.Lock()
	topics := make([]string, 0, len(p.waiting))
	for t := range p.waiting {
		topics = append(topics, t)
	}
	p.mu.Unlock()
	slices.Sort(topics)
	for _, t := range topics {
		p.flushTopic(t)
	}
}

func (p *publisher) flushTopic(topic string) {
	p.runMu.RLock()
	defer p.runMu.RUnlock()
	if !p.app.IsBootstrapped() {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[mail] realtime message dropped: %v", r)
		}
	}()
	p.mu.Lock()
	w := p.waiting[topic]
	if p.closed {
		w = nil
	}
	delete(p.waiting, topic)
	p.mu.Unlock()
	if w == nil {
		return
	}
	w.timer.Stop()
	threads, removed := keysOf(w.threads), keysOf(w.removed)
	account := topic[len("mail/"):]
	msg := map[string]any{"account": account, "threads": threads, "removed": removed}
	for k := range w.flags {
		msg[k] = true
	}
	if len(w.drafts) > 0 {
		msg["draftVersions"] = w.drafts
	}
	if w.state != "" {
		msg["state"] = w.state
		if w.progress != nil {
			msg["progress"] = w.progress
		}
	}
	p.emit(topic, p.accountVisible(account), msg)
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// SetEmitter replaces the delivery of realtime messages; tests use it to observe what would be sent.
func (s *Service) SetEmitter(fn func(topic string, data any, visible func(viewer *core.Record) bool)) {
	s.pub.emit = func(topic string, visible func(*core.Record) bool, data any) { fn(topic, data, visible) }
}

// FlushRealtime emits waiting realtime messages at once (tests).
func (s *Service) FlushRealtime() { s.pub.Flush() }

// notify announces changed and removed threads of an account.
func (s *Service) notify(account string, changed, removed []string) {
	s.pub.Threads(account, changed, removed)
	if s.aiw != nil { // new mail, a move under Updates, findings settled: Compass may have something to write (ai.go)
		for _, t := range changed {
			s.aiw.add(t, false)
		}
	}
}

// stop drops what waits and ignores later changes (the app is shutting down).
func (p *publisher) stop() {
	p.mu.Lock()
	p.closed = true
	for t, w := range p.waiting {
		w.timer.Stop()
		delete(p.waiting, t)
	}
	p.mu.Unlock()
	p.runMu.Lock() // waits for a flush that is already running
	p.runMu.Unlock()
}

// reopen lets a publisher that was stopped publish again (a server that serves again after a restart).
func (p *publisher) reopen() {
	p.mu.Lock()
	p.closed = false
	p.mu.Unlock()
}

// announce tells an account's people that its drafts or outbox changed.
func (s *Service) announce(account, kind string) { s.pub.Flag(account, kind) }

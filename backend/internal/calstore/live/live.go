// @file live.go
// @description Realtime for calendars and address books: a calstore.Notifier that folds changes (250 ms) and publishes calendar/<id> and contacts/<id> to the people who see the collection.
// Used by: internal/server (wiring: store.SetNotifier(live.New(app, store, vis))), the visibility matrix test.
//
// A message carries ids only (docs/api/calendars.md, Realtime): clients fetch what changed through the API, where
// visibility applies once. The builder runs per subscriber: the collection must be visible at busy or above, an object
// the person may not see is reported in `removed` instead of `changed` (so a client drops what an edit hid), and a
// message with nothing left for that person is not sent.
package live

import (
	"context"
	"sort"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/realtime"
	"harbour/internal/visibility"
)

// Debounce is how long changes to one calendar or address book are folded into one message.
const Debounce = 250 * time.Millisecond

// Notifier implements calstore.Notifier.
type Notifier struct {
	app   core.App
	store *calstore.Store
	vis   *visibility.Service

	mu      sync.Mutex
	pending map[string]*pending
	closed  bool
}

type pending struct {
	modseq           int64
	changed, removed map[string]bool
	timer            *time.Timer
}

// New returns the notifier. It declares the realtime exits for the visibility matrix test.
func New(app core.App, store *calstore.Store, vis *visibility.Service) *Notifier {
	visibility.Exit("REALTIME calendar/{id}")
	visibility.Exit("REALTIME contacts/{id}")
	n := &Notifier{app: app, store: store, vis: vis, pending: map[string]*pending{}}
	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		n.Stop()
		return e.Next()
	})
	return n
}

// Stop cancels the waiting timers and makes later changes and flushes no-ops: the app is closing, and a timer that
// fires after its database is gone must not touch it.
func (n *Notifier) Stop() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.closed = true
	for id, p := range n.pending {
		p.timer.Stop()
		delete(n.pending, id)
	}
}

// Changed records a committed write and schedules the message.
func (n *Notifier) Changed(collectionID string, modseq int64, changed, removed []string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return
	}
	p := n.pending[collectionID]
	if p == nil {
		p = &pending{changed: map[string]bool{}, removed: map[string]bool{}}
		n.pending[collectionID] = p
		p.timer = time.AfterFunc(Debounce, func() { n.flushOne(collectionID) })
	}
	if modseq > p.modseq {
		p.modseq = modseq
	}
	for _, id := range changed {
		delete(p.removed, id)
		p.changed[id] = true
	}
	for _, id := range removed {
		delete(p.changed, id)
		p.removed[id] = true
	}
}

// Rules publishes at once that a collection's rules changed, so open screens refetch under the new levels.
func (n *Notifier) Rules(collectionID string, ruleEpoch int64) {
	c, err := n.store.Collection(context.Background(), collectionID)
	if err != nil {
		return
	}
	n.publish(c, map[string]any{"collection": collectionID, "ruleEpoch": ruleEpoch, "rules": true}, nil)
}

// Flush publishes everything that is waiting, without waiting for the timers. Tests call it.
func (n *Notifier) Flush() {
	n.mu.Lock()
	ids := make([]string, 0, len(n.pending))
	for id := range n.pending {
		ids = append(ids, id)
	}
	n.mu.Unlock()
	sort.Strings(ids)
	for _, id := range ids {
		n.flushOne(id)
	}
}

func (n *Notifier) flushOne(collectionID string) {
	// A timer can fire as the app closes (a test ending, a shutdown): its database may be gone, so nothing here may panic.
	defer func() { _ = recover() }()
	n.mu.Lock()
	p := n.pending[collectionID]
	delete(n.pending, collectionID)
	n.mu.Unlock()
	if p == nil {
		return
	}
	p.timer.Stop()
	ctx := context.Background()
	c, err := n.store.Collection(ctx, collectionID)
	if err != nil {
		return
	}
	// The index of each changed object decides, per person, whether they may see it.
	objects := map[string]*calstore.Object{}
	for id := range p.changed {
		if o, err := n.store.ObjectByID(ctx, id); err == nil {
			objects[id] = o
		}
	}
	changed, removed := keys(p.changed), keys(p.removed)
	n.publish(c, map[string]any{"collection": collectionID, "modseq": p.modseq, "ruleEpoch": c.RuleEpoch}, func(v visibility.Viewer, level visibility.Level) (ch, rm []string) {
		ch, rm = []string{}, append([]string{}, removed...)
		for _, id := range changed {
			o, ok := objects[id]
			switch {
			case !ok:
				rm = append(rm, id) // deleted again before the message went out
			case n.vis.ObjectLevel(v, c, level, o.Index) == visibility.Hidden:
				rm = append(rm, id)
			default:
				ch = append(ch, id)
			}
		}
		return ch, rm
	})
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// publish sends base (plus changed and removed, when split is given) to the people who see the collection at busy or above.
func (n *Notifier) publish(c *calstore.Collection, base map[string]any, split func(v visibility.Viewer, level visibility.Level) (changed, removed []string)) {
	topic := "calendar/" + c.ID
	if c.Kind == "addressbook" {
		topic = "contacts/" + c.ID
		if base["rules"] == nil {
			base["book"] = c.ID
			delete(base, "collection")
		}
	}
	realtime.Publish(n.app, topic, func(rec *core.Record) (any, bool) {
		v := visibility.ViewerOf(rec)
		level, err := n.vis.CollectionLevel(context.Background(), v, c)
		if err != nil || level < visibility.Busy {
			return nil, false
		}
		msg := make(map[string]any, len(base)+2)
		for k, val := range base {
			msg[k] = val
		}
		if split != nil {
			ch, rm := split(v, level)
			if len(ch) == 0 && len(rm) == 0 {
				return nil, false
			}
			msg["changed"], msg["removed"] = ch, rm
		}
		return msg, true
	})
}

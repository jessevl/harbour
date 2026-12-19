// @file hooks.go
// @description The seams later packages plug into: BodyHook runs when a message's body has been cached and its text read (the findings packages extract from it), IndexHook when new messages were stored (iMIP replies). Hooks run on the sync worker's goroutine and must not block on the network.
// Used by: worker.go; findings and iMIP register theirs at wiring time.
package mail

import (
	"context"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// BodyHook is called after a message's body was cached. text is the message's readable text (quotes included).
type BodyHook func(ctx context.Context, msg *core.Record, raw []byte, text string)

type hooks struct {
	mu   sync.Mutex
	body []BodyHook
}

// OnBody registers a hook for cached bodies.
func (s *Service) OnBody(h BodyHook) {
	s.hooks.mu.Lock()
	s.hooks.body = append(s.hooks.body, h)
	s.hooks.mu.Unlock()
}

func (h *hooks) runBody(ctx context.Context, msg *core.Record, raw []byte, text string) {
	h.mu.Lock()
	list := append([]BodyHook(nil), h.body...)
	h.mu.Unlock()
	for _, fn := range list {
		fn(ctx, msg, raw, text)
	}
}

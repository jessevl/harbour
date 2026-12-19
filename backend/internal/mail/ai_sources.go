// @file ai_sources.go
// @description The provider connections of one run of the AI worker: the line of an Updates mail needs its body,
// which fetch-ahead leaves out, so the worker fetches it. One connection per account is opened when first needed and
// reused for the rest of the run (one IMAP login per account per run, not one per mail), opened again when it sat idle
// long enough for the server to drop it or when a fetch on it failed, and closed when the run ends.
// Used by: ai.go (drain), ai_tasks.go (aiLine).
package mail

import (
	"context"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// aiSourceIdle is how long a connection may sit unused (while Compass writes) before it is opened again rather than
// trusted: servers drop idle IMAP connections, and a run may wait minutes per thread.
const aiSourceIdle = 2 * time.Minute

type aiSource struct {
	src  mailsrc.Source
	used time.Time
}

// aiSources holds one run's connections, by account.
type aiSources struct {
	s    *Service
	open map[string]*aiSource
}

func newAISources(s *Service) *aiSources { return &aiSources{s: s, open: map[string]*aiSource{}} }

// fetch returns a message's whole text, from the cache or fetched over the account's connection and cached.
func (a *aiSources) fetch(ctx context.Context, msg *core.Record) ([]byte, error) {
	if raw, ok := a.s.cache.Get(msg.Id); ok {
		return raw, nil
	}
	fr, err := a.s.app.FindRecordById("mail_folders", msg.GetString("folder"))
	if err != nil {
		return nil, fmt.Errorf("find folder of message %s: %w", msg.Id, err)
	}
	accID := msg.GetString("account")
	if c := a.open[accID]; c != nil && time.Since(c.used) > aiSourceIdle {
		a.drop(accID)
	}
	c := a.open[accID]
	if c == nil {
		acc, err := a.s.app.FindRecordById("mail_accounts", accID)
		if err != nil {
			return nil, fmt.Errorf("find account of message %s: %w", msg.Id, err)
		}
		src, err := a.s.openSource(ctx, acc)
		if err != nil {
			return nil, fmt.Errorf("open account %s: %w", accID, err)
		}
		c = &aiSource{src: src, used: time.Now()}
		a.open[accID] = c
	}
	raw, err := c.src.Fetch(ctx, folderOf(fr), msg.GetString("providerId"))
	if err != nil {
		a.drop(accID) // the connection may be broken: the next mail opens a fresh one
		return nil, fmt.Errorf("fetch message %s: %w", msg.Id, err)
	}
	c.used = time.Now()
	return raw, a.s.cacheRaw(msg.Id, raw)
}

func (a *aiSources) drop(accID string) {
	if c := a.open[accID]; c != nil {
		_ = c.src.Close()
		delete(a.open, accID)
	}
}

// close ends every connection of the run.
func (a *aiSources) close() {
	for id := range a.open {
		a.drop(id)
	}
}

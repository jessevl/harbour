// @file fetch.go
// @description Talking to the provider on behalf of a request or a job: opening an account's Source (IMAP, or JMAP when the dialers have it), `withSource`, folder conversion between rows and mailsrc.Folder, and MessageRaw, which returns a message's whole text from the cache or fetches it from the provider into the cache first (one fetch for callers that ask at once).
// Used by: actions.go, search.go, rules.go, worker.go, read.go (the body endpoint).
//
// Nothing here remembers a connection: an action dials, acts and closes. The mail cache is never authoritative, so a
// miss (or an emptied cache) is a fetch, and a failed fetch is an error the caller answers with 502.
package mail

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// openSource dials an account's provider.
func (s *Service) openSource(ctx context.Context, rec *core.Record) (mailsrc.Source, error) {
	acct, err := s.Account(rec)
	if err != nil {
		return nil, err
	}
	if rec.GetString("protocol") == "jmap" {
		if s.deps.Dial.JMAP == nil {
			return nil, fmt.Errorf("%w: JMAP is not available", mailsrc.ErrProtocol)
		}
		src, _, err := s.deps.Dial.JMAP(ctx, acct)
		return src, err
	}
	if s.deps.Dial.IMAP == nil {
		return nil, fmt.Errorf("%w: IMAP is not available", mailsrc.ErrProtocol)
	}
	return s.deps.Dial.IMAP(ctx, acct)
}

// withSource opens the account's Source, runs fn and closes it.
func (s *Service) withSource(ctx context.Context, rec *core.Record, fn func(mailsrc.Source) error) error {
	src, err := s.openSource(ctx, rec)
	if err != nil {
		return err
	}
	defer src.Close()
	return fn(src)
}

// folderOf converts a folder row into the provider's description of it.
func folderOf(r *core.Record) mailsrc.Folder {
	modseq, _ := strconv.ParseUint(r.GetString("highestModseq"), 10, 64)
	return mailsrc.Folder{
		ID: r.GetString("providerId"), Path: r.GetString("path"), Name: r.GetString("name"), Role: r.GetString("role"),
		UIDValidity: uint32(r.GetInt("uidValidity")), UIDNext: uint32(r.GetInt("uidNext")), HighestModseq: modseq,
	}
}

// SyncNow asks the account's worker to sync at once.
func (s *Service) SyncNow(accountID string) {
	if s.observer != nil {
		s.observer.SyncNow(accountID)
	}
}

// MessageRaw returns a message's whole RFC 5322 text: from the sealed cache, else fetched from the provider (without
// setting \Seen) and cached first. A failure to reach the provider is returned as it is for the caller to answer 502.
//
// The Source hands a message over whole, so a big one is held in memory while it is read. Callers that ask for the same
// uncached message at once (the reader, its images and attachments) share one fetch, and the words of a message above
// maxExtractSize are not read for the word hashes.
func (s *Service) MessageRaw(ctx context.Context, msg *core.Record) ([]byte, error) {
	if raw, ok := s.cache.Get(msg.Id); ok {
		return raw, nil
	}
	for {
		call, first := s.fetchCall(msg.Id)
		if first {
			defer func() { // deferred so that waiters are let go even if the fetch panics
				s.fetching.Delete(msg.Id)
				close(call.done)
			}()
			call.raw, call.err = s.fetchRaw(ctx, msg)
			return call.raw, call.err
		}
		select {
		case <-call.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		// A fetch that ended because its own caller went away is made again for this one.
		if call.err == nil || !(errors.Is(call.err, context.Canceled) || errors.Is(call.err, context.DeadlineExceeded)) {
			return call.raw, call.err
		}
	}
}

// rawCall is one fetch of a message that other callers may wait for.
type rawCall struct {
	done chan struct{}
	raw  []byte
	err  error
}

// fetchCall returns the fetch of a message under way, or a new one for the caller to make (first is true).
func (s *Service) fetchCall(messageID string) (*rawCall, bool) {
	c, loaded := s.fetching.LoadOrStore(messageID, &rawCall{done: make(chan struct{})})
	return c.(*rawCall), !loaded
}

// fetchRaw fetches a message from the provider and caches it.
func (s *Service) fetchRaw(ctx context.Context, msg *core.Record) ([]byte, error) {
	acc, err := s.app.FindRecordById("mail_accounts", msg.GetString("account"))
	if err != nil {
		return nil, fmt.Errorf("find account of message %s: %w", msg.Id, err)
	}
	fr, err := s.app.FindRecordById("mail_folders", msg.GetString("folder"))
	if err != nil {
		return nil, fmt.Errorf("find folder of message %s: %w", msg.Id, err)
	}
	var raw []byte
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		var ferr error
		raw, ferr = src.Fetch(ctx, folderOf(fr), msg.GetString("providerId"))
		return ferr
	})
	if err != nil {
		return nil, fmt.Errorf("fetch message %s: %w", msg.Id, err)
	}
	return raw, s.cacheRaw(msg.Id, raw)
}

// cacheRaw puts a fetched message in the cache, with its readable text when it is small enough to read.
func (s *Service) cacheRaw(messageID string, raw []byte) error {
	text := ""
	if len(raw) <= maxExtractSize {
		text = bodyText(raw)
	}
	return s.cache.Put(messageID, raw, text)
}

// lockAccount serialises a worker's sync of an account with actions that move its mail: without it, a sync could see
// a moved message leave one folder before the action has updated the index and delete the row the action is about to
// move. It returns the unlock function.
func (s *Service) lockAccount(accountID string) func() {
	m, _ := s.locks.LoadOrStore(accountID, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

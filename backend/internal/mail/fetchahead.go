// @file fetchahead.go
// @description Fetch-ahead: after a sync the worker fetches the bodies of recent incoming Inbox mail (and the person's own Sent mail) outside Updates into the cache, makes their snippets, reads whether they ask something, hands them to the extraction hooks and refreshes their threads.
// Used by: worker.go (syncAll, syncInbox).
//
// A message bigger than fetchAheadMax is left for when it is opened (MessageRaw and the body route extract it then):
// fetching it would hold it whole in memory and seal a copy on every sync. The query leaves it out, so it is not tried
// again on each sync.
package mail

import (
	"context"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/mailsrc"
)

// fetchAheadMax is the largest message (by the size the provider gives) whose body is fetched ahead.
const fetchAheadMax = 10 << 20

// fetchAhead fetches the bodies of recent incoming Inbox mail outside Updates, up to fetchAheadMax each, into the cache,
// makes their snippets, reads whether they ask something, hands them to the extraction hooks and refreshes their
// threads. An error that is not the connection's (a cache write on a full disk) stops this round only: the caller
// records it and the sync goes on. "Recent" counts from calendar.Now, the real time unless HARBOUR_NOW (the e2e suite)
// or a test pins it to the seed's week, whose mail would otherwise age out of the window.
func (w *worker) fetchAhead(ctx context.Context, src mailsrc.Source, acct *core.Record, cenv *classifyEnv) error {
	var rows []struct {
		ID         string `db:"id"`
		Folder     string `db:"folder"`
		ProviderID string `db:"providerId"`
	}
	err := w.s.app.DB().NewQuery(`SELECT m.id, m.folder, m.providerId FROM mail_messages m
		JOIN mail_folders f ON f.id = m.folder JOIN mail_threads t ON t.id = m.thread
		WHERE m.account = {:a} AND ((f.role = 'inbox' AND m.own = FALSE) OR (f.role = 'sent' AND m.own = TRUE)) AND m.extractedAt = '' AND m.date >= {:from}
		AND m.size <= {:max} AND COALESCE(t.chip, '') != 'updates' ORDER BY m.date DESC LIMIT 200`).
		Bind(dbx.Params{"a": acct.Id, "from": ledgerTime(calendar.Now().Add(-fetchAheadWindow)), "max": fetchAheadMax}).All(&rows)
	if err != nil {
		return fmt.Errorf("list messages to fetch ahead: %w", err)
	}
	folders := map[string]*core.Record{}
	var touched []string
	for _, r := range rows {
		if ctx.Err() != nil {
			break
		}
		fr := folders[r.Folder]
		if fr == nil {
			if fr, err = w.s.app.FindRecordById("mail_folders", r.Folder); err != nil {
				continue
			}
			folders[r.Folder] = fr
		}
		raw, err := src.Fetch(ctx, folderOf(fr), r.ProviderID)
		if err != nil {
			if errors.Is(err, mailsrc.ErrAuth) || ctx.Err() != nil {
				return err
			}
			continue // one message that cannot be fetched must not stop the rest; it is tried again next sync
		}
		thread, err := w.s.absorbBody(ctx, r.ID, raw, len(raw) <= maxExtractSize, cenv)
		if err != nil {
			return err
		}
		if thread != "" {
			touched = append(touched, thread)
		}
	}
	if len(touched) > 0 {
		w.s.notify(w.id, touched, nil)
	}
	return nil
}

// absorbBody caches a fetched body and applies what its text says: the snippet and whether it asks something. It runs
// the body hooks (extraction) and refreshes the thread. It returns the thread id.
func (s *Service) absorbBody(ctx context.Context, messageID string, raw []byte, extract bool, cenv *classifyEnv) (string, error) {
	msg, err := s.app.FindRecordById("mail_messages", messageID)
	if err != nil {
		return "", nil // gone meanwhile
	}
	text := ""
	if extract {
		text = bodyText(raw)
	}
	if err := s.cache.Put(messageID, raw, text); err != nil {
		return "", err
	}
	if extract {
		if snip := snippetOf(text); snip != "" {
			msg.Set("snippet", snip)
		}
		msg.Set("asks", AsksReader(text))
	}
	msg.Set("extractedAt", time.Now())
	// Only the columns this step owns are written: saving the whole record would undo a flag change that a sync
	// applied since the record was read.
	_, err = s.app.DB().NewQuery("UPDATE mail_messages SET snippet = {:s}, asks = {:a}, extractedAt = {:t} WHERE id = {:id}").
		Bind(dbx.Params{"s": msg.GetString("snippet"), "a": msg.GetBool("asks"), "t": ledgerTime(time.Now()), "id": messageID}).Execute()
	if err != nil {
		return "", fmt.Errorf("save message %s: %w", messageID, err)
	}
	if extract {
		s.hooks.runBody(ctx, msg, raw, text)
	}
	thread := msg.GetString("thread")
	err = s.app.RunInTransaction(func(tx core.App) error {
		_, err := s.refreshThread(ctx, tx, thread, cenv)
		return err
	})
	return thread, err
}

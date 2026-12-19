// @file index.go
// @description The index: envelopes to `mail_messages` rows in transactions of 500, flag changes, messages gone at the provider (their cache entry and word hashes go with them), a folder rebuilt after its UIDVALIDITY changed, and the threads each batch touched (threads and their chips).
// Used by: worker.go (every sync), actions.go (after a move), accounts removal.
//
// The index holds what a list needs and never a body: the 200-character snippet comes from the cache (or the JMAP
// preview). The provider stays the truth, so every function here can be rerun from a fresh Sync.
package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// batchSize is how many envelopes go into one transaction.
const batchSize = 500

// indexed is what a batch changed.
type indexed struct {
	threads, removed []string
	messages         []string // ids of the newly stored messages
}

func (a *indexed) addThread(id string) {
	for _, t := range a.threads {
		if t == id {
			return
		}
	}
	a.threads = append(a.threads, id)
}

func addrJSON(list []mailsrc.Address) []map[string]string {
	out := make([]map[string]string, 0, len(list))
	for _, a := range list {
		out = append(out, map[string]string{"name": a.Name, "address": a.Email})
	}
	return out
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// indexEnvelopes stores new envelopes of a folder and refreshes the threads they touch.
func (s *Service) indexEnvelopes(ctx context.Context, account, folder *core.Record, envs []mailsrc.Envelope, cenv *classifyEnv) (indexed, error) {
	var out indexed
	col, err := s.app.FindCollectionByNameOrId("mail_messages")
	if err != nil {
		return out, fmt.Errorf("find mail_messages: %w", err)
	}
	sent := folder.GetString("role") == mailsrc.RoleSent
	for start := 0; start < len(envs); start += batchSize {
		part := envs[start:min(start+batchSize, len(envs))]
		err := s.app.RunInTransaction(func(tx core.App) error {
			var batch indexed
			for _, env := range part {
				id, thread, err := s.storeEnvelope(tx, col, account, folder, env, cenv, sent)
				if err != nil {
					return err
				}
				if id == "" {
					continue
				}
				batch.messages = append(batch.messages, id)
				batch.addThread(thread)
			}
			for _, t := range batch.threads {
				gone, err := s.refreshThread(ctx, tx, t, cenv)
				if err != nil {
					return err
				}
				if gone {
					batch.removed = append(batch.removed, t)
				}
			}
			out.messages = append(out.messages, batch.messages...)
			for _, t := range batch.threads {
				out.addThread(t)
			}
			out.removed = append(out.removed, batch.removed...)
			return nil
		})
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// storeEnvelope inserts one envelope (ignoring one already stored) and returns its message and thread ids.
func (s *Service) storeEnvelope(tx core.App, col *core.Collection, account, folder *core.Record, env mailsrc.Envelope, cenv *classifyEnv, sent bool) (msgID, threadID string, err error) {
	var existing string
	_ = tx.DB().NewQuery("SELECT id FROM mail_messages WHERE account = {:a} AND folder = {:f} AND providerId = {:p}").
		Bind(dbx.Params{"a": account.Id, "f": folder.Id, "p": env.ID}).Row(&existing)
	if existing != "" {
		return "", "", nil
	}
	date := env.Date
	if date.IsZero() {
		date = time.Now()
	}
	thread, err := s.threadFor(tx, account.Id, env, date)
	if err != nil {
		return "", "", err
	}
	m := core.NewRecord(col)
	own := sent || cenv.ownAddress(env.From.Email)
	m.Set("account", account.Id)
	m.Set("folder", folder.Id)
	m.Set("thread", thread)
	m.Set("uid", env.UID)
	m.Set("providerId", env.ID)
	m.Set("messageId", strings.TrimSpace(env.MessageID))
	m.Set("inReplyTo", env.InReplyTo)
	refs := env.References
	if len(refs) > 50 {
		refs = refs[len(refs)-50:]
	}
	rj, _ := json.Marshal(refs)
	m.Set("references", json.RawMessage(rj))
	m.Set("fromName", clip(env.From.Name, 500))
	m.Set("fromAddr", strings.ToLower(clip(env.From.Email, 500)))
	for k, v := range map[string][]mailsrc.Address{"to": env.To, "cc": env.Cc, "replyTo": env.ReplyTo} {
		b, _ := json.Marshal(addrJSON(v))
		m.Set(k, json.RawMessage(b))
	}
	m.Set("subject", clip(env.Subject, 998))
	m.Set("snippet", clip(strings.Join(strings.Fields(env.Preview), " "), 200))
	m.Set("date", date)
	m.Set("seen", env.Flags.Seen)
	m.Set("flagged", env.Flags.Flagged)
	m.Set("answered", env.Flags.Answered)
	m.Set("draft", env.Flags.Draft)
	m.Set("size", env.Size)
	m.Set("hasAttachments", env.HasAttachments)
	m.Set("listId", clip(env.Headers["List-Id"], 998))
	m.Set("automated", IsAutomated(env.Headers, env.Calendar, env.From.Email))
	m.Set("imip", env.Calendar)
	m.Set("own", own)
	if err := tx.Save(m); err != nil {
		return "", "", fmt.Errorf("store message %s: %w", env.ID, err)
	}
	// A newer message from someone else (a household member too) ends a move of the thread by hand (docs/api/mail.md,
	// "Chips").
	if !sent && !s.accountAddresses(tx, account)[strings.ToLower(env.From.Email)] {
		if _, err := tx.DB().NewQuery("UPDATE mail_threads SET manualChip = FALSE WHERE id = {:t} AND manualChip = TRUE").Bind(dbx.Params{"t": thread}).Execute(); err != nil {
			return "", "", fmt.Errorf("end the chip by hand of %s: %w", thread, err)
		}
		// A reply ends the wait: the reminder and the "No reply yet" mark go.
		if err := s.cancelReminders(tx, thread); err != nil {
			return "", "", err
		}
		if folder.GetString("role") != mailsrc.RoleSnoozed {
			if err := s.wakeOnArrival(tx, thread); err != nil {
				return "", "", err
			}
		}
	}
	return m.Id, thread, nil
}

// applyFlags updates the flags of known messages from a Sync and returns the threads whose unread count may have changed.
// It runs under the account's lock (syncFolder), as SetFlags does, so flags read before a person's change never land after it.
func (s *Service) applyFlags(ctx context.Context, account, folder *core.Record, changes []mailsrc.FlagChange, cenv *classifyEnv) (indexed, error) {
	var out indexed
	if len(changes) == 0 {
		return out, nil
	}
	err := s.app.RunInTransaction(func(tx core.App) error {
		for _, ch := range changes {
			var row struct {
				ID       string `db:"id"`
				Thread   string `db:"thread"`
				Seen     bool   `db:"seen"`
				Flagged  bool   `db:"flagged"`
				Answered bool   `db:"answered"`
				Draft    bool   `db:"draft"`
			}
			err := tx.DB().NewQuery("SELECT id, thread, seen, flagged, answered, draft FROM mail_messages WHERE account = {:a} AND folder = {:f} AND providerId = {:p}").
				Bind(dbx.Params{"a": account.Id, "f": folder.Id, "p": ch.ID}).One(&row)
			if err != nil {
				continue // not indexed (outside the window): nothing to update
			}
			if row.Seen == ch.Flags.Seen && row.Flagged == ch.Flags.Flagged && row.Answered == ch.Flags.Answered && row.Draft == ch.Flags.Draft {
				continue
			}
			_, err = tx.DB().NewQuery("UPDATE mail_messages SET seen = {:s}, flagged = {:f}, answered = {:a}, draft = {:d} WHERE id = {:id}").
				Bind(dbx.Params{"s": ch.Flags.Seen, "f": ch.Flags.Flagged, "a": ch.Flags.Answered, "d": ch.Flags.Draft, "id": row.ID}).Execute()
			if err != nil {
				return fmt.Errorf("update flags of %s: %w", row.ID, err)
			}
			out.addThread(row.Thread)
		}
		for _, t := range out.threads {
			if _, err := s.refreshThread(ctx, tx, t, cenv); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// removeMessages deletes messages by id (they are gone at the provider, or their folder is no longer indexed), with
// their cache entries and word hashes, and refreshes or deletes the threads they were in.
func (s *Service) removeMessages(ctx context.Context, ids []string, cenv *classifyEnv) (indexed, error) {
	var out indexed
	for start := 0; start < len(ids); start += batchSize {
		part := ids[start:min(start+batchSize, len(ids))]
		s.cache.Delete(part...)
		err := s.app.RunInTransaction(func(tx core.App) error {
			var batch indexed
			for _, id := range part {
				rec, err := tx.FindRecordById("mail_messages", id)
				if err != nil {
					continue
				}
				batch.addThread(rec.GetString("thread"))
				if err := tx.Delete(rec); err != nil {
					return fmt.Errorf("delete message %s: %w", id, err)
				}
			}
			for _, t := range batch.threads {
				gone, err := s.refreshThread(ctx, tx, t, cenv)
				if err != nil {
					return err
				}
				if gone {
					out.removed = append(out.removed, t)
				} else {
					out.addThread(t)
				}
			}
			return nil
		})
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// removeProviderIDs deletes the messages of a folder that the provider no longer lists.
func (s *Service) removeProviderIDs(ctx context.Context, account, folder *core.Record, providerIDs []string, cenv *classifyEnv) (indexed, error) {
	var ids []string
	for _, p := range providerIDs {
		var id string
		err := s.app.DB().NewQuery("SELECT id FROM mail_messages WHERE account = {:a} AND folder = {:f} AND providerId = {:p}").
			Bind(dbx.Params{"a": account.Id, "f": folder.Id, "p": p}).Row(&id)
		if err == nil && id != "" {
			ids = append(ids, id)
		}
	}
	return s.removeMessages(ctx, ids, cenv)
}

// dropFolder removes every indexed message of a folder (UIDVALIDITY changed, or the folder is no longer indexed).
func (s *Service) dropFolder(ctx context.Context, folder *core.Record, cenv *classifyEnv) (indexed, error) {
	var ids []string
	if err := s.app.DB().NewQuery("SELECT id FROM mail_messages WHERE folder = {:f}").Bind(dbx.Params{"f": folder.Id}).Column(&ids); err != nil {
		return indexed{}, fmt.Errorf("list messages of folder %s: %w", folder.Id, err)
	}
	return s.removeMessages(ctx, ids, cenv)
}

// knownIDs lists the provider ids the index holds for a folder (SyncState.Known).
func (s *Service) knownIDs(folder *core.Record) ([]string, error) {
	var ids []string
	err := s.app.DB().NewQuery("SELECT providerId FROM mail_messages WHERE folder = {:f}").Bind(dbx.Params{"f": folder.Id}).Column(&ids)
	if err != nil {
		return nil, fmt.Errorf("list known ids of folder %s: %w", folder.Id, err)
	}
	return ids, nil
}

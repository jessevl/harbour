// @file rechip.go
// @description Sorting the Inbox again after a rule changed (docs/api/mail.md, "Rules"): the `mail-rechip` job recomputes the chip of every Inbox thread of an account, so turning off the built-in Updates rule puts automated mail back in the Inbox at once, not only for new mail.
// Used by: rules.go (every change of a rule), RegisterJobs.
package mail

import (
	"context"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/jobs"
)

const rechipJob = "mail-rechip"

// rechipBatch is how many threads one transaction recomputes.
const rechipBatch = 200

// rechipFor sorts again the Inbox of the accounts a rule list covers: through the job manager when it runs (one
// pending job per account), else at once (tests and tools without background work).
func (s *Service) rechipFor(ctx context.Context, owner, account string) {
	for _, acc := range s.rulesAccounts(owner, account) {
		if m := jobs.Get(s.app); m != nil {
			if _, err := m.Enqueue(ctx, rechipJob, acc.Id, time.Time{}); err == nil {
				continue
			}
		}
		if err := s.Rechip(ctx, acc.Id); err != nil {
			s.app.Logger().Warn("mail: sorting the Inbox again failed", "account", acc.Id, "error", err)
		}
	}
}

// Rechip recomputes every Inbox thread of an account and announces the ones whose chip changed.
func (s *Service) Rechip(ctx context.Context, accountID string) error {
	acc, err := s.app.FindRecordById("mail_accounts", accountID)
	if err != nil {
		return nil // removed meanwhile
	}
	cenv, err := s.loadClassifyEnv(s.app, acc)
	if err != nil {
		return err
	}
	var rows []struct {
		ID   string `db:"id"`
		Chip string `db:"chip"`
	}
	err = s.app.DB().NewQuery("SELECT id, COALESCE(chip, '') AS chip FROM mail_threads WHERE account = {:a} AND inbox = TRUE ORDER BY lastDate DESC").
		Bind(dbx.Params{"a": accountID}).All(&rows)
	if err != nil {
		return fmt.Errorf("list Inbox threads of %s: %w", accountID, err)
	}
	var changed []string
	for start := 0; start < len(rows); start += rechipBatch {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		batch := rows[start:min(start+rechipBatch, len(rows))]
		err := s.app.RunInTransaction(func(tx core.App) error {
			for _, r := range batch {
				if _, err := s.refreshThread(ctx, tx, r.ID, cenv); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		for _, r := range batch {
			if t, err := s.app.FindRecordById("mail_threads", r.ID); err == nil && t.GetString("chip") != r.Chip {
				changed = append(changed, r.ID)
			}
		}
	}
	if len(changed) > 0 {
		s.notify(accountID, changed, nil)
	}
	return nil
}

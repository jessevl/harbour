// @file routes_housekeeping.go
// @description Folder-wide housekeeping (docs/api/mail.md "Folders"): POST /api/mail/folders/{id}/read-all reads every unread message of a folder at the provider, and POST /api/mail/folders/{id}/empty deletes everything in the account's Trash or Spam for good. Both act on what the provider holds, not only on what is indexed, then bring the index in line; with the cache deleted they work the same. Each starts with household.Require through loadFolder, so only the account's people (every adult, for the Home mailbox) may act.
// Used by: routes_folders.go (registerFolderRoutes).
package mail

import (
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

func (s *Service) readAllFolder(e *core.RequestEvent) error {
	fr, acc, err := s.loadFolder(e)
	if err != nil {
		return err
	}
	ctx := e.Request.Context()
	unlock := s.lockAccount(acc.Id)
	defer unlock()
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		if err := src.MarkAllSeen(ctx, folderOf(fr)); err != nil {
			return providerErr(err)
		}
		return nil
	})
	if err != nil {
		return reply(e, wrapProvider(err))
	}
	var ids []string
	if err := s.app.DB().NewQuery("SELECT id FROM mail_messages WHERE folder = {:f} AND seen = FALSE").Bind(dbx.Params{"f": fr.Id}).Column(&ids); err != nil {
		return e.InternalServerError("", fmt.Errorf("list unread of folder %s: %w", fr.Id, err))
	}
	threads := map[string]bool{}
	for _, id := range ids {
		m, err := s.app.FindRecordById("mail_messages", id)
		if err != nil {
			continue // went meanwhile
		}
		m.Set("seen", true)
		if err := s.app.Save(m); err != nil {
			return e.InternalServerError("", fmt.Errorf("save read mark of %s: %w", id, err))
		}
		threads[m.GetString("thread")] = true
	}
	for t := range threads {
		if _, err := s.settle(ctx, acc, t); err != nil {
			return e.InternalServerError("", err)
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"marked": len(ids)})
}

func (s *Service) emptyFolder(e *core.RequestEvent) error {
	fr, acc, err := s.loadFolder(e)
	if err != nil {
		return err
	}
	if role := fr.GetString("role"); role != mailsrc.RoleTrash && role != mailsrc.RoleJunk {
		return fail(e, &FieldError{"folder", "Only Trash and Spam can be emptied."})
	}
	var in struct {
		Confirm bool `json:"confirm"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	if !in.Confirm {
		return fail(e, &FieldError{"confirm", "Emptying deletes the mail for good; confirm it."})
	}
	ctx := e.Request.Context()
	unlock := s.lockAccount(acc.Id)
	defer unlock()
	removed := 0
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		n, err := src.Empty(ctx, folderOf(fr))
		if err != nil {
			return providerErr(err)
		}
		removed = n
		return nil
	})
	if err != nil {
		return reply(e, wrapProvider(err))
	}
	cenv, err := s.loadClassifyEnv(s.app, acc)
	if err != nil {
		return e.InternalServerError("", err)
	}
	res, err := s.dropFolder(ctx, fr, cenv)
	if err != nil {
		return e.InternalServerError("", err)
	}
	fr.Set("count", 0)
	if err := s.app.Save(fr); err != nil {
		return e.InternalServerError("", err)
	}
	s.notify(acc.Id, res.threads, res.removed)
	return e.JSON(http.StatusOK, map[string]any{"removed": removed})
}

// @file routes_folders.go
// @description The HTTP handlers of docs/api/mail.md for folders and listings: a person's folders of an account; making, renaming and deleting a folder at the provider; indexing a folder or not; the boxes of "All accounts" (the Inbox with its chips, Sent, Archive, Spam, Trash); and one folder's threads. Each starts with household.Require (adults only) and a provider refusal answers 502 with the provider's words.
// Used by: routes_index.go (registerIndexRoutes).
package mail

import (
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/mailsrc"
)

func registerFolderRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/mail/folders", s.listFolders)
	r.POST("/api/mail/folders", s.createFolder)
	r.PATCH("/api/mail/folders/{id}", s.patchFolder)
	r.DELETE("/api/mail/folders/{id}", s.deleteFolder)
	r.GET("/api/mail/folders/{id}/threads", s.folderThreads)
	r.POST("/api/mail/folders/{id}/read-all", s.readAllFolder)
	r.POST("/api/mail/folders/{id}/empty", s.emptyFolder)
	r.GET("/api/mail/boxes/{box}", s.boxHandler)
}

// FolderView is a folder in the API.
type FolderView struct {
	ID      string `json:"id"`
	Account string `json:"account"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Indexed bool   `json:"indexed"`
	Count   int    `json:"count"`
	Parent  string `json:"parent"`
}

func viewFolder(r *core.Record) FolderView {
	return FolderView{ID: r.Id, Account: r.GetString("account"), Path: r.GetString("path"), Name: r.GetString("name"), Role: r.GetString("role"),
		Indexed: r.GetBool("indexed"), Count: r.GetInt("count"), Parent: r.GetString("parent")}
}

func (s *Service) listFolders(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	if _, err := s.loadAccount(p, e.Request.URL.Query().Get("account")); err != nil {
		return err
	}
	recs, err := s.app.FindRecordsByFilter("mail_folders", "account = {:a}", "path", 0, 0, dbx.Params{"a": e.Request.URL.Query().Get("account")})
	if err != nil {
		return e.InternalServerError("", err)
	}
	out := make([]FolderView, 0, len(recs))
	for _, r := range recs {
		out = append(out, viewFolder(r))
	}
	return e.JSON(http.StatusOK, out)
}

// folderName checks a folder name: 1 to 200 letters, no path separator.
func folderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 200 || strings.ContainsAny(name, "/\\") {
		return "", &FieldError{"name", "Give the folder a name of up to 200 letters, without a slash."}
	}
	return name, nil
}

func (s *Service) createFolder(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct{ Account, Name, Parent string }
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	acc, err := s.loadAccount(p, in.Account)
	if err != nil {
		return err
	}
	name, err := folderName(in.Name)
	if err != nil {
		return fail(e, err)
	}
	parent := ""
	if in.Parent != "" {
		pr, err := s.app.FindRecordById("mail_folders", in.Parent)
		if err != nil || pr.GetString("account") != acc.Id {
			return fail(e, &FieldError{"parent", "That parent folder does not exist."})
		}
		parent = pr.GetString("path")
	}
	var made mailsrc.Folder
	err = s.withSource(e.Request.Context(), acc, func(src mailsrc.Source) error {
		var err error
		if made, err = src.CreateFolder(e.Request.Context(), name, parent); err != nil {
			return providerErr(err)
		}
		fs, err := src.Folders(e.Request.Context())
		if err != nil {
			return providerErr(err)
		}
		return upsertFolders(s.app, acc.Id, fs)
	})
	if err != nil {
		return reply(e, wrapProvider(err))
	}
	fr, err := s.folderNamed(acc.Id, made.Path)
	if err != nil {
		return e.InternalServerError("", err)
	}
	// A folder made in Harbour is read from the start: the person made it to put mail in.
	if !fr.GetBool("indexed") {
		fr.Set("indexed", true)
		if err := s.app.Save(fr); err != nil {
			return e.InternalServerError("", err)
		}
		s.SyncNow(acc.Id)
	}
	return e.JSON(http.StatusCreated, viewFolder(fr))
}

// loadFolder returns a folder of an account p uses, with the account, else a 404.
func (s *Service) loadFolder(e *core.RequestEvent) (*core.Record, *core.Record, error) {
	p, err := adultOnly(e)
	if err != nil {
		return nil, nil, err
	}
	fr, err := s.app.FindRecordById("mail_folders", e.Request.PathValue("id"))
	if err != nil {
		return nil, nil, router.NewNotFoundError("That folder does not exist.", nil)
	}
	acc, err := s.loadAccount(p, fr.GetString("account"))
	if err != nil {
		return nil, nil, router.NewNotFoundError("That folder does not exist.", nil)
	}
	return fr, acc, nil
}

func (s *Service) patchFolder(e *core.RequestEvent) error {
	fr, acc, err := s.loadFolder(e)
	if err != nil {
		return err
	}
	var in struct {
		Indexed *bool   `json:"indexed"`
		Name    *string `json:"name"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	switch {
	case in.Name != nil:
		if fr, err = s.renameFolder(e, acc, fr, *in.Name); err != nil {
			return reply(e, err)
		}
	case in.Indexed != nil:
		if err := s.setIndexed(e, acc, fr, *in.Indexed); err != nil {
			return e.InternalServerError("", err)
		}
	default:
		return fail(e, &FieldError{"name", "Give a new name, or say whether Harbour reads the folder."})
	}
	return e.JSON(http.StatusOK, viewFolder(fr))
}

func (s *Service) setIndexed(e *core.RequestEvent, acc, fr *core.Record, indexed bool) error {
	if indexed == fr.GetBool("indexed") {
		return nil
	}
	fr.Set("indexed", indexed)
	if !indexed {
		fr.Set("lastUid", 0)
		fr.Set("highestModseq", "0")
		fr.Set("jmapState", "")
		fr.Set("count", 0)
	}
	if err := s.app.Save(fr); err != nil {
		return err
	}
	if indexed {
		s.SyncNow(acc.Id)
		return nil
	}
	cenv, err := s.loadClassifyEnv(s.app, acc)
	if err != nil {
		return err
	}
	res, err := s.dropFolder(e.Request.Context(), fr, cenv)
	if err != nil {
		return err
	}
	s.notify(acc.Id, res.threads, res.removed)
	return nil
}

// renameFolder renames a folder at the provider, then the row and the rows of its subfolders in place, so its index
// and id stay.
func (s *Service) renameFolder(e *core.RequestEvent, acc, fr *core.Record, newName string) (*core.Record, error) {
	if fr.GetString("role") != "" {
		return nil, &FieldError{"name", "This folder is one of the account's own and keeps its name."}
	}
	name, err := folderName(newName)
	if err != nil {
		return nil, err
	}
	ctx := e.Request.Context()
	defer s.lockAccount(acc.Id)()
	oldPath := fr.GetString("path")
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		renamed, err := src.RenameFolder(ctx, folderOf(fr), name)
		if err != nil {
			return providerErr(err)
		}
		err = s.app.RunInTransaction(func(tx core.App) error {
			subs, err := tx.FindRecordsByFilter("mail_folders", "account = {:a} && id != {:id}", "", 0, 0, dbx.Params{"a": acc.Id, "id": fr.Id})
			if err != nil {
				return err
			}
			for _, sub := range subs {
				path := sub.GetString("path")
				if len(path) > len(oldPath) && strings.HasPrefix(path, oldPath) && (path[len(oldPath)] == '/' || path[len(oldPath)] == '.') {
					sub.Set("path", renamed.Path+path[len(oldPath):])
					if err := tx.Save(sub); err != nil {
						return err
					}
				}
			}
			fr.Set("path", renamed.Path)
			fr.Set("name", renamed.Name)
			fr.Set("providerId", renamed.ID)
			return tx.Save(fr)
		})
		if err != nil {
			return err
		}
		fs, err := src.Folders(ctx)
		if err != nil {
			return providerErr(err)
		}
		return upsertFolders(s.app, acc.Id, fs)
	})
	if err != nil {
		return nil, wrapProvider(err)
	}
	fresh, err := s.app.FindRecordById("mail_folders", fr.Id)
	if err != nil {
		return nil, fmt.Errorf("read renamed folder %s: %w", fr.Id, err)
	}
	return fresh, nil
}

func (s *Service) deleteFolder(e *core.RequestEvent) error {
	fr, acc, err := s.loadFolder(e)
	if err != nil {
		return err
	}
	if fr.GetString("role") != "" {
		return fail(e, &FieldError{"folder", "This folder is one of the account's own and cannot be deleted."})
	}
	var subs int
	_ = s.app.DB().NewQuery("SELECT COUNT(*) FROM mail_folders WHERE parent = {:id}").Bind(dbx.Params{"id": fr.Id}).Row(&subs)
	if subs > 0 {
		return router.NewApiError(http.StatusConflict, "This folder has folders in it. Delete those first.", nil)
	}
	ctx := e.Request.Context()
	unlock := s.lockAccount(acc.Id)
	err = s.withSource(ctx, acc, func(src mailsrc.Source) error {
		if err := src.DeleteFolder(ctx, folderOf(fr)); err != nil {
			return providerErr(err)
		}
		return nil
	})
	unlock()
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
	if err := s.app.Delete(fr); err != nil {
		return e.InternalServerError("", err)
	}
	s.notify(acc.Id, res.threads, res.removed)
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) boxHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	o, err := parseOpts(e)
	if err != nil {
		return fail(e, err)
	}
	list, err := s.ListBox(p, e.Request.PathValue("box"), o)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, list)
}

func (s *Service) folderThreads(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	o, err := parseOpts(e)
	if err != nil {
		return fail(e, err)
	}
	list, err := s.ListFolder(p, e.Request.PathValue("id"), o)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, list)
}

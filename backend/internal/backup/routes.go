// @file routes.go
// @description The backup endpoints of docs/api/backups.md under /api/server/backups (PocketBase's own /api/backups stays the superuser's): the list, a backup made now, removal, a one-time download link and the download itself, and the nightly schedule.
// Used by: internal/server (wiring).
//
// Admins may list and make backups; download, removal and the schedule are the owner's. The download is a
// plain GET so the browser saves the file itself, with progress, however large it is: its credential is a token in
// the path that the owner's link request made, which works once and for one minute (the request log masks it).
package backup

import (
	"errors"
	"net/http"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

// View is the answer of GET /api/server/backups.
type View struct {
	Backups  []Backup `json:"backups"`
	Making   *Making  `json:"making"`
	Failed   string   `json:"failed"`
	Schedule Schedule `json:"schedule"`
	// Owner is the name of the person who may download, remove and schedule backups; CanManage says whether that is the caller.
	Owner     string `json:"owner"`
	CanManage bool   `json:"canManage"`
}

// RegisterRoutes binds the backup endpoints.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/server/backups", s.list)
	r.POST("/api/server/backups", s.create)
	r.DELETE("/api/server/backups/{key}", s.remove)
	r.POST("/api/server/backups/{key}/link", s.link)
	r.PUT("/api/server/backups/schedule", s.schedule)
	r.GET("/api/server/backup-files/{token}", s.download)
}

// requireOwner is RequireAdmin narrowed to the owner, who is the superuser.
func requireOwner(e *core.RequestEvent) (*household.Person, error) {
	p, err := household.RequireAdmin(e)
	if err != nil {
		return nil, err
	}
	if !p.Record().GetBool("owner") {
		return nil, router.NewForbiddenError("Only the owner of this server can do this.", nil)
	}
	return p, nil
}

func fail(e *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return e.NotFoundError("That backup does not exist.", nil)
	case errors.Is(err, ErrBusy):
		return router.NewApiError(http.StatusConflict, "A backup is being made. Try again when it is done.", nil)
	case errors.Is(err, errKeep):
		return e.BadRequestError("Keep 1 to 30 nightly backups.", nil)
	}
	return e.InternalServerError("", err)
}

func (s *Service) list(e *core.RequestEvent) error {
	me, err := household.RequireAdmin(e)
	if err != nil {
		return err
	}
	backups, err := s.List(e.Request.Context())
	if err != nil {
		return fail(e, err)
	}
	v := View{Backups: backups, Making: s.Making(), Failed: s.Failed(), Schedule: s.GetSchedule(), CanManage: me.Record().GetBool("owner")}
	if o, err := household.Owner(e.App); err == nil && o != nil {
		v.Owner = o.GetString("name")
	}
	return e.JSON(http.StatusOK, v)
}

func (s *Service) create(e *core.RequestEvent) error {
	if _, err := household.RequireAdmin(e); err != nil {
		return err
	}
	name, err := s.Start()
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusAccepted, map[string]string{"name": name})
}

func (s *Service) remove(e *core.RequestEvent) error {
	if _, err := requireOwner(e); err != nil {
		return err
	}
	if err := s.Delete(e.Request.Context(), e.Request.PathValue("key")); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) link(e *core.RequestEvent) error {
	if _, err := requireOwner(e); err != nil {
		return err
	}
	token, err := s.Link(e.Request.Context(), e.Request.PathValue("key"))
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]string{"url": "/api/server/backup-files/" + token})
}

func (s *Service) schedule(e *core.RequestEvent) error {
	if _, err := requireOwner(e); err != nil {
		return err
	}
	var body struct {
		Enabled bool `json:"enabled"`
		Keep    int  `json:"keep"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Send {enabled, keep}.", nil)
	}
	timeZone := ""
	if h, err := household.Get(e.App); err == nil {
		timeZone = h.GetString("timeZone")
	}
	out, err := s.SetSchedule(body.Enabled, body.Keep, timeZone)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

// download serves the backup of a one-time link to whoever holds it (no sign-in: the link is the credential).
func (s *Service) download(e *core.RequestEvent) error {
	key, err := s.redeem(e.Request.PathValue("token"))
	if err != nil {
		return e.NotFoundError("This download link has been used or has expired. Ask for a new one in Settings.", nil)
	}
	fsys, err := e.App.NewBackupsFilesystem()
	if err != nil {
		return e.InternalServerError("", err)
	}
	defer fsys.Close()
	h := e.Response.Header()
	h.Set("Content-Disposition", `attachment; filename="`+filepath.Base(key)+`"`)
	h.Set("Content-Type", "application/zip")
	h.Set("Cache-Control", "no-store")
	if err := fsys.Serve(e.Response, e.Request, key, filepath.Base(key)); err != nil {
		return e.NotFoundError("That backup does not exist.", nil)
	}
	return nil
}

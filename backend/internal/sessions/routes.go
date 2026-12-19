// @file routes.go
// @description The session endpoints of docs/api/household.md ("Signed-in browsers"): the signed-in person's own sessions, Sign out for one of them, and the end of this browser's session at sign-out.
// Used by: internal/server (wiring).
//
// Every endpoint starts with household.Require and touches only the caller's own rows; another person's session id is
// a 404, as an unknown one is. Signing out everywhere stays POST /api/account/sign-out-everywhere (household), whose
// token key renewal removes every row through the hook in sessions.go.
package sessions

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

// View is a session as Settings › Security lists it. The browser and system are read from userAgent by the app.
type View struct {
	ID         string `json:"id" db:"id"`
	UserAgent  string `json:"userAgent" db:"userAgent"`
	IP         string `json:"ip" db:"ip"`
	SignedInAt string `json:"signedInAt" db:"created"`
	LastSeenAt string `json:"lastSeenAt" db:"lastSeen"`
	Current    bool   `json:"current" db:"-"`
}

// RegisterRoutes binds the session endpoints.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/account/sessions", s.list)
	r.DELETE("/api/account/sessions/{id}", s.remove)
	r.POST("/api/account/sign-out", s.signOut)
}

// List returns person's sessions, the most recently seen first.
func (s *Service) List(person, current string) ([]View, error) {
	out := []View{}
	err := s.app.DB().NewQuery("SELECT id, userAgent, ip, created, lastSeen FROM sessions WHERE person = {:p} ORDER BY lastSeen DESC, id").
		Bind(dbx.Params{"p": person}).All(&out)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Current = out[i].ID == current
	}
	return out, nil
}

func (s *Service) list(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	out, err := s.List(me.ID, FromRequest(e))
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"sessions": out})
}

func (s *Service) remove(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	err = s.Remove(me.ID, e.Request.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		return e.NotFoundError("That session has ended already.", nil)
	}
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.NoContent(http.StatusNoContent)
}

// signOut ends this browser's session at the server, so its token stops working at once and it leaves the list. A
// token without a session (from before sessions existed) has nothing to end: 204 all the same.
func (s *Service) signOut(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	if sid := FromRequest(e); sid != "" {
		if err := s.Remove(me.ID, sid); err != nil && !errors.Is(err, ErrNotFound) {
			return e.InternalServerError("", err)
		}
	}
	return e.NoContent(http.StatusNoContent)
}

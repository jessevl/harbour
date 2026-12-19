// @file routes.go
// @description The HTTP endpoints of docs/api/connectors.md that the framework owns: connectors (list, show, change, check now, move, disconnect, history), the ICS link, the buoy's source list, and the shared helpers of the handlers. The admin settings are in routes_apps.go.
// Used by: internal/server (RegisterRoutes).
//
// Every handler starts with household.Require. Guests, kids and helpers get 403 on all of them. A connector belongs to
// the person who connected it: other adults see the short form, only the owner changes it, and an admin may also
// Disconnect. The sign-in endpoints of Microsoft, Google, iCloud and CalDAV are registered by their providers' packages.
package connectors

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

// RegisterRoutes binds the connector endpoints. publicURL gives the server's public address ("" when none is set).
func RegisterRoutes(r *router.Router[*core.RequestEvent], reg *Registry, publicURL func() string) {
	h := &handlers{reg: reg, publicURL: publicURL}
	r.GET("/api/connectors", h.list)
	r.GET("/api/connectors/apps", h.getApps)
	r.PUT("/api/connectors/apps", h.putApps)
	r.GET("/api/connectors/{id}", h.get)
	r.PATCH("/api/connectors/{id}", h.patch)
	r.POST("/api/connectors/{id}/sync", h.sync)
	r.POST("/api/connectors/{id}/move", h.move)
	r.DELETE("/api/connectors/{id}", h.disconnect)
	r.GET("/api/connectors/{id}/history", h.history)
	r.POST("/api/connect/ics", h.connectICS)
	r.GET("/api/connect/flows/{id}", h.getFlow)
	r.DELETE("/api/connect/flows/{id}", h.deleteFlow)
	r.GET("/api/sources/status", h.sources)
}

type handlers struct {
	reg       *Registry
	publicURL func() string
}

// apiError maps this package's errors to the API's statuses.
func apiError(e *core.RequestEvent, err error) error {
	var apiErr *router.ApiError
	var ve *ValidationError
	switch {
	case errors.As(err, &apiErr):
		return apiErr
	case errors.As(err, &ve):
		return router.NewBadRequestError("Some fields are wrong.", map[string]any{"fields": map[string]string{ve.Field: ve.Message}})
	case errors.Is(err, ErrNoConnector):
		return router.NewNotFoundError("Connector not found.", nil)
	case errors.Is(err, ErrMoveRunning):
		return router.NewApiError(http.StatusConflict, "A move is already running.", nil)
	case errors.Is(err, ErrNotCalendar):
		return router.NewApiError(http.StatusUnprocessableEntity, "This link does not give a calendar.", nil)
	case errors.Is(err, ErrTooLarge):
		return router.NewApiError(http.StatusRequestEntityTooLarge, "This calendar is over 10 MiB.", nil)
	}
	return e.InternalServerError("", err)
}

func forbidden(msg string) error { return router.NewForbiddenError(msg, nil) }

// owned loads the connector of the path and requires the caller to own it (or, with orAdmin, to be an admin).
func (h *handlers) owned(e *core.RequestEvent, orAdmin bool) (*household.Person, *core.Record, error) {
	me, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return nil, nil, err
	}
	rec, err := h.reg.load(e.Request.PathValue("id"))
	if err != nil {
		return nil, nil, apiError(e, err)
	}
	if rec.GetString("user") != me.ID && !(orAdmin && me.Admin) {
		return nil, nil, forbidden("This connector belongs to somebody else.")
	}
	return me, rec, nil
}

func (h *handlers) list(e *core.RequestEvent) error {
	me, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	var ids []struct {
		ID   string `db:"id"`
		User string `db:"user"`
	}
	if err := e.App.DB().NewQuery("SELECT id, user FROM connectors ORDER BY created").All(&ids); err != nil {
		return e.InternalServerError("", err)
	}
	mine, others := []any{}, []any{}
	for _, x := range ids {
		rec, err := h.reg.load(x.ID)
		if err != nil {
			continue
		}
		if x.User == me.ID {
			v, err := h.reg.Full(e.Request.Context(), rec)
			if err != nil {
				return e.InternalServerError("", err)
			}
			mine = append(mine, v)
		} else {
			others = append(others, h.reg.Short(rec))
		}
	}
	return e.JSON(http.StatusOK, append(mine, others...))
}

func (h *handlers) get(e *core.RequestEvent) error {
	me, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	rec, err := h.reg.load(e.Request.PathValue("id"))
	if err != nil {
		return apiError(e, err)
	}
	if rec.GetString("user") != me.ID {
		return e.JSON(http.StatusOK, h.reg.Short(rec))
	}
	v, err := h.reg.Full(e.Request.Context(), rec)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, v)
}

func (h *handlers) sync(e *core.RequestEvent) error {
	_, rec, err := h.owned(e, false)
	if err != nil {
		return err
	}
	if err := h.reg.Kick(e.Request.Context(), rec.Id); err != nil {
		return apiError(e, err)
	}
	return e.NoContent(http.StatusAccepted)
}

func (h *handlers) move(e *core.RequestEvent) error {
	_, rec, err := h.owned(e, false)
	if err != nil {
		return err
	}
	var in struct {
		Calendar bool `json:"calendar"`
		Contacts bool `json:"contacts"`
	}
	if err := e.BindBody(&in); err != nil {
		return router.NewBadRequestError("Send {calendar, contacts}.", nil)
	}
	job, err := h.reg.StartMove(e.Request.Context(), rec, in.Calendar, in.Contacts)
	if err != nil {
		return apiError(e, err)
	}
	return e.JSON(http.StatusAccepted, map[string]string{"job": job})
}

func (h *handlers) disconnect(e *core.RequestEvent) error {
	me, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	rec, err := h.reg.load(e.Request.PathValue("id"))
	if err != nil {
		return apiError(e, err)
	}
	// A family feed belongs to the household: any adult may remove it.
	if rec.GetString("user") != me.ID && !me.Admin && !h.reg.isFamilyFeed(rec) {
		return forbidden("This connector belongs to somebody else.")
	}
	var in struct {
		Keep bool `json:"keep"`
	}
	_ = e.BindBody(&in) // the body is optional
	res, err := h.reg.Disconnect(e.Request.Context(), rec.Id, in.Keep)
	if err != nil {
		return apiError(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"status": http.StatusOK, "message": "Disconnected.", "data": map[string]any{"revoke": string(res)}})
}

func (h *handlers) history(e *core.RequestEvent) error {
	_, rec, err := h.owned(e, false)
	if err != nil {
		return err
	}
	out, err := h.reg.History(rec.Id)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, out)
}

func (h *handlers) sources(e *core.RequestEvent) error {
	if _, err := household.Require(e); err != nil {
		return err
	}
	out, err := h.reg.Sources(e.Request.Context(), e.Auth)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"sources": out})
}

func (h *handlers) connectICS(e *core.RequestEvent) error {
	me, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	var in struct {
		URL      string    `json:"url"`
		Name     string    `json:"name"`
		Schedule *Schedule `json:"schedule"`
		For      string    `json:"for"`
		Work     *bool     `json:"work"`
		Hue      string    `json:"hue"`
	}
	if err := e.BindBody(&in); err != nil {
		return router.NewBadRequestError("Send {url, name?, schedule?, for, work?, hue?}.", nil)
	}
	rec, err := h.reg.CreateICS(e.Request.Context(), e.Auth, ICSSpec{URL: in.URL, Name: in.Name, Schedule: in.Schedule, For: in.For, Work: in.Work, Hue: in.Hue})
	if errors.Is(err, ErrPending) {
		return e.JSON(http.StatusAccepted, map[string]string{"id": rec.Id})
	}
	if err != nil {
		return apiError(e, err)
	}
	_ = me
	v, err := h.reg.Full(e.Request.Context(), rec)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusCreated, v)
}

func (h *handlers) getFlow(e *core.RequestEvent) error {
	rec, err := h.flow(e)
	if err != nil {
		return err
	}
	out := map[string]any{"id": rec.Id, "provider": rec.GetString("provider"), "state": rec.GetString("state"), "userCode": rec.GetString("userCode"),
		"verificationUri": rec.GetString("verificationUri"), "expiresAt": rfc(rec.GetDateTime("expiresAt").Time(), h.reg.zone()), "connector": nilIfEmpty(rec.GetString("connector")),
		"error": rec.GetString("error")}
	return e.JSON(http.StatusOK, out)
}

func (h *handlers) deleteFlow(e *core.RequestEvent) error {
	rec, err := h.flow(e)
	if err != nil {
		return err
	}
	if rec.GetString("state") == "pending" {
		rec.Set("state", "failed")
		rec.Set("error", "stopped")
		if err := e.App.Save(rec); err != nil {
			return e.InternalServerError("", err)
		}
	}
	return e.NoContent(http.StatusNoContent)
}

// flow loads the flow of the path; it is the caller's own or a 404.
func (h *handlers) flow(e *core.RequestEvent) (*core.Record, error) {
	me, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return nil, err
	}
	rec, err := e.App.FindRecordById("connect_flows", e.Request.PathValue("id"))
	if err != nil || rec.GetString("user") != me.ID {
		return nil, router.NewNotFoundError("Sign-in not found.", nil)
	}
	return rec, nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// @file routes.go
// @description The device endpoints of docs/api/devices.md: list, create, rename, revoke, the admin's household list and the one-time Apple profile.
// Used by: internal/server (registerRoutes).
//
// Every endpoint starts with household.Require except the setup profile, which takes a one-time token instead.
package devices

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

// RegisterRoutes binds the device endpoints.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/devices", s.list)
	r.POST("/api/devices", s.create)
	r.PATCH("/api/devices/{id}", s.rename)
	r.DELETE("/api/devices/{id}", s.revoke)
	r.GET("/api/household/devices", s.listAll)
	r.GET("/api/devices/setup/{token}", s.setup)
}

// fail returns API errors as they are, maps ErrNotFound to 404 and anything else to 500.
func fail(e *core.RequestEvent, err error) error {
	var apiErr *router.ApiError
	switch {
	case errors.As(err, &apiErr):
		return apiErr
	case errors.Is(err, ErrNotFound):
		return e.NotFoundError("Device not found.", nil)
	}
	return e.InternalServerError("", err)
}

func (s *Service) list(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	out, err := s.List(e.Request.Context(), me.ID)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) create(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	var body struct {
		Name     string `json:"name"`
		Platform string `json:"platform"`
		Books    string `json:"books"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Invalid request body.", err)
	}
	out, err := s.Create(e.Request.Context(), me, CreateInput{Name: body.Name, Platform: body.Platform, Books: body.Books, Origin: household.RequestOrigin(e)})
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusCreated, out)
}

func (s *Service) rename(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Invalid request body.", err)
	}
	d, err := s.Rename(e.Request.Context(), me, e.Request.PathValue("id"), body.Name)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, d)
}

func (s *Service) revoke(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	if err := s.Revoke(e.Request.Context(), me, e.Request.PathValue("id")); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) listAll(e *core.RequestEvent) error {
	if _, err := household.RequireAdmin(e); err != nil {
		return err
	}
	out, err := s.ListAll(e.Request.Context())
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

// setup serves the Apple profile to whoever holds the token (no sign-in: the QR code is the credential), once. Without
// a server address the profile names the address the phone used to fetch it, which is the one its QR code held.
func (s *Service) setup(e *core.RequestEvent) error {
	data, err := s.Profile(e.Request.Context(), e.Request.PathValue("token"), household.RequestOrigin(e))
	if err != nil {
		return fail(e, err)
	}
	h := e.Response.Header()
	h.Set("Content-Type", "application/x-apple-aspen-config")
	h.Set("Content-Disposition", `attachment; filename="Harbour.mobileconfig"`)
	h.Set("Cache-Control", "no-store")
	_, err = e.Response.Write(data)
	return err
}

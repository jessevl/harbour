// @file routes_accounts.go
// @description The HTTP handlers of docs/api/mail.md for accounts and discovery: POST /api/mail/discover, GET and POST /api/mail/accounts, PATCH and DELETE /api/mail/accounts/{id} and POST /api/mail/accounts/{id}/sync. Each starts with household.Require; kids, helpers and guests get 403.
// Used by: internal/server (registerRoutes).
//
// Account routes return account settings, not calendar or contact data, so they declare no visibility exit; the
// accounts matrix test (accounts_matrix_test.go) holds their rows for every viewer.
package mail

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/discover"
	"harbour/internal/household"
)

// maxBody bounds a JSON request of these routes.
const maxBody = 64 << 10

// RegisterRoutes binds the mail endpoints of this package.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.POST("/api/mail/discover", s.discoverHandler)
	r.GET("/api/mail/accounts", s.listAccounts)
	r.POST("/api/mail/accounts", s.createAccount)
	r.PATCH("/api/mail/accounts/{id}", s.patchAccount)
	r.DELETE("/api/mail/accounts/{id}", s.deleteAccount)
	r.POST("/api/mail/accounts/{id}/sync", s.syncAccount)
	r.GET("/api/mail/accounts/{id}/identities", s.identitiesHandler)
	registerIndexRoutes(r, s)
	registerFindingRoutes(r, s)
	registerReadRoutes(r, s)
	registerLogoRoutes(r, s)
	registerComposeRoutes(r, s)
}

// body reads a JSON body of a bounded size into v.
func body(e *core.RequestEvent, v any) error {
	e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, maxBody)
	if err := e.BindBody(v); err != nil {
		return &FieldError{"body", "The request body is not readable."}
	}
	return nil
}

// fail maps the service's errors to the API's: a bad field is 400, a failed sign-in 422 with its step, reason and
// detail, API errors pass as they are, and the rest is a 500 whose cause is logged and not shown.
func fail(e *core.RequestEvent, err error) error {
	var fe *FieldError
	var se *SignInError
	var apiErr *router.ApiError
	switch {
	case errors.As(err, &fe):
		return e.JSON(http.StatusBadRequest, map[string]any{"status": http.StatusBadRequest, "message": fe.Message, "data": map[string]any{"fields": map[string]string{fe.Field: fe.Message}}})
	case errors.As(err, &se):
		return e.JSON(http.StatusUnprocessableEntity, map[string]any{
			"status": http.StatusUnprocessableEntity, "message": "Harbour could not sign in with these details.",
			"data": map[string]any{"step": se.Step, "reason": se.Reason, "detail": se.Detail},
		})
	case errors.As(err, &apiErr):
		return apiErr
	}
	return e.InternalServerError("", err)
}

func (s *Service) discoverHandler(e *core.RequestEvent) error {
	if _, err := household.Require(e, household.RoleAdult); err != nil {
		return err
	}
	var in struct {
		Address string `json:"address"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	found, err := s.deps.Discover.Discover(e.Request.Context(), in.Address)
	if err != nil {
		var refused *discover.RefusedError
		if errors.As(err, &refused) || errors.Is(err, discover.ErrNotFound) {
			return fail(e, discoveryError(err))
		}
		return fail(e, &FieldError{"address", "Enter an e-mail address."})
	}
	out := map[string]any{
		"address": found.Address, "protocol": found.Protocol, "source": found.Source,
		"jmap": nil, "imap": fromSettings(found.IMAP), "smtp": fromSettings(found.SMTP),
		"username": found.Username, "provider": found.Provider, "note": found.Note, "sentCopy": found.SentCopy,
	}
	if found.DAV.Found() {
		out["dav"] = map[string]any{"caldav": found.DAV.CalDAV, "carddav": found.DAV.CardDAV}
	}
	if found.JMAPURL != "" {
		out["jmap"] = JMAP{URL: found.JMAPURL}
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) listAccounts(e *core.RequestEvent) error {
	p, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	out, err := s.Accounts(p)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) createAccount(e *core.RequestEvent) error {
	p, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	var in AccountInput
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	out, err := s.CreateAccount(e.Request.Context(), p, in)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusCreated, out)
}

func (s *Service) patchAccount(e *core.RequestEvent) error {
	p, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	var in AccountPatch
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	out, err := s.PatchAccount(e.Request.Context(), p, e.Request.PathValue("id"), in)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) deleteAccount(e *core.RequestEvent) error {
	p, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	var in struct {
		Address string `json:"address"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	if err := s.DeleteAccount(p, e.Request.PathValue("id"), in.Address); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) syncAccount(e *core.RequestEvent) error {
	p, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	if err := s.SyncAccount(p, e.Request.PathValue("id")); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusAccepted)
}

// identitiesHandler lists the addresses the provider itself lets a JMAP account send from (empty for IMAP and for a
// provider that cannot be reached), so Settings can show them beside the person's own aliases.
func (s *Service) identitiesHandler(e *core.RequestEvent) error {
	p, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	acc, err := s.loadAccount(p, e.Request.PathValue("id"))
	if err != nil {
		return fail(e, err)
	}
	out := []map[string]string{}
	for _, i := range s.providerIdentities(e.Request.Context(), acc) {
		if !strings.EqualFold(i.Email, acc.GetString("address")) {
			out = append(out, map[string]string{"address": i.Email, "name": i.Name})
		}
	}
	return e.JSON(http.StatusOK, out)
}

// @file routes_saved.go
// @description The HTTP handlers of saved searches (docs/api/mail.md, "Saved searches") and saved replies (docs/api/compose.md, "Saved replies"). Each starts with household.Require (adults only; kids, helpers and guests have no mail).
// Used by: routes_index.go (registerIndexRoutes).
package mail

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func registerSavedRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/mail/searches", s.savedSearchesHandler)
	r.POST("/api/mail/searches", s.saveSearchHandler)
	r.DELETE("/api/mail/searches/{id}", s.deleteSavedSearchHandler)
	r.GET("/api/mail/replies", s.savedRepliesHandler)
	r.POST("/api/mail/replies", s.saveReplyHandler(false))
	r.PATCH("/api/mail/replies/{id}", s.saveReplyHandler(true))
	r.DELETE("/api/mail/replies/{id}", s.deleteReplyHandler)
}

func (s *Service) savedSearchesHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	out, err := s.SavedSearches(p)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) saveSearchHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in savedSearchInput
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	v, made, err := s.SaveSearch(p, in)
	if err != nil {
		return fail(e, err)
	}
	if made {
		return e.JSON(http.StatusCreated, v)
	}
	return e.JSON(http.StatusOK, v)
}

func (s *Service) deleteSavedSearchHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	if err := s.DeleteSavedSearch(p, e.Request.PathValue("id")); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) savedRepliesHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	out, err := s.SavedReplies(p)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) saveReplyHandler(patch bool) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		p, err := adultOnly(e)
		if err != nil {
			return err
		}
		var in savedReplyInput
		if err := body(e, &in); err != nil {
			return fail(e, err)
		}
		id, status := "", http.StatusCreated
		if patch {
			id, status = e.Request.PathValue("id"), http.StatusOK
		}
		v, err := s.SaveReply(p, id, in)
		if err != nil {
			return fail(e, err)
		}
		return e.JSON(status, v)
	}
}

func (s *Service) deleteReplyHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	if err := s.DeleteReply(p, e.Request.PathValue("id")); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

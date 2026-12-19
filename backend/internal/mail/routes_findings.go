// @file routes_findings.go
// @description The HTTP handlers of docs/api/mail.md for findings and Add to Drift: POST /api/mail/findings/{id}/accept, /dismiss, /undo and /drift, POST /api/mail/threads/{id}/drift and GET and PUT /api/me/drift. Each starts with household.Require; the account's people act, everyone else gets a 404 for what they cannot read.
// Used by: routes_accounts.go (RegisterRoutes).
//
// The answers carry findings (event text of a mail), so they are only given to the people of the account the thread
// belongs to; the matrix rows are in mail_findings_matrix_test.go.
package mail

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func registerFindingRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.POST("/api/mail/findings/{id}/accept", s.acceptHandler)
	r.POST("/api/mail/findings/{id}/dismiss", s.findingHandler("dismiss"))
	r.POST("/api/mail/findings/{id}/undo", s.findingHandler("undo"))
	r.POST("/api/mail/findings/{id}/drift", s.driftFindingHandler)
	r.POST("/api/mail/threads/{id}/drift", s.driftThreadHandler)
	r.GET("/api/me/drift", s.getDriftHandler)
	r.PUT("/api/me/drift", s.putDriftHandler)
}

func (s *Service) acceptHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in AcceptInput
	if e.Request.ContentLength != 0 {
		if err := body(e, &in); err != nil {
			return fail(e, err)
		}
	}
	f, err := s.AcceptFinding(e.Request.Context(), p, e.Request.PathValue("id"), in)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, f)
}

func (s *Service) findingHandler(action string) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		p, err := adultOnly(e)
		if err != nil {
			return err
		}
		var f FindingView
		if action == "dismiss" {
			f, err = s.DismissFinding(e.Request.Context(), p, e.Request.PathValue("id"))
		} else {
			f, err = s.UndoFinding(e.Request.Context(), p, e.Request.PathValue("id"))
		}
		if err != nil {
			return reply(e, err)
		}
		return e.JSON(http.StatusOK, f)
	}
}

func (s *Service) driftFindingHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	out, err := s.DriftFinding(e.Request.Context(), p, e.Request.PathValue("id"))
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) driftThreadHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	out, err := s.DriftThread(e.Request.Context(), p, e.Request.PathValue("id"))
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) getDriftHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, s.GetDrift(p))
}

func (s *Service) putDriftHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		URL string `json:"url"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	out, err := s.SetDrift(p, in.URL)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

// @file routes_rules.go
// @description The HTTP handlers of docs/api/mail.md's Rules: the rules overview (the caller's list, then the Home mailbox's, built-in rules included), making, changing, ordering and deleting a rule, and applying a rule's folder move to the last 30 days. Each starts with household.Require (adults only).
// Used by: routes_index.go (registerIndexRoutes).
package mail

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func registerRuleRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/mail/rules", s.listRulesHandler)
	r.POST("/api/mail/rules", s.saveRuleHandler(false))
	r.POST("/api/mail/rules/order", s.orderRulesHandler)
	r.PATCH("/api/mail/rules/{id}", s.saveRuleHandler(true))
	r.DELETE("/api/mail/rules/{id}", s.deleteRuleHandler)
	r.POST("/api/mail/rules/{id}/apply", s.applyRuleHandler)
}

func (s *Service) listRulesHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	out, err := s.ListRules(p)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) saveRuleHandler(patch bool) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		p, err := adultOnly(e)
		if err != nil {
			return err
		}
		var in ruleInput
		if err := body(e, &in); err != nil {
			return fail(e, err)
		}
		id := ""
		if patch {
			id = e.Request.PathValue("id")
		}
		v, err := s.SaveRule(e.Request.Context(), p, id, in)
		if err != nil {
			return reply(e, err)
		}
		status := http.StatusOK
		if !patch {
			status = http.StatusCreated
		}
		return e.JSON(status, v)
	}
}

func (s *Service) orderRulesHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := body(e, &in); err != nil {
		return fail(e, err)
	}
	out, err := s.OrderRules(e.Request.Context(), p, in.IDs)
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) deleteRuleHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	if err := s.DeleteRule(e.Request.Context(), p, e.Request.PathValue("id")); err != nil {
		return reply(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) applyRuleHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	if err := s.QueueApplyRule(e.Request.Context(), p, e.Request.PathValue("id")); err != nil {
		return reply(e, err)
	}
	return e.NoContent(http.StatusAccepted)
}

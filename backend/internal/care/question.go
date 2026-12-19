// @file question.go
// @description Question: care's answer to Today's open question (family.CareToday): a handoff nobody has, today or tomorrow, for an adult.
// Used by: internal/family (SetCare), wired in internal/server.
package care

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/engine"
	"harbour/internal/care/model"
	"harbour/internal/family"
)

// Question is the first handoff with nobody, of the day and the next one. Kids and helpers get none.
func (s *Service) Question(ctx context.Context, viewer *core.Record, day time.Time) (*family.Question, error) {
	if viewer == nil || viewer.GetString("role") != model.RoleAdult {
		return nil, nil
	}
	d := model.DateOf(day)
	w, err := s.load(ctx, nil, d, d.AddDays(1))
	if err != nil {
		return nil, err
	}
	for _, date := range []model.Date{d, d.AddDays(1)} {
		for _, h := range engine.Day(w.In, date).Handoffs {
			if h.By == "" && h.State != model.HandoffDone {
				verb := "picks up"
				if h.Kind == "drop" {
					verb = "drops off"
				}
				return &family.Question{Kind: "care", Text: "Nobody " + verb + " " + w.names(h.Children) + " at " + string(h.Time), Date: string(date), Action: "open-care"}, nil
			}
		}
	}
	return nil, nil
}

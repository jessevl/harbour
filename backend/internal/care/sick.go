// @file sick.go
// @description Sick days (docs/api/care.md, "Sick days"): who can stay with an ill child, and applying the choice: a sick override, the child's handoffs moved (or kept), an ask to the helpers who would stay, and the prepared mails to the places.
// Used by: routes.go.
//
// A sick day is never a swap: the sick override has reason "sick".
package care

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/engine"
	"harbour/internal/care/model"
)

func (s *Service) getSick(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	today, err := s.today()
	if err != nil {
		return fail(e, err)
	}
	date, err := queryDate(e, "date", today)
	if err != nil {
		return err
	}
	child := e.Request.URL.Query().Get("child")
	w, err := s.load(e.Request.Context(), e.Auth, date.AddDays(-1), date.AddDays(1))
	if err != nil {
		return fail(e, err)
	}
	if w.role(child) != model.RoleKid {
		return badField("child", "must be a kid of the household")
	}
	return e.JSON(http.StatusOK, engine.Sick(w.In, child, date, e.Auth.Id))
}

func (s *Service) postSick(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var req model.SickRequest
	if err := e.BindBody(&req); err != nil {
		return badField("body", "must be JSON")
	}
	if !validDate(req.Date) {
		return badField("date", "must be a date, YYYY-MM-DD")
	}
	ctx := e.Request.Context()
	w, err := s.load(ctx, nil, req.Date.AddDays(-366), req.Date.AddDays(366))
	if err == nil {
		err = s.withEvents(ctx, w, e.Auth, req.Date.AddDays(-1), req.Date.AddDays(1))
	}
	if err != nil {
		return fail(e, err)
	}
	if w.role(req.Child) != model.RoleKid {
		return badField("child", "must be a kid of the household")
	}
	s.withContacts(ctx, w, req.Stays.Helpers...)
	if req.Stays.Kind == "helper" && !w.helperIDs(req.Stays.Helpers) {
		return badField("stays", "name contacts of the Family book")
	}
	changes, err := engine.ApplySick(w.In, req)
	switch {
	case errors.Is(err, engine.ErrNothingToReplace):
		return badField("child", w.name(req.Child)+" has no care at a place on that day")
	case err != nil:
		return badField("stays", err.Error())
	}
	var askRec *core.Record
	err = s.app.RunInTransaction(func(tx core.App) error {
		ov := changes.Override
		if changes.Ask != nil {
			text := "Can you stay with " + w.name(req.Child) + " on " + dateWords(req.Date) + "? " + w.name(req.Child) + " is ill."
			var err error
			askRec, err = createAsk(tx, newAsk{From: p.ID, To: changes.Ask.To, Kind: "sick", Date: req.Date, Children: []string{req.Child}, Text: text, Target: askTarget{Child: req.Child}})
			if err != nil {
				return err
			}
			ov.Ask = askRec.Id
		}
		rec, err := newRecord(tx, tOverrides)
		if err != nil {
			return err
		}
		setOverride(rec, ov, p.ID)
		if err := tx.Save(rec); err != nil {
			return err
		}
		for _, h := range changes.Handoffs {
			hr, err := newRecord(tx, tHandoffs)
			if err != nil {
				return err
			}
			setHandoff(hr, h, p.ID)
			if err := tx.Save(hr); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	out := map[string]any{}
	involved := []string{req.Child}
	if askRec != nil {
		s.dispatchAsk(ctx, askRec.Id)
		s.publishAsk(askRec.Id)
		fresh, _ := s.app.FindRecordById(tAsks, askRec.Id)
		out["ask"] = askView(fresh)
		involved = append(involved, changes.Ask.To...)
	}
	drafts := []map[string]any{}
	for _, m := range changes.Mails {
		d, err := s.makeDraft(ctx, p.ID, sickMail(w, m, req.Child, req.Date, w.Today, w.fullName(p.ID)))
		if err != nil {
			return fail(e, err)
		}
		drafts = append(drafts, d)
	}
	if len(drafts) > 0 {
		for k, v := range drafts[0] {
			out[k] = v
		}
		out["drafts"] = drafts
	}
	s.publish(req.Date, req.Date, involved...)
	fresh, err := s.load(ctx, nil, req.Date.AddDays(-366), req.Date.AddDays(366))
	if err != nil {
		return fail(e, err)
	}
	out["day"] = engine.Day(fresh.In, req.Date)
	return e.JSON(http.StatusCreated, out)
}

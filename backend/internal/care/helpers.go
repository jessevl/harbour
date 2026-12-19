// @file helpers.go
// @description Away days (docs/api/care.md, "Away days"): a contact's, and adults' too, since away days are for everyone. Adults mark them; contacts have no sign-in.
// Used by: routes.go.
package care

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/model"
)

// awayBody is the body of POST /api/care/away: who is away (`people`, or `helpers` as it was called when only helpers
// had away days) and the days.
type awayBody struct {
	People  []string   `json:"people"`
	Helpers []string   `json:"helpers"`
	From    model.Date `json:"from"`
	To      model.Date `json:"to"`
}

// createAway stores away days. An adult may mark any adult or contact away (themselves included). Kids have no away
// days: the plan never names them for a drop-off or pick-up.
func (s *Service) createAway(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var b awayBody
	if err := e.BindBody(&b); err != nil {
		return badField("body", "must be JSON")
	}
	people := b.People
	if len(people) == 0 {
		people = b.Helpers
	}
	if !validDate(b.From) || !validDate(b.To) || b.To < b.From {
		return badField("to", "from and to must be dates, YYYY-MM-DD, in order")
	}
	ctx := e.Request.Context()
	w, err := s.load(ctx, nil, b.From, b.To)
	if err != nil {
		return fail(e, err)
	}
	s.withContacts(ctx, w, people...)
	if !w.awayIDs(people) {
		return badField("people", "must be adults of the household or contacts in the Family book")
	}
	rec, err := newRecord(s.app, tAway)
	if err != nil {
		return fail(e, err)
	}
	rec.Set("helpers", people)
	rec.Set("from", string(b.From))
	rec.Set("to", string(b.To))
	rec.Set("createdBy", p.ID)
	if err := s.app.Save(rec); err != nil {
		return fail(e, err)
	}
	s.publish(b.From, b.To, people...)
	return e.JSON(http.StatusCreated, map[string]any{"id": rec.Id, "people": people, "helpers": people, "from": b.From, "to": b.To})
}

// awayIDs checks that every id is an adult of the household or a contact, once each.
func (w *World) awayIDs(ids []string) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			return false
		}
		seen[id] = true
		if r := w.role(id); r != model.RoleContact && r != model.RoleAdult {
			return false
		}
	}
	return len(ids) > 0
}

func (s *Service) deleteAway(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	rec, err := s.app.FindRecordById(tAway, e.Request.PathValue("id"))
	if err != nil {
		return notFound("Away days")
	}
	a := awayOf(rec)
	if err := s.app.Delete(rec); err != nil {
		return fail(e, err)
	}
	s.publish(a.From, a.To, a.Helpers...)
	return e.NoContent(http.StatusNoContent)
}

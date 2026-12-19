// @file overrides.go
// @description Overrides and swaps (docs/api/care.md, "Changing a day"): one-off changes of a child's day (an extra day, a sports day that ends early), removing them, and Swap this day with its clash check.
// Used by: routes.go.
//
// A swap is two paired overrides: the block leaves one date and lands on another with the same times and handoffs. Swaps
// are unlimited; one is refused only when it would overlap a block it does not replace. Sick days are never swaps.
package care

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/engine"
	"harbour/internal/care/model"
)

// OverrideJSON is an override as the API carries it.
type OverrideJSON struct {
	model.Override
	Updated string `json:"updated"`
}

func overrideView(r *core.Record) OverrideJSON {
	return OverrideJSON{Override: overrideOf(r), Updated: r.GetString("updated")}
}

// validateBlock checks a block an override adds, by the rules for a rule's block.
func (s *Service) validateBlock(w *World, child string, date model.Date, b *model.BlockSpec) error {
	if len(b.Halves) == 0 {
		if b.From < w.In.Day.Midday {
			b.Halves = append(b.Halves, model.HalfAM)
		}
		if b.To > w.In.Day.Midday {
			b.Halves = append(b.Halves, model.HalfPM)
		}
	}
	r := model.Rule{Child: child, Weekday: date.Weekday(), Kind: b.Kind, Place: b.Place, People: b.People, Halves: b.Halves, From: b.From, To: b.To, Weeks: "every", Start: date, End: date, Drop: b.Drop, Pick: b.Pick}
	return s.validateRule(w, &r, "block.")
}

// overrideBody is the body of POST /api/care/overrides.
type overrideBody struct {
	Date       model.Date       `json:"date"`
	Child      string           `json:"child"`
	Reason     string           `json:"reason"`
	Replaces   []string         `json:"replaces"`
	Block      *model.BlockSpec `json:"block"`
	AllowClash bool             `json:"allowClash"`
}

func (s *Service) createOverride(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var b overrideBody
	if err := e.BindBody(&b); err != nil {
		return badField("body", "must be JSON")
	}
	if b.Reason != model.ReasonExtra && b.Reason != model.ReasonEvent {
		return badField("reason", `must be "extra" or "event": swaps, sick days and covers have their own endpoints`)
	}
	if !validDate(b.Date) {
		return badField("date", "must be a date, YYYY-MM-DD")
	}
	w, err := s.load(e.Request.Context(), nil, b.Date.AddDays(-7), b.Date.AddDays(7))
	if err != nil {
		return fail(e, err)
	}
	if w.role(b.Child) != model.RoleKid {
		return badField("child", "must be a kid of the household")
	}
	if b.Block == nil && len(b.Replaces) == 0 {
		return badField("block", "an override adds a block, removes some, or both")
	}
	if b.Block != nil {
		if err := s.validateBlock(w, b.Child, b.Date, b.Block); err != nil {
			return err
		}
	}
	if b.Replaces == nil {
		b.Replaces = []string{}
	}
	ov := model.Override{ID: "new", Date: b.Date, Child: b.Child, Reason: b.Reason, Replaces: b.Replaces, Block: b.Block}
	if !b.AllowClash {
		if clashes := engine.Clashes(w.In, nil, []model.Override{ov}); len(clashes) > 0 {
			return conflict("This block overlaps another block of the child.", map[string]any{"clashes": clashes})
		}
	}
	rec, err := newRecord(s.app, tOverrides)
	if err != nil {
		return fail(e, err)
	}
	setOverride(rec, ov, p.ID)
	if err := s.app.Save(rec); err != nil {
		return fail(e, err)
	}
	s.publish(b.Date, b.Date, b.Child)
	return e.JSON(http.StatusCreated, overrideView(rec))
}

func (s *Service) deleteOverride(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	rec, err := s.app.FindRecordById(tOverrides, e.Request.PathValue("id"))
	if err != nil {
		return notFound("Override")
	}
	o := overrideOf(rec)
	asks := []string{}
	err = s.app.RunInTransaction(func(tx core.App) error {
		if o.Pair != "" {
			if pair, err := tx.FindRecordById(tOverrides, o.Pair); err == nil {
				if err := tx.Delete(pair); err != nil {
					return err
				}
			}
		}
		if o.Ask != "" {
			if ask, err := tx.FindRecordById(tAsks, o.Ask); err == nil {
				asks = append(asks, ask.Id)
				ask.Set("state", model.AskWithdrawn)
				if err := tx.Save(ask); err != nil {
					return err
				}
			}
		}
		return tx.Delete(rec)
	})
	if err != nil {
		return fail(e, err)
	}
	s.publish(o.Date, o.Date, o.Child)
	for _, id := range asks {
		s.publishAsk(id)
	}
	return e.NoContent(http.StatusNoContent)
}

// swapBody is the body of POST /api/care/swap.
type swapBody struct {
	Child    string     `json:"child"`
	Rule     string     `json:"rule"`
	From     model.Date `json:"from"`
	To       model.Date `json:"to"`
	Replaces []string   `json:"replaces"`
}

func (s *Service) swap(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var b swapBody
	if err := e.BindBody(&b); err != nil {
		return badField("body", "must be JSON")
	}
	if !validDate(b.From) || !validDate(b.To) || b.From == b.To {
		return badField("to", "from and to must be two different dates")
	}
	lo, hi := b.From, b.To
	if lo > hi {
		lo, hi = hi, lo
	}
	w, err := s.load(e.Request.Context(), nil, lo.AddDays(-366), hi.AddDays(366))
	if err != nil {
		return fail(e, err)
	}
	if !containsInt(w.In.Day.Weekdays, b.To.Weekday()) {
		return badField("to", "is not a care weekday")
	}
	var block *model.Block
	for _, bl := range engine.Day(w.In, b.From).Blocks {
		if bl.Child == b.Child && bl.Rule == model.Opt(b.Rule) {
			bl := bl
			block = &bl
		}
	}
	if block == nil {
		return badField("rule", "does not run for this child on the from date")
	}
	spec := &model.BlockSpec{Kind: block.Kind, Place: block.Place, People: block.People, Halves: block.Halves, From: block.From, To: block.To, Label: block.Label, Where: block.Where}
	for _, r := range w.In.Rules {
		if r.ID == b.Rule {
			spec.Drop, spec.Pick = r.Drop, r.Pick
		}
	}
	if b.Replaces == nil {
		b.Replaces = []string{}
	}
	away := model.Override{ID: "swap-from", Date: b.From, Child: b.Child, Reason: model.ReasonSwap, Replaces: []string{b.Rule}}
	land := model.Override{ID: "swap-to", Date: b.To, Child: b.Child, Reason: model.ReasonSwap, Replaces: b.Replaces, Block: spec}
	if clashes := engine.Clashes(w.In, nil, []model.Override{away, land}); len(clashes) > 0 {
		return conflict("The swapped day would overlap another block.", map[string]any{"clashes": clashes})
	}
	var recs []*core.Record
	err = s.app.RunInTransaction(func(tx core.App) error {
		for _, o := range []model.Override{away, land} {
			rec, err := newRecord(tx, tOverrides)
			if err != nil {
				return err
			}
			o.ID = ""
			setOverride(rec, o, p.ID)
			if err := tx.Save(rec); err != nil {
				return err
			}
			recs = append(recs, rec)
		}
		recs[0].Set("pair", recs[1].Id)
		recs[1].Set("pair", recs[0].Id)
		for _, rec := range recs {
			if err := tx.Save(rec); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	s.publish(lo, hi, b.Child)
	return e.JSON(http.StatusCreated, map[string]any{"overrides": []OverrideJSON{overrideView(recs[0]), overrideView(recs[1])}})
}

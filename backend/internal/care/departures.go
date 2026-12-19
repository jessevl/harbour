// @file departures.go
// @description People who leave: when a person is deleted or a helper stops being one, their drop-offs and pick-ups from today on (rules, one-off blocks, stored handoffs and day changes) become open ("Who?"); the past stays as it was.
// Used by: routes.go (RegisterHooks).
//
// A rule or a weekly handoff that began before today ends yesterday and a copy without the person starts today, so the
// past keeps its shape (the same way a change "from a date on" does). The plan's events are written once afterwards.
package care

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/model"
)

// RegisterHooks opens the care of a person who leaves the household.
func RegisterHooks(app core.App, s *Service) {
	app.OnRecordAfterDeleteSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		if err := s.OpenHandoffsOf(e.Record.Id); err != nil {
			e.App.Logger().Warn("care: opening the care of a person who left failed", "error", err.Error())
		}
		return e.Next()
	})
}

// OpenHandoffsOf makes the person's drop-offs and pick-ups from today on open.
func (s *Service) OpenHandoffsOf(person string) error {
	today, err := s.today()
	if err != nil {
		return err
	}
	changed := false
	err = s.app.RunInTransaction(func(tx core.App) error {
		var rules []*core.Record
		if err := tx.RecordQuery(tRules).AndWhere(dbx.NewExp("(`end` = '' OR `end` >= {:t}) AND (`drop` LIKE {:p} OR `pick` LIKE {:p})", dbx.Params{"t": string(today), "p": "%" + person + "%"})).All(&rules); err != nil {
			return fmt.Errorf("find rules of %s: %w", person, err)
		}
		for _, rec := range rules {
			r := ruleOf(rec)
			drop, pick := clearRef(&r.Drop, person), clearRef(&r.Pick, person)
			if !drop && !pick {
				continue
			}
			changed = true
			if err := s.splitRule(tx, rec, r, today); err != nil {
				return err
			}
		}
		var hs []*core.Record
		if err := tx.RecordQuery(tHandoffs).AndWhere(dbx.NewExp("`by` = {:p} AND ((`date` != '' AND `date` >= {:t}) OR (`date` = '' AND (`end` = '' OR `end` >= {:t})))", dbx.Params{"p": person, "t": string(today)})).All(&hs); err != nil {
			return fmt.Errorf("find handoffs of %s: %w", person, err)
		}
		for _, rec := range hs {
			changed = true
			h := handoffOf(rec)
			if h.Date == "" && h.Start != "" && h.Start < today {
				old := h
				old.End = today.AddDays(-1)
				setHandoff(rec, old, "")
				if err := tx.Save(rec); err != nil {
					return fmt.Errorf("end handoff %s: %w", rec.Id, err)
				}
				nr, err := newRecord(tx, tHandoffs)
				if err != nil {
					return err
				}
				h.Start, h.By = today, ""
				setHandoff(nr, h, "")
				rec = nr
			} else {
				h.By = ""
				setHandoff(rec, h, "")
			}
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("open handoff %s: %w", rec.Id, err)
			}
		}
		var ovs []*core.Record
		if err := tx.RecordQuery(tOverrides).AndWhere(dbx.NewExp("`date` >= {:t} AND `block` LIKE {:p}", dbx.Params{"t": string(today), "p": "%" + person + "%"})).All(&ovs); err != nil {
			return fmt.Errorf("find overrides of %s: %w", person, err)
		}
		for _, rec := range ovs {
			o := overrideOf(rec)
			if o.Block == nil {
				continue
			}
			drop, pick := clearRef(&o.Block.Drop, person), clearRef(&o.Block.Pick, person)
			if !drop && !pick {
				continue
			}
			changed = true
			setOverride(rec, o, "")
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("open override %s: %w", rec.Id, err)
			}
		}
		var marks []*core.Record
		if err := tx.RecordQuery(tMarks).AndWhere(dbx.NewExp("`by` = {:p} AND `date` >= {:t}", dbx.Params{"p": person, "t": string(today)})).All(&marks); err != nil {
			return fmt.Errorf("find marks of %s: %w", person, err)
		}
		for _, rec := range marks {
			changed = true
			rec.Set("by", whoUnset)
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("open mark %s: %w", rec.Id, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if changed {
		s.publish(today, "")
	}
	return nil
}

// clearRef empties the handoff's person when it is the person's and says whether it did.
func clearRef(ref **model.HandoffRef, person string) bool {
	if *ref == nil || string((*ref).By) != person {
		return false
	}
	next := **ref
	next.By, next.State = "", ""
	*ref = &next
	return true
}

// splitRule saves the rule with the person cleared from today on: in place when it starts today or later, else the old
// rule ends yesterday and a copy without the person starts today.
func (s *Service) splitRule(tx core.App, rec *core.Record, next model.Rule, today model.Date) error {
	if next.Start >= today {
		setRule(rec, next, "")
		return tx.Save(rec)
	}
	old := ruleOf(rec)
	old.End = today.AddDays(-1)
	setRule(rec, old, "")
	if err := tx.Save(rec); err != nil {
		return fmt.Errorf("end rule %s: %w", rec.Id, err)
	}
	nr, err := newRecord(tx, tRules)
	if err != nil {
		return err
	}
	next.Start = today
	setRule(nr, next, rec.GetString("createdBy"))
	return tx.Save(nr)
}

// @file rulesreplace.go
// @description Replacing a series from a date (PUT /api/care/series/{series}), the count of hand-changed drop-offs and pick-ups that go with a replacement or an ending (?dryRun=1), and the plan without a series for the preview.
// Used by: routes.go, rules.go.
//
// A replacement ends the series' rules the day before `fromDate` and starts the new rules on it in the same series, in
// one transaction; the plan's events are written once afterwards. A one-day change (a mark on a leg) stays where the
// date still has a leg of the same child, weekday and kind, and moves to the new rule; the others go with the old rule.
package care

import (
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/engine"
	"harbour/internal/care/model"
)

// replaceBody is the body of PUT /api/care/series/{series}.
type replaceBody struct {
	FromDate   model.Date   `json:"fromDate"`
	Rules      []model.Rule `json:"rules"`
	AllowClash bool         `json:"allowClash"`
}

// cutSeries is the plan without the series from the date on: its rules that start on or after it are left out, the
// others end the day before. With no date the whole series is left out.
func cutSeries(rules []model.Rule, series string, from model.Date) []model.Rule {
	out := make([]model.Rule, 0, len(rules))
	for _, r := range rules {
		if series == "" || r.Series != series {
			out = append(out, r)
			continue
		}
		if from == "" || r.Start >= from {
			continue
		}
		if r.End == "" || r.End >= from {
			r.End = from.AddDays(-1)
		}
		out = append(out, r)
	}
	return out
}

// changedMarks are the marks on legs of the rule from the date on (all dates when from is empty).
func (s *Service) changedMarks(rule *core.Record, from model.Date) ([]*core.Record, error) {
	var marks []*core.Record
	q := s.app.RecordQuery(tMarks).AndWhere(dbx.NewExp("`leg` LIKE {:p}", dbx.Params{"p": "r:" + rule.Id + ":%"}))
	if from != "" {
		q = q.AndWhere(dbx.NewExp("`date` >= {:d}", dbx.Params{"d": string(from)}))
	}
	if err := q.All(&marks); err != nil {
		return nil, fmt.Errorf("find marks of rule %s: %w", rule.Id, err)
	}
	return marks, nil
}

func isHandChange(m *core.Record) bool {
	mk := markOf(m)
	return mk.PersonSet || mk.Time != ""
}

// legParts splits "r:<rule>:<date>:<kind>".
func legParts(leg string) (date model.Date, kind string, ok bool) {
	p := strings.Split(leg, ":")
	if len(p) != 4 || p[0] != "r" {
		return "", "", false
	}
	return model.Date(p[2]), p[3], true
}

// heir is the new rule that takes over a one-day change of an old rule: same child and weekday, with the same kind of
// handoff (any kind when kind is empty).
func heir(old *core.Record, kind string, next []model.Rule, ids []string) (string, bool) {
	for i, r := range next {
		if r.Child != old.GetString("child") || r.Weekday != old.GetInt("weekday") {
			continue
		}
		if (kind == "drop" && r.Drop == nil) || (kind == "pick" && r.Pick == nil) {
			continue
		}
		return ids[i], true
	}
	return "", false
}

func (s *Service) replaceSeries(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	series := e.Request.PathValue("series")
	recs, err := s.seriesRecords(series)
	if err != nil || len(recs) == 0 {
		return notFound("Series")
	}
	var b replaceBody
	if err := e.BindBody(&b); err != nil || len(b.Rules) == 0 {
		return badField("rules", "give at least one rule")
	}
	if !validDate(b.FromDate) {
		return badField("fromDate", "must be a date, YYYY-MM-DD")
	}
	w, err := s.load(e.Request.Context(), nil, b.FromDate.AddDays(-7), b.FromDate.AddDays(400))
	if err != nil {
		return fail(e, err)
	}
	next := make([]model.Rule, len(b.Rules))
	for i, in := range b.Rules {
		r := in
		r.ID, r.Series, r.Start, r.Draft = fmt.Sprintf("new-%d", i), series, b.FromDate, false
		if r.Weeks == "" {
			r.Weeks = "every"
		}
		if err := s.validateRule(w, &r, fmt.Sprintf("rules[%d].", i)); err != nil {
			return err
		}
		next[i] = r
	}
	if e.Request.URL.Query().Get("dryRun") != "" {
		n, err := s.countGoing(e.Request.Context(), recs, b.FromDate, next)
		if err != nil {
			return fail(e, err)
		}
		return e.JSON(http.StatusOK, map[string]int{"changed": n})
	}
	// A helper who already does a day of the old series is not asked again for it: the asks come from the plan as it was.
	asks := engine.Preview(w.In, next).Asks
	markAsked(next, asks)
	w.In.Rules = cutSeries(w.In.Rules, series, b.FromDate)
	if !b.AllowClash {
		if clashes := engine.Clashes(w.In, next, nil); len(clashes) > 0 {
			return conflict("These blocks overlap another block of the child.", map[string]any{"clashes": clashes})
		}
	}
	var saved, askRecs []*core.Record
	err = s.app.RunInTransaction(func(tx core.App) error {
		for _, rec := range recs {
			if model.Date(rec.GetString("start")) >= b.FromDate {
				continue // deleted once its changes have moved
			}
			if end := rec.GetString("end"); end == "" || model.Date(end) >= b.FromDate {
				rec.Set("end", string(b.FromDate.AddDays(-1)))
				if err := tx.Save(rec); err != nil {
					return fmt.Errorf("end rule %s: %w", rec.Id, err)
				}
			}
		}
		ids := make([]string, len(next))
		for i, r := range next {
			rec, err := newRecord(tx, tRules)
			if err != nil {
				return err
			}
			r.ID = ""
			setRule(rec, r, p.ID)
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("save rule: %w", err)
			}
			saved = append(saved, rec)
			ids[i] = rec.Id
		}
		if err := s.moveChanges(tx, recs, b.FromDate, next, ids); err != nil {
			return err
		}
		for _, rec := range recs {
			if model.Date(rec.GetString("start")) >= b.FromDate {
				if err := tx.Delete(rec); err != nil {
					return fmt.Errorf("delete rule %s: %w", rec.Id, err)
				}
			}
		}
		for _, pa := range asks {
			a := newAsk{From: p.ID, To: pa.To, Kind: "rule", Date: pa.From, Children: []string{next[0].Child}}
			a.Text, a.Target = ruleAskText(w, next, saved, pa)
			rec, err := createAsk(tx, a)
			if err != nil {
				return err
			}
			askRecs = append(askRecs, rec)
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	out := struct {
		Rules []ruleJSON `json:"rules"`
		Asks  []AskJSON  `json:"asks"`
	}{Rules: []ruleJSON{}, Asks: []AskJSON{}}
	for _, r := range saved {
		out.Rules = append(out.Rules, ruleView(r))
	}
	for _, rec := range askRecs {
		s.dispatchAsk(e.Request.Context(), rec.Id)
		s.publishAsk(rec.Id)
		fresh, _ := s.app.FindRecordById(tAsks, rec.Id)
		out.Asks = append(out.Asks, askView(fresh))
	}
	s.publish(b.FromDate, "", next[0].Child)
	return e.JSON(http.StatusOK, out)
}

// moveChanges hands the one-day changes (marks) on later dates of the old rules to the rules that replace them, and
// removes the ones that have no heir; a one-off day's `replaces` list follows the same way.
func (s *Service) moveChanges(tx core.App, old []*core.Record, from model.Date, next []model.Rule, ids []string) error {
	for _, rule := range old {
		marks, err := s.changedMarks(rule, from)
		if err != nil {
			return err
		}
		for _, m := range marks {
			d, kind, ok := legParts(m.GetString("leg"))
			if !ok {
				continue
			}
			id, kept := heir(rule, kind, next, ids)
			if !kept || d.Weekday() != rule.GetInt("weekday") {
				if err := tx.Delete(m); err != nil {
					return fmt.Errorf("delete mark: %w", err)
				}
				continue
			}
			m.Set("leg", "r:"+id+":"+string(d)+":"+kind)
			if err := tx.Save(m); err != nil {
				return fmt.Errorf("move mark: %w", err)
			}
		}
		var ovs []*core.Record
		if err := tx.RecordQuery(tOverrides).AndWhere(dbx.NewExp("`date` >= {:d} AND `replaces` LIKE {:p}", dbx.Params{"d": string(from), "p": "%" + rule.Id + "%"})).All(&ovs); err != nil {
			return fmt.Errorf("find overrides of rule %s: %w", rule.Id, err)
		}
		for _, ov := range ovs {
			repl := strList(ov, "replaces")
			for i, id := range repl {
				if id != rule.Id {
					continue
				}
				if nid, kept := heir(rule, "", next, ids); kept {
					repl[i] = nid
				}
			}
			ov.Set("replaces", repl)
			if err := tx.Save(ov); err != nil {
				return fmt.Errorf("move override: %w", err)
			}
		}
	}
	return nil
}

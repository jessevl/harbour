// @file rules.go
// @description The plan's rules (docs/api/care.md, "The plan"): create (with series, drafts, clash refusal and "asked on save"), change and end by rule or series (from a date on, the past keeps its shape), delete, and the live preview of Add care.
// Used by: routes.go.
//
// A change "from a date on" ends the old rule the day before and starts a new one, so the past keeps its shape. In a
// body, `from` is the effective date when it looks like a date and the rule's start time when it looks like HH:MM.
package care

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/care/engine"
	"harbour/internal/care/kinds"
	"harbour/internal/care/model"
)

// ruleJSON is a rule as the API carries it: the engine's rule and when it was last changed.
type ruleJSON struct {
	model.Rule
	Updated string `json:"updated"`
}

func ruleView(r *core.Record) ruleJSON {
	return ruleJSON{Rule: ruleOf(r), Updated: r.GetString("updated")}
}

func (s *Service) validateRule(w *World, r *model.Rule, at string) error {
	field := func(name, msg string) error { return badField(at+name, msg) }
	named := append([]string{}, r.People...)
	for _, ref := range []*model.HandoffRef{r.Drop, r.Pick} {
		if ref != nil {
			named = append(named, string(ref.By))
		}
	}
	s.withContacts(context.Background(), w, named...)
	if w.role(r.Child) != model.RoleKid {
		return field("child", "must be a kid of the household")
	}
	k, ok := kinds.Lookup(r.Kind)
	if !ok {
		return field("kind", "is not a care kind")
	}
	if atOurHome(r.Kind) {
		r.Drop, r.Pick = nil, nil // care at home has no drop-off or pick-up: they are left out, not refused
	}
	switch {
	case k.PlaceKind:
		found := false
		for _, p := range w.In.Places {
			if p.ID == r.Place && p.Kind == r.Kind {
				found = true
			}
		}
		if !found {
			return field("place", "a "+r.Kind+" block needs a place of that kind")
		}
	case r.Kind == kinds.KindHome:
		if len(r.People) != 1 || w.role(r.People[0]) != model.RoleAdult {
			return field("people", "a home block needs one adult")
		}
	default:
		if !w.helperIDs(r.People) {
			return field("people", "a block with helpers needs contacts of the Family book")
		}
	}
	if !containsInt(w.In.Day.Weekdays, r.Weekday) {
		return field("weekday", "is not a care weekday")
	}
	if !validTime(r.From) || !validTime(r.To) || r.From >= r.To {
		return field("from", "needs times, HH:MM, with from before to")
	}
	if len(r.Halves) == 0 {
		return field("halves", "tick at least one half")
	}
	for _, h := range r.Halves {
		switch h {
		case model.HalfAM:
			if r.From >= w.In.Day.Midday {
				return field("halves", "the morning does not match the times")
			}
		case model.HalfPM:
			if r.To <= w.In.Day.Midday {
				return field("halves", "the afternoon does not match the times")
			}
		default:
			return field("halves", `must be "am" or "pm"`)
		}
	}
	switch r.Weeks {
	case "every", "A", "B":
	default:
		return field("weeks", "must be every, A or B")
	}
	if !validDate(r.Start) {
		return field("start", "must be a date, YYYY-MM-DD")
	}
	if r.End != "" && (!validDate(r.End) || r.End < r.Start) {
		return field("end", "must be a date on or after start")
	}
	for name, ref := range map[string]*model.HandoffRef{"drop": r.Drop, "pick": r.Pick} {
		if ref == nil {
			continue
		}
		if !validTime(ref.Time) {
			return field(name, "needs a time, HH:MM")
		}
		if ref.Minutes != 0 && (ref.Minutes < model.MinHandoffMinutes || ref.Minutes > model.MaxHandoffMinutes) {
			return field(name, "lasts 5 to 120 minutes")
		}
		if ref.By != "" {
			if role := w.role(string(ref.By)); role != model.RoleAdult && role != model.RoleContact {
				return field(name, "is done by an adult or a contact of the Family book")
			}
		}
	}
	return nil
}

func containsInt(list []int, n int) bool {
	for _, x := range list {
		if x == n {
			return true
		}
	}
	return false
}

// createBody is the body of POST /api/care/rules.
type createBody struct {
	Rules      []model.Rule `json:"rules"`
	Draft      bool         `json:"draft"`
	AllowClash bool         `json:"allowClash"`
	// Series (and FromDate) name a series the preview leaves out from that date on, because the rules replace it.
	Series   string     `json:"series"`
	FromDate model.Date `json:"fromDate"`
}

func (s *Service) createRules(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var b createBody
	if err := e.BindBody(&b); err != nil || len(b.Rules) == 0 {
		return badField("rules", "give at least one rule")
	}
	minStart := b.Rules[0].Start
	for _, r := range b.Rules {
		if r.Start != "" && (minStart == "" || r.Start < minStart) {
			minStart = r.Start
		}
	}
	if !validDate(minStart) {
		return badField("rules[0].start", "must be a date, YYYY-MM-DD")
	}
	w, err := s.load(e.Request.Context(), nil, minStart.AddDays(-7), minStart.AddDays(400))
	if err != nil {
		return fail(e, err)
	}
	series := core.GenerateDefaultRandomId()
	rules := make([]model.Rule, len(b.Rules))
	for i, in := range b.Rules {
		r := in
		r.ID, r.Series, r.Draft = fmt.Sprintf("new-%d", i), series, b.Draft || r.Draft
		if r.Weeks == "" {
			r.Weeks = "every"
		}
		if err := s.validateRule(w, &r, fmt.Sprintf("rules[%d].", i)); err != nil {
			return err
		}
		rules[i] = r
	}
	if !b.Draft && !b.AllowClash {
		if clashes := engine.Clashes(w.In, rules, nil); len(clashes) > 0 {
			return conflict("These blocks overlap another block of the child.", map[string]any{"clashes": clashes})
		}
	}
	var asks []model.PreviewAsk
	if !b.Draft {
		asks = engine.Preview(w.In, rules).Asks
		markAsked(rules, asks)
	}
	var saved []*core.Record
	var askRecs []*core.Record
	err = s.app.RunInTransaction(func(tx core.App) error {
		for _, r := range rules {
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
		}
		for _, pa := range asks {
			a := newAsk{From: p.ID, To: pa.To, Kind: "rule", Date: pa.From, Children: []string{rules[0].Child}}
			a.Text, a.Target = ruleAskText(w, rules, saved, pa)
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
	if !b.Draft {
		s.publish(minStart, "", rules[0].Child)
	}
	return e.JSON(http.StatusCreated, out)
}

// markAsked sets the state of the legs a helper has to answer for.
func markAsked(rules []model.Rule, asks []model.PreviewAsk) {
	for _, pa := range asks {
		for i := range rules {
			r := &rules[i]
			if !containsInt(pa.Weekdays, r.Weekday) {
				continue
			}
			ref := r.Drop
			if pa.Handoff == "pick" {
				ref = r.Pick
			}
			if ref != nil && len(pa.To) > 0 && string(ref.By) == pa.To[0] && ref.Time == pa.Time {
				ref.State = "asked"
			}
		}
	}
}

// ruleAskText words the ask and names the saved rules it is about.
func ruleAskText(w *World, rules []model.Rule, saved []*core.Record, pa model.PreviewAsk) (string, askTarget) {
	t := askTarget{}
	place, child := "", ""
	for i, r := range rules {
		if !containsInt(pa.Weekdays, r.Weekday) {
			continue
		}
		ref := r.Drop
		if pa.Handoff == "pick" {
			ref = r.Pick
		}
		if ref != nil && len(pa.To) > 0 && string(ref.By) == pa.To[0] && ref.Time == pa.Time {
			t.Rules = append(t.Rules, saved[i].Id)
			t.Child = r.Child
			child = w.name(r.Child)
			place = w.placeName(r.Place)
		}
	}
	verb, prep := "pick up", "from"
	if pa.Handoff == "drop" {
		verb, prep = "bring", "to"
	}
	text := "Can you " + verb + " " + child
	if place != "" {
		text += " " + prep + " " + withArticle(place)
	}
	text += " on " + weekdaysWords(pa.Weekdays) + " at " + string(pa.Time) + ", from " + dayMonth(pa.From) + "?"
	return text, t
}

// effectiveFrom reads the date part of a patch and the rule fields left after it.
func splitPatch(patch map[string]json.RawMessage) (effective model.Date, rest map[string]json.RawMessage, err error) {
	rest = map[string]json.RawMessage{}
	for k, v := range patch {
		switch k {
		case "id", "series", "updated":
		case "fromDate":
			if err := json.Unmarshal(v, &effective); err != nil {
				return "", nil, badField("fromDate", "must be a date")
			}
		case "from":
			var text string
			if err := json.Unmarshal(v, &text); err != nil {
				return "", nil, badField("from", "must be text")
			}
			if validDate(model.Date(text)) {
				effective = model.Date(text)
			} else {
				rest[k] = v
			}
		default:
			rest[k] = v
		}
	}
	return effective, rest, nil
}

// patchRules changes the rules (one, or a series): from a date on when effective is set, else in place.
func (s *Service) patchRules(e *core.RequestEvent, recs []*core.Record) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var patch map[string]json.RawMessage
	if err := e.BindBody(&patch); err != nil {
		return badField("body", "must be JSON")
	}
	effective, rest, err := splitPatch(patch)
	if err != nil {
		return err
	}
	if match := e.Request.Header.Get("If-Match"); match != "" && len(recs) == 1 && match != recs[0].GetString("updated") {
		return router412()
	}
	w, err := s.load(e.Request.Context(), nil, "2000-01-01", "2000-01-02")
	if err != nil {
		return fail(e, err)
	}
	var out []ruleJSON
	err = s.app.RunInTransaction(func(tx core.App) error {
		for _, rec := range recs {
			cur := ruleOf(rec)
			merged, _ := json.Marshal(cur)
			m := map[string]json.RawMessage{}
			_ = json.Unmarshal(merged, &m)
			for k, v := range rest {
				if len(recs) > 1 && (k == "weekday" || k == "child") {
					continue // a series keeps each rule's own weekday and child
				}
				m[k] = v
			}
			raw, _ := json.Marshal(m)
			var next model.Rule
			if err := json.Unmarshal(raw, &next); err != nil {
				return badField("body", "has a field of the wrong type")
			}
			next.ID, next.Series = cur.ID, cur.Series
			if err := s.validateRule(w, &next, ""); err != nil {
				return err
			}
			target := rec
			if effective != "" && cur.Start < effective {
				// End the old rule the day before; the change starts a new one.
				if cur.End == "" || cur.End >= effective {
					old := cur
					old.End = effective.AddDays(-1)
					rec.Set("end", string(old.End))
					if err := tx.Save(rec); err != nil {
						return err
					}
				}
				nr, err := newRecord(tx, tRules)
				if err != nil {
					return err
				}
				next.Start, next.End = effective, cur.End
				setRule(nr, next, p.ID)
				target = nr
			} else {
				if effective != "" {
					next.Start = cur.Start
				}
				setRule(target, next, "")
			}
			if err := tx.Save(target); err != nil {
				return err
			}
			out = append(out, ruleView(target))
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	s.publish(model.Date(recs[0].GetString("start")), "", recs[0].GetString("child"))
	if len(out) == 1 {
		return e.JSON(http.StatusOK, out[0])
	}
	return e.JSON(http.StatusOK, map[string]any{"rules": out})
}

func router412() *router.ApiError {
	return conflictStatus(http.StatusPreconditionFailed, "This rule changed since you read it.")
}

func (s *Service) patchRule(e *core.RequestEvent) error {
	rec, err := s.app.FindRecordById(tRules, e.Request.PathValue("id"))
	if err != nil {
		if _, aerr := adult(e); aerr != nil {
			return aerr
		}
		return notFound("Rule")
	}
	return s.patchRules(e, []*core.Record{rec})
}

func (s *Service) seriesRecords(series string) ([]*core.Record, error) {
	var recs []*core.Record
	err := s.app.RecordQuery(tRules).AndWhere(dbx.NewExp("`series` = {:s}", dbx.Params{"s": series})).OrderBy("rowid ASC").All(&recs)
	return recs, err
}

func (s *Service) patchSeries(e *core.RequestEvent) error {
	recs, err := s.seriesRecords(e.Request.PathValue("series"))
	if err != nil || len(recs) == 0 {
		if _, aerr := adult(e); aerr != nil {
			return aerr
		}
		return notFound("Series")
	}
	return s.patchRules(e, recs)
}

// endRules deletes the rules, or with from set ends them the day before.
func (s *Service) endRules(e *core.RequestEvent, recs []*core.Record) error {
	if _, err := adult(e); err != nil {
		return err
	}
	from, err := queryDate(e, "from", "")
	if err != nil {
		return err
	}
	if e.Request.URL.Query().Get("dryRun") != "" {
		n, err := s.countGoing(e.Request.Context(), recs, from, nil)
		if err != nil {
			return fail(e, err)
		}
		return e.JSON(http.StatusOK, map[string]int{"changed": n})
	}
	child, start := recs[0].GetString("child"), recs[0].GetString("start")
	err = s.app.RunInTransaction(func(tx core.App) error {
		for _, rec := range recs {
			marks, err := s.changedMarks(rec, from)
			if err != nil {
				return err
			}
			for _, m := range marks {
				if err := tx.Delete(m); err != nil {
					return fmt.Errorf("delete mark: %w", err)
				}
			}
			if from == "" || model.Date(rec.GetString("start")) >= from {
				if err := tx.Delete(rec); err != nil {
					return err
				}
				continue
			}
			end := rec.GetString("end")
			if end == "" || model.Date(end) >= from {
				rec.Set("end", string(from.AddDays(-1)))
				if err := tx.Save(rec); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	s.publish(model.Date(start), "", child)
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) deleteRule(e *core.RequestEvent) error {
	rec, err := s.app.FindRecordById(tRules, e.Request.PathValue("id"))
	if err != nil {
		if _, aerr := adult(e); aerr != nil {
			return aerr
		}
		return notFound("Rule")
	}
	return s.endRules(e, []*core.Record{rec})
}

func (s *Service) deleteSeries(e *core.RequestEvent) error {
	recs, err := s.seriesRecords(e.Request.PathValue("series"))
	if err != nil || len(recs) == 0 {
		if _, aerr := adult(e); aerr != nil {
			return aerr
		}
		return notFound("Series")
	}
	return s.endRules(e, recs)
}

func (s *Service) previewRules(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	var b createBody
	if err := e.BindBody(&b); err != nil || len(b.Rules) == 0 {
		return badField("rules", "give at least one draft rule")
	}
	start := b.Rules[0].Start
	for _, r := range b.Rules {
		if r.Start != "" && r.Start < start {
			start = r.Start
		}
	}
	if !validDate(start) {
		return badField("rules[0].start", "must be a date, YYYY-MM-DD")
	}
	w, err := s.load(e.Request.Context(), nil, start.AddDays(-7), start.AddDays(400))
	if err != nil {
		return fail(e, err)
	}
	if b.Series != "" {
		w.In.Rules = cutSeries(w.In.Rules, b.Series, b.FromDate)
	}
	drafts := make([]model.Rule, len(b.Rules))
	for i, in := range b.Rules {
		r := in
		r.ID = fmt.Sprintf("draft-%d", i) // temporary ids: the engine needs them to differ from every stored rule's
		if r.Weeks == "" {
			r.Weeks = "every"
		}
		if err := s.validateRule(w, &r, fmt.Sprintf("rules[%d].", i)); err != nil {
			return err
		}
		drafts[i] = r
	}
	return e.JSON(http.StatusOK, engine.Preview(w.In, drafts))
}

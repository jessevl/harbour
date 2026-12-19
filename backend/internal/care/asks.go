// @file asks.go
// @description Asks (docs/api/care.md, "Asks"): a question to one or more helpers, answered by the first of them. Creating, listing, answering (a Yes applies its proposal), withdrawing, and the daily expiry of asks for days that passed.
// Used by: routes.go; rules.go, sick.go, gaps.go and handoffs.go create asks through createAsk.
//
// First answer wins: the answer runs in one transaction that re-reads the ask's state, so two helpers answering at once
// cannot both win (the second gets 409). A Yes on a gap ask writes cover overrides with Override.Ask set to the ask's id,
// so the engine does not make the same covers a second time.
package care

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/model"
)

// AskJSON is an ask as the API carries it.
type AskJSON struct {
	ID         string          `json:"id"`
	From       string          `json:"from"`
	To         []string        `json:"to"`
	Kind       string          `json:"kind"`
	Date       model.Date      `json:"date"`
	Children   []string        `json:"children"`
	Text       string          `json:"text"`
	Proposal   *model.Proposal `json:"proposal"`
	State      string          `json:"state"`
	AnsweredBy model.Opt       `json:"answeredBy"`
	AnsweredAt model.Opt       `json:"answeredAt"`
	Sent       []askSent       `json:"sent"`
}

func askView(rec *core.Record) AskJSON {
	a, _ := askOf(rec)
	v := AskJSON{
		ID: a.ID, From: a.From, To: a.To, Kind: a.Kind, Date: a.Date, Children: nonNilStrings(a.Children), Text: a.Text, Proposal: a.Proposal,
		State: a.State, AnsweredBy: model.Opt(a.AnsweredBy), AnsweredAt: model.Opt(rec.GetString("answeredAt")), Sent: []askSent{},
	}
	readJSON(rec, "sent", &v.Sent)
	return v
}

// newAsk is what the endpoints that make asks pass to createAsk.
type newAsk struct {
	From     string
	To       []string
	Kind     string
	Date     model.Date
	Children []string
	Text     string
	Proposal *model.Proposal
	Target   askTarget
}

// createAsk saves an ask in the asked state. Run it inside the caller's transaction; dispatchAsk sends it afterwards.
func createAsk(app core.App, a newAsk) (*core.Record, error) {
	rec, err := newRecord(app, tAsks)
	if err != nil {
		return nil, err
	}
	rec.Set("from", a.From)
	rec.Set("to", nonNilStrings(a.To))
	rec.Set("kind", a.Kind)
	rec.Set("date", string(a.Date))
	rec.Set("children", nonNilStrings(a.Children))
	rec.Set("text", a.Text)
	rec.Set("proposal", a.Proposal)
	rec.Set("target", a.Target)
	rec.Set("state", model.AskAsked)
	rec.Set("sent", []askSent{})
	if err := app.Save(rec); err != nil {
		return nil, fmt.Errorf("save ask: %w", err)
	}
	return rec, nil
}

// helperIDs checks that every id is a contact of the Family book (who holds care without an account).
func (w *World) helperIDs(ids []string) bool {
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		if w.role(id) != model.RoleContact {
			return false
		}
	}
	return true
}

func (s *Service) listAsks(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	where := "1=1"
	params := dbx.Params{}
	if st := e.Request.URL.Query().Get("state"); st != "" {
		where, params["state"] = "`state` = {:state}", st
	}
	var recs []*core.Record
	if err := s.app.RecordQuery(tAsks).AndWhere(dbx.NewExp(where, params)).OrderBy("date ASC", "rowid ASC").All(&recs); err != nil {
		return fail(e, err)
	}
	out := []AskJSON{}
	for _, r := range recs {
		out = append(out, askView(r))
	}
	return e.JSON(http.StatusOK, out)
}

// handoffAsk is the body of POST /api/care/asks.
type handoffAsk struct {
	To   []string `json:"to"`
	Kind string   `json:"kind"`
	Legs []string `json:"legs"`
	Text string   `json:"text"`
}

func (s *Service) createHandoffAsk(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var body handoffAsk
	if err := e.BindBody(&body); err != nil || body.Kind != "handoff" {
		return badField("kind", `must be "handoff": sick and rule asks have their own endpoints`)
	}
	if len(body.Legs) == 0 {
		return badField("legs", "name the legs to ask for")
	}
	date := legDate(body.Legs[0])
	if !validDate(date) {
		return badField("legs", "not a leg key")
	}
	w, err := s.load(e.Request.Context(), e.Auth, date, date)
	if err != nil {
		return fail(e, err)
	}
	s.withContacts(e.Request.Context(), w, body.To...)
	if !w.helperIDs(body.To) {
		return badField("to", "must be contacts of the Family book")
	}
	day := dayHandoffs(w, date)
	// Only the legs that happen that day: a calendar event of several weekdays names every weekday's legs.
	var legs []string
	for _, h := range day {
		for _, l := range h.Legs {
			if containsStr(body.Legs, l) {
				legs = append(legs, l)
			}
		}
	}
	body.Legs = legs
	children, time, kind, where := []string{}, model.Time(""), "pick", ""
	for _, h := range day {
		if sharesLeg(h.Legs, body.Legs) {
			children = append(children, h.Children...)
			time, kind = h.Time, h.Kind
			if len(h.At) > 0 {
				where = w.placeName(h.At[0])
			}
		}
	}
	if len(children) == 0 {
		return notFound("Handoff")
	}
	text := body.Text
	if text == "" {
		verb := "pick up"
		if kind == "drop" {
			verb = "bring"
		}
		text = "Can you " + verb + " " + w.names(children) + " at " + string(time) + " on " + dateWords(date) + "?"
		if where != "" {
			text = text[:len(text)-1] + " (" + where + ")?"
		}
	}
	var rec *core.Record
	err = s.app.RunInTransaction(func(tx core.App) error {
		var err error
		rec, err = createAsk(tx, newAsk{From: p.ID, To: body.To, Kind: "handoff", Date: date, Children: children, Text: text, Target: askTarget{Legs: body.Legs}})
		if err != nil {
			return err
		}
		for _, leg := range body.Legs {
			if err := putMark(tx, date, model.Mark{Leg: leg, State: model.MarkAsked}, rec.Id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	s.dispatchAsk(e.Request.Context(), rec.Id)
	s.publish(date, date, append(children, body.To...)...)
	s.publishAsk(rec.Id)
	rec, _ = s.app.FindRecordById(tAsks, rec.Id)
	return e.JSON(http.StatusCreated, askView(rec))
}

// answerBody is the body of an answer.
type answerBody struct {
	Answer string `json:"answer"`
}

// answer records a helper's answer: the first one wins. A Yes applies the ask's proposal.
func (s *Service) answer(ctx context.Context, askID, helper, answer string) error {
	var a model.Ask
	var target askTarget
	err := s.app.RunInTransaction(func(tx core.App) error {
		rec, err := tx.FindRecordById(tAsks, askID)
		if err != nil {
			return notFound("Ask")
		}
		if st := rec.GetString("state"); st != model.AskAsked {
			return conflict("This ask was already answered or withdrawn.", map[string]any{"state": st})
		}
		a, target = askOf(rec)
		if answer == "yes" {
			if err := applyYes(tx, rec, a, target, helper); err != nil {
				return err
			}
			rec.Set("state", model.AskYes)
		} else {
			if err := applyNo(tx, a, target); err != nil {
				return err
			}
			rec.Set("state", model.AskNo)
		}
		rec.Set("answeredBy", helper)
		rec.Set("answeredAt", s.deps.Now().UTC().Format(time.RFC3339))
		return tx.Save(rec)
	})
	if err != nil {
		return err
	}
	s.afterAnswer(ctx, a, helper, answer)
	return nil
}

// afterAnswer tells the asker and announces the change.
func (s *Service) afterAnswer(ctx context.Context, a model.Ask, helper, answer string) {
	w, err := s.load(ctx, nil, s.dateOr(a.Date), s.dateOr(a.Date))
	if err != nil {
		return
	}
	s.withContacts(ctx, w, helper)
	who := w.name(helper)
	title := who + " said " + answer
	body := title
	if answer == "no" {
		title, body = who+" can't", who+" can't: "+w.names(a.Children)
	} else if len(a.Children) > 0 {
		body = who + " said yes: " + w.names(a.Children) + " on " + dateWords(a.Date)
	}
	if a.From != "" {
		// The day's handoffs are on the calendar.
		url := "/calendar"
		if a.Date != "" {
			url += "?date=" + string(a.Date)
		}
		_, _ = s.deps.Notifier.Notify(ctx, a.From, Notification{Kind: NoticeAnswer, Title: title, Body: body, URL: url, Tag: "answer-" + a.ID, Ask: a.ID})
	}
	s.publish(a.Date, a.Date, append(append([]string{}, a.Children...), a.To...)...)
	s.publishAsk(a.ID)
}

func (s *Service) dateOr(d model.Date) model.Date {
	if d != "" {
		return d
	}
	t, _ := s.today()
	return t
}

// applyYes writes what a Yes means for each kind of ask.
func applyYes(tx core.App, rec *core.Record, a model.Ask, t askTarget, helper string) error {
	switch a.Kind {
	case "sick":
		return updateWhere(tx, tOverrides, "`ask` = {:ask} AND `reason` = 'sick'", dbx.Params{"ask": a.ID}, func(r *core.Record) { r.Set("state", "") })
	case "rule":
		return updateRuleLegs(tx, t.Rules, helper, false)
	case "handoff":
		for _, leg := range t.Legs {
			if err := putMark(tx, legDate(leg), model.Mark{Leg: leg, State: model.MarkYes, Person: helper, PersonSet: true}, a.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// applyNo: a rule's legs go back to "Who?"; a handoff's marks say no; a sick day stays open.
func applyNo(tx core.App, a model.Ask, t askTarget) error {
	switch a.Kind {
	case "rule":
		return updateRuleLegs(tx, t.Rules, "", true)
	case "handoff":
		for _, leg := range t.Legs {
			if err := putMark(tx, legDate(leg), model.Mark{Leg: leg, State: model.MarkNo}, a.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// updateRuleLegs clears the "asked" state of the rules' legs; with unset, it also makes them "Who?".
func updateRuleLegs(tx core.App, ruleIDs []string, helper string, unset bool) error {
	for _, id := range ruleIDs {
		rec, err := tx.FindRecordById(tRules, id)
		if err != nil {
			continue
		}
		r := ruleOf(rec)
		for _, ref := range []*model.HandoffRef{r.Drop, r.Pick} {
			if ref != nil && ref.State == "asked" {
				ref.State = ""
				if unset {
					ref.By = ""
				}
			}
		}
		rec.Set("drop", r.Drop)
		rec.Set("pick", r.Pick)
		if err := tx.Save(rec); err != nil {
			return err
		}
	}
	return nil
}

func updateWhere(tx core.App, table, where string, p dbx.Params, change func(*core.Record)) error {
	var recs []*core.Record
	if err := tx.RecordQuery(table).AndWhere(dbx.NewExp(where, p)).All(&recs); err != nil {
		return err
	}
	for _, r := range recs {
		change(r)
		if err := tx.Save(r); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) withdrawAsk(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	var a model.Ask
	var target askTarget
	err := s.app.RunInTransaction(func(tx core.App) error {
		rec, err := tx.FindRecordById(tAsks, e.Request.PathValue("id"))
		if err != nil {
			return notFound("Ask")
		}
		if st := rec.GetString("state"); st != model.AskAsked {
			return conflict("This ask was already answered or withdrawn.", map[string]any{"state": st})
		}
		a, target = askOf(rec)
		rec.Set("state", model.AskWithdrawn)
		if err := tx.Save(rec); err != nil {
			return err
		}
		for _, leg := range target.Legs { // the asked marks go away with the ask
			if err := updateWhere(tx, tMarks, "`leg` = {:leg} AND `state` = 'asked'", dbx.Params{"leg": leg}, func(r *core.Record) { _ = tx.Delete(r) }); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	s.publish(a.Date, a.Date, append(append([]string{}, a.Children...), a.To...)...)
	s.publishAsk(a.ID)
	return e.NoContent(http.StatusNoContent)
}

// ExpireAsks withdraws asks for days that have passed (the daily care-ask-expire job).
func (s *Service) ExpireAsks() error {
	today, err := s.today()
	if err != nil {
		return err
	}
	return s.app.RunInTransaction(func(tx core.App) error {
		return updateWhere(tx, tAsks, "`state` = 'asked' AND `date` != '' AND `date` < {:today}", dbx.Params{"today": string(today)},
			func(r *core.Record) { r.Set("state", model.AskWithdrawn) })
	})
}

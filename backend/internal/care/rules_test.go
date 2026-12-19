// @file rules_test.go
// @description Handler tests of the plan's rules: Add care's save (series, drafts, the clash refusal and allowClash, "asked on save"), the live preview, changing and ending rules by rule and by series from a date on, If-Match, and the errors and refusals.
package care_test

import (
	"strings"
	"testing"
)

type ruleView struct {
	ID, Series, Child, Kind, From, To, Start, End, Updated string
	Weekday                                                int
	Halves                                                 []string
	Drop, Pick                                             *struct {
		Time, State string
		By          *string
	}
}

type rulesAnswer struct {
	Rules []ruleView
	Asks  []struct {
		ID, Text, State, Kind string
		To                    []string
		Sent                  []struct{ To, Via string }
	}
}

// springPre is Pip's pre-school on Tuesday and Thursday mornings from 4 January, with Oma picking up.
func springPre(w *world, extra string) string {
	rule := func(wd string) string {
		return `{"child":"` + w.ids["pip"] + `","weekday":` + wd + `,"kind":"pre","place":"` + w.place("Pre-school group") + `","halves":["am"],"from":"08:30","to":"12:00","start":"2027-01-04","end":"2027-07-09","termOnly":true,"drop":{"time":"08:25","by":"` + w.ids["mila"] + `"},"pick":{"time":"12:00","by":"` + w.ids["oma"] + `"}}`
	}
	return `{"rules":[` + rule("2") + `,` + rule("4") + `]` + extra + `}`
}

func TestAddCareSavesASeriesAndAsksOma(t *testing.T) {
	w := newWorld(t)
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", springPre(w, ""), &got)
	if len(got.Rules) != 2 || got.Rules[0].Series == "" || got.Rules[0].Series != got.Rules[1].Series {
		t.Fatalf("rules = %+v", got.Rules)
	}
	if got.Rules[0].Pick == nil || got.Rules[0].Pick.State != "asked" || got.Rules[0].Drop.State != "" {
		t.Errorf("the pick-up is not marked asked: %+v", got.Rules[0].Pick)
	}
	if len(got.Asks) != 1 {
		t.Fatalf("%d asks, want 1 (asked on save)", len(got.Asks))
	}
	ask := got.Asks[0]
	if ask.Kind != "rule" || ask.State != "asked" || len(ask.To) != 1 || ask.To[0] != w.ids["oma"] ||
		ask.Text != "Can you pick up Pip from the Pre-school group on Tuesdays and Thursdays at 12:00, from 4 January?" {
		t.Errorf("ask = %+v", ask)
	}
	if len(ask.Sent) != 1 || ask.Sent[0].Via != "none" {
		t.Errorf("sent = %+v", ask.Sent)
	}
	sent := w.notifier.Sent()
	if len(sent) != 1 || sent[0].User != w.ids["oma"] || sent[0].N.Kind != "ask" || sent[0].N.Links == nil || !strings.HasPrefix(sent[0].N.Links.Yes, "https://harbour.example/answer/") {
		t.Errorf("notifications = %+v", sent)
	}

	// Oma says yes: the legs lose their state. Another ask has nothing to do with it.
	w.expect(200, "", "POST", "/api/care/answers/"+w.tokenFor(ask.ID, "oma"), `{"answer":"yes"}`, nil)
	var plan struct{ Rules []ruleView }
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2027-01-04", "", &plan)
	for _, r := range plan.Rules {
		if r.Series == got.Rules[0].Series && (r.Pick == nil || r.Pick.State != "" || r.Pick.By == nil || *r.Pick.By != w.ids["oma"]) {
			t.Errorf("after Yes: %+v", r.Pick)
		}
	}
}

func TestAnIcantUnsetsTheLeg(t *testing.T) {
	w := newWorld(t)
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", springPre(w, ""), &got)
	w.expect(200, "", "POST", "/api/care/answers/"+w.tokenFor(got.Asks[0].ID, "oma"), `{"answer":"no"}`, nil)
	var plan struct{ Rules []ruleView }
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2027-01-04", "", &plan)
	for _, r := range plan.Rules {
		if r.Series == got.Rules[0].Series && (r.Pick == nil || r.Pick.By != nil || r.Pick.State != "") {
			t.Errorf("after I can't the pick-up should be Who?: %+v", r.Pick)
		}
	}
	// The asker is told.
	last := w.notifier.Sent()[len(w.notifier.Sent())-1]
	if last.User != w.ids["jelle"] || !strings.Contains(last.N.Body, "can't") {
		t.Errorf("last notification = %+v", last)
	}
}

func TestDraftRulesAreKeptApartAndAskNobody(t *testing.T) {
	w := newWorld(t)
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", springPre(w, `,"draft":true`), &got)
	if len(got.Asks) != 0 || len(w.notifier.Sent()) != 0 {
		t.Errorf("a draft asked: %+v", got.Asks)
	}
	var plan struct{ Rules, Drafts []ruleView }
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2026-11-09", "", &plan)
	if len(plan.Rules) != 27 || len(plan.Drafts) != 2 {
		t.Errorf("rules %d drafts %d", len(plan.Rules), len(plan.Drafts))
	}
	// A draft is left out of the week.
	var wk weekJSON
	w.expect(200, "jelle", "GET", "/api/care/week?from=2027-01-05", "", &wk)
	for _, d := range wk.Days {
		for _, b := range d.Blocks {
			if b.Kind == "pre" {
				t.Errorf("a draft is in the week: %s %+v", d.Date, b)
			}
		}
	}
}

func TestRulesRefuseClashesUnlessAllowed(t *testing.T) {
	w := newWorld(t)
	home := `{"rules":[{"child":"` + w.ids["pip"] + `","weekday":1,"kind":"home","people":["` + w.ids["mila"] + `"],"halves":["pm"],"from":"13:00","to":"17:00","start":"2026-11-16","end":"2026-11-16"}]`
	var e struct {
		Data struct {
			Clashes []struct{ Date, Rule, With string }
		}
	}
	w.expect(409, "jelle", "POST", "/api/care/rules", home+`}`, &e)
	if len(e.Data.Clashes) == 0 || e.Data.Clashes[0].Date != "2026-11-16" {
		t.Errorf("clashes = %+v", e.Data)
	}
	w.expect(201, "jelle", "POST", "/api/care/rules", home+`,"allowClash":true}`, nil)
	if n, _ := w.srv.App.CountRecords("care_rules"); n != 28 {
		t.Errorf("%d rules after the refused and the allowed save", n)
	}
}

func TestRuleValidation(t *testing.T) {
	w := newWorld(t)
	pip, school := w.ids["pip"], w.place("De Rozenhoek")
	// base is a valid rule; each case changes some of its fields (a JSON body with a repeated key would be ambiguous).
	base := func(change obj) string {
		rule := obj{"child": pip, "weekday": 2, "kind": "day", "place": w.place("De Berkhof"), "halves": []string{"am"}, "from": "08:30", "to": "12:00", "start": "2027-02-01"}
		for k, v := range change {
			rule[k] = v
		}
		return jsonBody(t, obj{"rules": []obj{rule}})
	}
	type bad struct {
		change obj
		field  string
	}
	cases := []bad{
		{obj{"child": "nobody"}, "rules[0].child"},
		{obj{"kind": "swimming"}, "rules[0].kind"},
		{obj{"kind": "school"}, "rules[0].place"}, // the place is a daycare
		{obj{"place": school}, "rules[0].place"},
		{obj{"kind": "helper-ours", "place": ""}, "rules[0].people"},
		{obj{"kind": "home", "place": ""}, "rules[0].people"},
		{obj{"weekday": 6}, "rules[0].weekday"},
		{obj{"from": "12:00", "to": "08:30"}, "rules[0].from"},
		{obj{"halves": []string{}}, "rules[0].halves"},
		{obj{"halves": []string{"pm"}, "to": "12:00"}, "rules[0].halves"},
		{obj{"halves": []string{"night"}}, "rules[0].halves"},
		{obj{"weeks": "C"}, "rules[0].weeks"},
		{obj{"start": "2027-13-01"}, "rules[0].start"},
		{obj{"end": "2027-01-01"}, "rules[0].end"},
		{obj{"drop": obj{"time": "8am"}}, "rules[0].drop"},
		{obj{"pick": obj{"time": "12:00", "by": pip}}, "rules[0].pick"},
	}
	for _, c := range cases {
		var e struct {
			Data struct{ Fields map[string]string }
		}
		w.expect(400, "jelle", "POST", "/api/care/rules", base(c.change), &e)
		if e.Data.Fields[c.field] == "" {
			t.Errorf("%v: no error for %s: %+v", c.change, c.field, e.Data.Fields)
		}
	}
	w.expect(400, "jelle", "POST", "/api/care/rules", `{"rules":[]}`, nil)
	w.expect(403, "nina", "POST", "/api/care/rules", base(nil), nil)
	w.expect(401, "", "POST", "/api/care/rules", base(nil), nil)
}

func TestPreviewIsH17(t *testing.T) {
	w := newWorld(t)
	var v struct {
		Week           string
		HalvesPerWeek  int
		MinutesPerWeek int
		Clashes        []any
		Blocks         []struct {
			Date, Kind string
			New        bool
		}
		Taken []struct {
			Weekday int
			AM, PM  *string
		}
		Asks []struct {
			To       []string
			Weekdays []int
			Time     string
			From     string
		}
	}
	w.expect(200, "jelle", "POST", "/api/care/preview", springPre(w, ""), &v)
	if v.Week != "2027-01-04" || v.HalvesPerWeek != 2 || v.MinutesPerWeek != 420 || len(v.Clashes) != 0 {
		t.Errorf("preview = %+v", v)
	}
	news := 0
	for _, b := range v.Blocks {
		if b.New {
			news++
		}
	}
	if news != 2 || len(v.Taken) != 5 || v.Taken[1].AM != nil || v.Taken[1].PM == nil {
		t.Errorf("blocks %d new, taken %+v", news, v.Taken)
	}
	if len(v.Asks) != 1 || v.Asks[0].To[0] != w.ids["oma"] || v.Asks[0].Time != "12:00" || v.Asks[0].From != "2027-01-04" {
		t.Errorf("asks = %+v", v.Asks)
	}
	// Nothing was saved.
	if n, _ := w.srv.App.CountRecords("care_rules"); n != 27 {
		t.Errorf("preview wrote rules: %d", n)
	}
	w.expect(400, "jelle", "POST", "/api/care/preview", `{"rules":[]}`, nil)
	w.expect(403, "nina", "POST", "/api/care/preview", springPre(w, ""), nil)
}

func TestChangingARuleFromADateKeepsThePast(t *testing.T) {
	w := newWorld(t)
	id := w.rule("pip", 3, "day")
	w.expect(200, "jelle", "PATCH", "/api/care/rules/"+id, `{"from":"2026-12-02","pick":{"time":"17:30","by":"`+w.ids["jelle"]+`"}}`, nil)
	var plan struct{ Rules []ruleView }
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2026-11-09", "", &plan)
	var old, next *ruleView
	for i, r := range plan.Rules {
		if r.Child == w.ids["pip"] && r.Weekday == 3 && r.Kind == "day" {
			if r.ID == id {
				old = &plan.Rules[i]
			} else {
				next = &plan.Rules[i]
			}
		}
	}
	if old == nil || next == nil || old.End != "2026-12-01" || next.Start != "2026-12-02" || next.End != "2027-07-09" || next.Pick.Time != "17:30" || old.Pick.Time != "17:45" {
		t.Fatalf("old %+v next %+v", old, next)
	}
	// Before and after the change, the week shows each shape.
	var dec weekJSON
	w.expect(200, "jelle", "GET", "/api/care/week?from=2026-11-30", "", &dec)
	pickAt := func(wk weekJSON, date string) string {
		for _, d := range wk.Days {
			for _, h := range d.Handoffs {
				if d.Date == date && h.Kind == "pick" && len(h.Children) == 1 && h.Children[0] == w.ids["pip"] {
					return h.Time
				}
			}
		}
		return ""
	}
	if pickAt(dec, "2026-12-02") != "17:30" {
		t.Errorf("Pip's pick-up on 2 December = %q", pickAt(dec, "2026-12-02"))
	}
	var nov weekJSON
	w.expect(200, "jelle", "GET", "/api/care/week?from=2026-11-23", "", &nov)
	if pickAt(nov, "2026-11-25") != "17:45" {
		t.Errorf("Pip's pick-up on 25 November = %q", pickAt(nov, "2026-11-25"))
	}
}

func TestChangingASeriesAndIfMatch(t *testing.T) {
	w := newWorld(t)
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", springPre(w, ""), &got)
	var changed struct{ Rules []ruleView }
	w.expect(200, "jelle", "PATCH", "/api/care/series/"+got.Rules[0].Series, `{"to":"11:45","weekday":1}`, &changed)
	if len(changed.Rules) != 2 || changed.Rules[0].To != "11:45" || changed.Rules[1].To != "11:45" || changed.Rules[0].Weekday != 2 || changed.Rules[1].Weekday != 4 {
		t.Errorf("series = %+v", changed.Rules)
	}
	// A stale If-Match is refused.
	code, _, _ := w.do("jelle", "PATCH", "/api/care/rules/"+got.Rules[0].ID, `{"to":"11:30"}`, "If-Match", "2020-01-01 00:00:00.000Z")
	if code != 412 {
		t.Errorf("stale If-Match: %d", code)
	}
	code, _, _ = w.do("jelle", "PATCH", "/api/care/rules/"+got.Rules[0].ID, `{"to":"11:30"}`, "If-Match", changed.Rules[0].Updated)
	if code != 200 {
		t.Errorf("fresh If-Match: %d", code)
	}
	w.expect(400, "jelle", "PATCH", "/api/care/rules/"+got.Rules[0].ID, `{"to":"07:00"}`, nil)
	w.expect(404, "jelle", "PATCH", "/api/care/rules/unknownid0000000", `{}`, nil)
	w.expect(404, "jelle", "PATCH", "/api/care/series/nothing", `{}`, nil)
	w.expect(403, "nina", "PATCH", "/api/care/series/"+got.Rules[0].Series, `{}`, nil)
}

func TestEndingRulesAndSeries(t *testing.T) {
	w := newWorld(t)
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", springPre(w, ""), &got)
	// From a date on ends them the day before; a rule that starts later goes entirely.
	w.expect(204, "jelle", "DELETE", "/api/care/series/"+got.Rules[0].Series+"?from=2027-02-01", "", nil)
	var plan struct{ Rules []ruleView }
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2027-01-04", "", &plan)
	ended := 0
	for _, r := range plan.Rules {
		if r.Series == got.Rules[0].Series && r.End == "2027-01-31" {
			ended++
		}
	}
	if ended != 2 {
		t.Errorf("%d rules end 31 January", ended)
	}
	w.expect(204, "jelle", "DELETE", "/api/care/rules/"+got.Rules[0].ID, "", nil)
	w.expect(204, "jelle", "DELETE", "/api/care/series/"+got.Rules[1].Series, "", nil)
	if n, _ := w.srv.App.CountRecords("care_rules"); n != 27 {
		t.Errorf("%d rules after deleting the new ones", n)
	}
	w.expect(404, "jelle", "DELETE", "/api/care/rules/"+got.Rules[0].ID, "", nil)
	w.expect(404, "jelle", "DELETE", "/api/care/series/"+got.Rules[0].Series, "", nil)
	w.expect(403, "nina", "DELETE", "/api/care/rules/"+w.rule("pip", 1, "day"), "", nil)
	w.expect(400, "jelle", "DELETE", "/api/care/rules/"+w.rule("pip", 1, "day")+"?from=soon", "", nil)
}

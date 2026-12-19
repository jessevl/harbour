// @file rulesreplace_test.go
// @description Tests of replacing a series from a date (PUT /api/care/series/{series}), the dry-run counts of hand-changed drop-offs and pick-ups, the preview that leaves a series out, and a weekly 08:25 drop-off across the two clock changes.
package care_test

import (
	"context"
	"strings"
	"testing"
)

// preRule is one pre-school morning for Pip with Mila dropping off and Oma picking up.
func preRule(w *world, wd, start string) string {
	return `{"child":"` + w.ids["pip"] + `","weekday":` + wd + `,"kind":"pre","place":"` + w.place("Pre-school group") + `","halves":["am"],"from":"08:30","to":"12:00","start":"` + start + `","termOnly":true,"drop":{"time":"08:25","by":"` + w.ids["mila"] + `"},"pick":{"time":"12:00","by":"` + w.ids["oma"] + `"}}`
}

func TestReplaceASeriesFromADate(t *testing.T) {
	w := newWorld(t)
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", springPre(w, ""), &got)
	series := got.Rules[0].Series

	// Tuesday stays, Thursday goes, Wednesday is new: one request, one series.
	body := `{"fromDate":"2027-02-01","allowClash":true,"rules":[` + preRule(w, "2", "") + `,` + preRule(w, "3", "") + `]}`
	var out rulesAnswer
	w.expect(200, "jelle", "PUT", "/api/care/series/"+series, body, &out)
	if len(out.Rules) != 2 || out.Rules[0].Series != series || out.Rules[0].Start != "2027-02-01" {
		t.Fatalf("replaced rules = %+v", out.Rules)
	}
	var plan struct{ Rules []ruleView }
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2027-01-04", "", &plan)
	ended, started := 0, 0
	for _, r := range plan.Rules {
		if r.Series != series {
			continue
		}
		if r.End == "2027-01-31" {
			ended++
		}
		if r.Start == "2027-02-01" {
			started++
		}
	}
	if ended != 2 || started != 2 {
		t.Errorf("series has %d rules ending 31 Jan and %d starting 1 Feb", ended, started)
	}
	// Oma is asked for the new Wednesday only: Tuesday was hers already.
	if len(out.Asks) != 1 || !strings.Contains(out.Asks[0].Text, "Wednesdays") || strings.Contains(out.Asks[0].Text, "Tuesdays") {
		t.Errorf("asks = %+v", out.Asks)
	}
	w.expect(404, "jelle", "PUT", "/api/care/series/nope", body, nil)
	w.expect(400, "jelle", "PUT", "/api/care/series/"+series, `{"rules":[`+preRule(w, "2", "")+`]}`, nil)
	w.expect(403, "nina", "PUT", "/api/care/series/"+series, body, nil)
}

func TestPreviewLeavesTheReplacedSeriesOut(t *testing.T) {
	w := newWorld(t)
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", springPre(w, ""), &got)
	count := func(extra string) int {
		var pv struct{ Blocks []struct{ New bool } }
		w.expect(200, "jelle", "POST", "/api/care/preview", `{"rules":[`+preRule(w, "3", "2027-02-01")+`]`+extra+`}`, &pv)
		return len(pv.Blocks)
	}
	// Tuesday and Thursday of the old series plus the new Wednesday, or the Wednesday alone.
	with, without := count(""), count(`,"series":"`+got.Rules[0].Series+`","fromDate":"2027-02-01"`)
	if with-without != 2 {
		t.Errorf("preview shows %d blocks with the old series and %d without", with, without)
	}
}

func TestDryRunCountsChangedPickUps(t *testing.T) {
	w := newWorld(t)
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", springPre(w, ""), &got)
	series := got.Rules[0].Series
	legs := legsAt(t, w, "2027-02-02", "12:00", "pick")
	w.expect(200, "jelle", "PATCH", "/api/care/handoffs", jsonBody(t, obj{"legs": legs, "by": w.ids["jelle"]}), nil)

	var n struct{ Changed int }
	w.expect(200, "jelle", "DELETE", "/api/care/series/"+series+"?from=2027-02-01&dryRun=1", "", &n)
	if n.Changed != 1 {
		t.Errorf("ending from 1 February counts %d", n.Changed)
	}
	w.expect(200, "jelle", "DELETE", "/api/care/series/"+series+"?from=2027-02-09&dryRun=1", "", &n)
	if n.Changed != 0 {
		t.Errorf("ending after the changed day counts %d", n.Changed)
	}
	// A replacement that keeps Tuesdays keeps the change; one that drops them loses it.
	keep := `{"fromDate":"2027-02-01","rules":[` + preRule(w, "2", "") + `]}`
	w.expect(200, "jelle", "PUT", "/api/care/series/"+series+"?dryRun=1", keep, &n)
	if n.Changed != 0 {
		t.Errorf("replace keeping Tuesdays counts %d", n.Changed)
	}
	lose := `{"fromDate":"2027-02-01","rules":[` + preRule(w, "3", "") + `]}`
	w.expect(200, "jelle", "PUT", "/api/care/series/"+series+"?dryRun=1", lose, &n)
	if n.Changed != 1 {
		t.Errorf("replace dropping Tuesdays counts %d", n.Changed)
	}
	// A dry run writes nothing.
	if k, _ := w.srv.App.CountRecords("care_rules"); k != 29 {
		t.Errorf("%d rules after the dry runs", k)
	}
}

func TestWeeklyDropOffKeepsLocalTimeAcrossDaylightSaving(t *testing.T) {
	w := newWorld(t)
	rule := `{"rules":[{"child":"` + w.ids["pip"] + `","weekday":2,"kind":"helper-theirs","people":["` + w.ids["oma"] + `"],"halves":["am"],"from":"08:30","to":"12:00","start":"2026-10-05","end":"2027-04-27","drop":{"time":"08:25","by":"` + w.ids["mila"] + `"}}],"allowClash":true}`
	w.expect(201, "jelle", "POST", "/api/care/rules", rule, nil)
	o := planEvent(t, w, "DTSTART;TZID=Europe/Amsterdam:20261006T082500", "X-HARBOUR-HANDOFF:DROP")
	text := strings.ReplaceAll(strings.ReplaceAll(string(o.Data), "\r\n", "\n"), "\n ", "")
	if !strings.Contains(text, "RRULE:FREQ=WEEKLY;BYDAY=TU") || strings.Contains(text, "T082500Z") {
		t.Errorf("stored text is not a local weekly rule:\n%s", text)
	}
	for _, c := range []struct{ date, offset string }{
		{"2026-10-20", "+02:00"}, {"2026-10-27", "+01:00"}, {"2027-03-23", "+01:00"}, {"2027-03-30", "+02:00"},
	} {
		found := false
		for _, in := range instanceOn(t, w, c.date, "Drop off Pip") {
			found = found || in.Start == c.date+"T08:25:00"+c.offset
		}
		if !found {
			t.Errorf("no drop-off at %sT08:25:00%s: %+v", c.date, c.offset, instanceOn(t, w, c.date, "Drop off Pip"))
		}
	}
}

// Care at home has no drop-off or pick-up: the API leaves them out, the plan writes no event for them, and a rule that
// was stored with them reads without them.
func TestCareAtHomeHasNoHandoffs(t *testing.T) {
	w := newWorld(t)
	before := len(planEvents(t, w))
	home := func(kind, people string) string {
		return `{"rules":[{"child":"` + w.ids["pip"] + `","weekday":3,"kind":"` + kind + `","people":["` + people + `"],"halves":["pm"],"from":"13:00","to":"17:00","start":"2026-12-02","drop":{"time":"13:00","by":"` + w.ids["mila"] + `"},"pick":{"time":"17:00","by":"` + w.ids["mila"] + `"}}],"allowClash":true}`
	}
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", home("home", w.ids["jelle"]), &got)
	if got.Rules[0].Drop != nil || got.Rules[0].Pick != nil {
		t.Errorf("home rule kept its handoffs: %+v", got.Rules[0])
	}
	w.expect(201, "jelle", "POST", "/api/care/rules", home("helper-ours", w.ids["oma"]), &got)
	if got.Rules[0].Drop != nil || got.Rules[0].Pick != nil {
		t.Errorf("helper-ours rule kept its handoffs: %+v", got.Rules[0])
	}
	if after := len(planEvents(t, w)); after != before {
		t.Errorf("%d plan events before and %d after care at home", before, after)
	}
	// A helper's own home keeps them.
	w.expect(201, "jelle", "POST", "/api/care/rules", home("helper-theirs", w.ids["oma"]), &got)
	if got.Rules[0].Drop == nil || got.Rules[0].Pick == nil {
		t.Errorf("helper-theirs lost its handoffs: %+v", got.Rules[0])
	}
	// A rule stored with handoffs before (written straight to the table) reads without them, and its event goes at the next sync.
	rec, err := w.srv.App.FindRecordById("care_rules", got.Rules[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	withEvents := len(planEvents(t, w))
	rec.Set("kind", "home")
	rec.Set("people", []string{w.ids["jelle"]})
	if err := w.srv.App.Save(rec); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.SyncPlanEvents(context.Background()); err != nil {
		t.Fatal(err)
	}
	if now := len(planEvents(t, w)); now >= withEvents {
		t.Errorf("plan events %d -> %d: the old handoff events stay", withEvents, now)
	}
}

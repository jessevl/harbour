// @file departures_test.go
// @description Tests of people who leave: a deleted person leaves their future drop-offs and pick-ups open (rules split at today, stored handoffs, day changes) and the past as it was.
package care_test

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"testing"
)

func pickBy(t *testing.T, w *world, series string) (past, future []*string) {
	t.Helper()
	var plan struct {
		Rules []struct {
			Series, Start, End string
			Pick               *struct{ By *string }
		}
	}
	w.expect(200, "jelle", "GET", "/api/care/plan?date=2026-10-12", "", &plan)
	for _, r := range plan.Rules {
		if r.Series != series || r.Pick == nil {
			continue
		}
		if r.Start >= "2026-11-09" {
			future = append(future, r.Pick.By)
		} else {
			past = append(past, r.Pick.By)
		}
	}
	return past, future
}

func TestLeavingOpensFutureHandoffsOnly(t *testing.T) {
	w := newWorld(t)
	mila := w.ids["mila"]
	rule := `{"rules":[{"child":"` + w.ids["pip"] + `","weekday":2,"kind":"helper-theirs","people":["` + w.ids["oma"] + `"],"halves":["am"],"from":"08:30","to":"12:00","start":"2026-10-05","drop":{"time":"08:25","by":"` + w.ids["oma"] + `"},"pick":{"time":"12:00","by":"` + mila + `"}}],"allowClash":true}`
	var got rulesAnswer
	w.expect(201, "jelle", "POST", "/api/care/rules", rule, &got)
	var stored struct{ ID string }
	w.expect(201, "jelle", "POST", "/api/care/handoffs", jsonBody(t, obj{"date": "2026-11-20", "time": "16:00", "kind": "pick", "children": []string{w.ids["tim"]}, "by": mila}), &stored)
	w.expect(201, "jelle", "POST", "/api/care/handoffs", jsonBody(t, obj{"date": "2026-11-02", "time": "16:00", "kind": "pick", "children": []string{w.ids["tim"]}, "by": mila}), nil)

	rec, err := w.srv.App.FindRecordById("users", mila)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.srv.App.Delete(rec); err != nil {
		t.Fatal(err)
	}

	past, future := pickBy(t, w, got.Rules[0].Series)
	if len(past) != 1 || past[0] == nil || *past[0] != mila {
		t.Errorf("the past pick-up = %v", past)
	}
	if len(future) != 1 || future[0] != nil {
		t.Errorf("the future pick-up = %v", future)
	}
	one, err := w.srv.App.FindRecordById("handoffs", stored.ID)
	if err != nil || one.GetString("by") != "" {
		t.Errorf("the future one-off handoff = %v, %v", one, err)
	}
	n, _ := w.srv.App.CountRecords("handoffs", dbx.HashExp{"by": mila})
	if n != 1 {
		t.Errorf("%d handoffs still name her: the past one stays", n)
	}
}

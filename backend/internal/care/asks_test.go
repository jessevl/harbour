// @file asks_test.go
// @description Handler tests of asks: a handoff ask to Opa fills the football pick-up on his Yes; the first answer wins and answer links work once; I can't and a withdrawn ask; who may see an ask; and the daily expiry of asks for days that passed.
package care_test

import (
	"strings"
	"testing"
	"time"
)

type askView_ struct {
	ID, Kind, State, Text, Date, AnsweredBy string
	To                                      []string
	Sent                                    []struct{ To, Via string }
}

// askOmaAndOpa asks both helpers to take the football pick-up of Wednesday 11 November, 16:45.
func askOmaAndOpa(t *testing.T, w *world) askView_ {
	t.Helper()
	onWednesday(w)
	legs := legsAt(t, w, "2026-11-11", "16:45", "pick")
	var a askView_
	w.expect(201, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"to": []string{w.ids["oma"], w.ids["opa"]}, "kind": "handoff", "legs": legs}), &a)
	return a
}

func TestFirstAnswerWinsAndLinksWorkOnce(t *testing.T) {
	w := newWorld(t)
	a := askOmaAndOpa(t, w)
	// Opa has no sign-in: his link is the second notification.
	var opaYes, opaNo string
	for _, s := range w.notifier.Sent() {
		if s.User == w.ids["opa"] {
			opaYes, opaNo = s.N.Links.Yes, s.N.Links.No
		}
	}
	token := func(link string) string {
		rest := strings.TrimPrefix(link, "https://harbour.example/answer/")
		return strings.SplitN(rest, "?", 2)[0]
	}
	if token(opaYes) == "" || token(opaYes) != token(opaNo) || !strings.HasSuffix(opaYes, "?a=yes") || !strings.HasSuffix(opaNo, "?a=no") {
		t.Fatalf("links = %q %q", opaYes, opaNo)
	}
	var page struct {
		Text    string
		From    struct{ Name string }
		State   string
		Answers []string
	}
	w.expect(200, "", "GET", "/api/care/answers/"+token(opaYes), "", &page)
	if page.Text != a.Text || page.From.Name != "Jelle" || page.State != "asked" || len(page.Answers) != 2 {
		t.Errorf("page = %+v", page)
	}

	// Opa answers first by his link; then Oma's answer by hers is too late.
	w.expect(200, "", "POST", "/api/care/answers/"+token(opaYes), `{"answer":"yes"}`, nil)
	w.expect(409, "", "POST", "/api/care/answers/"+w.tokenFor(a.ID, "oma"), `{"answer":"yes"}`, nil)
	w.expect(404, "", "POST", "/api/care/answers/"+token(opaYes), `{"answer":"yes"}`, nil) // spent
	w.expect(404, "", "GET", "/api/care/answers/"+token(opaYes), "", nil)
	w.expect(404, "", "GET", "/api/care/answers/not-a-token", "", nil)
	asks := []askView_{}
	w.expect(200, "jelle", "GET", "/api/care/asks?state=yes", "", &asks)
	if len(asks) != 1 || asks[0].AnsweredBy != w.ids["opa"] {
		t.Errorf("asks = %+v", asks)
	}
}

func TestAnIcantAndAWithdrawnAsk(t *testing.T) {
	w := newWorld(t)
	a := askOmaAndOpa(t, w)
	var no askView_
	w.expect(200, "", "POST", "/api/care/answers/"+w.tokenFor(a.ID, "oma"), `{"answer":"no"}`, &no)
	if no.State != "no" {
		t.Errorf("state = %q", no.State)
	}
	last := w.notifier.Sent()[len(w.notifier.Sent())-1]
	if last.User != w.ids["jelle"] || last.N.Title != "Oma can't" {
		t.Errorf("notification = %+v", last)
	}

	// A new ask, withdrawn before anyone answers.
	b := askOmaAndOpa(t, w)
	w.expect(204, "mila", "DELETE", "/api/care/asks/"+b.ID, "", nil)
	w.expect(409, "", "POST", "/api/care/answers/"+w.tokenFor(b.ID, "oma"), `{"answer":"yes"}`, nil)
	w.expect(409, "jelle", "DELETE", "/api/care/asks/"+b.ID, "", nil)
	w.expect(404, "jelle", "DELETE", "/api/care/asks/unknownid0000000", "", nil)
	w.expect(403, "nina", "DELETE", "/api/care/asks/"+b.ID, "", nil)
}

func TestAskRulesOfWhoMayAnswerAndSee(t *testing.T) {
	w := newWorld(t)
	onWednesday(w)
	legs := legsAt(t, w, "2026-11-11", "16:45", "pick")
	// An ask to Opa alone: only his link answers it.
	var a askView_
	w.expect(201, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"to": []string{w.ids["opa"]}, "kind": "handoff", "legs": legs, "text": "Opa, can you?"}), &a)
	if a.Text != "Opa, can you?" {
		t.Errorf("text = %q", a.Text)
	}
	w.expect(400, "", "POST", "/api/care/answers/"+w.tokenFor(a.ID, "opa"), `{"answer":"maybe"}`, nil)
	var all []askView_
	w.expect(200, "jelle", "GET", "/api/care/asks?state=asked", "", &all)
	if len(all) != 1 {
		t.Errorf("Jelle sees %d asks, want 1", len(all))
	}
	w.expect(403, "nina", "GET", "/api/care/asks", "", nil)
	w.expect(401, "", "GET", "/api/care/asks", "", nil)
}

func TestHandoffAsksOpaForTheFootballPickup(t *testing.T) {
	w := newWorld(t)
	onWednesday(w)
	legs := legsAt(t, w, "2026-11-11", "16:45", "pick")
	var a askView_
	w.expect(201, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"to": []string{w.ids["opa"]}, "kind": "handoff", "legs": legs}), &a)
	if a.Kind != "handoff" || a.State != "asked" || !strings.HasPrefix(a.Text, "Can you pick up Tim at 16:45 on Wednesday 11 November?") {
		t.Fatalf("ask = %+v", a)
	}
	var day dayView
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-11-11", "", &day)
	state := func() string {
		for _, h := range day.Handoffs {
			if h.Time == "16:45" {
				return h.State
			}
		}
		return ""
	}
	if state() != "asked" {
		t.Errorf("the handoff is %q until Opa answers", state())
	}
	var link string
	for _, s := range w.notifier.Sent() {
		if s.User == w.ids["opa"] {
			link = s.N.Links.Yes
		}
	}
	token := strings.SplitN(strings.TrimPrefix(link, "https://harbour.example/answer/"), "?", 2)[0]
	w.expect(200, "", "POST", "/api/care/answers/"+token, `{"answer":"yes"}`, nil)
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-11-11", "", &day)
	for _, h := range day.Handoffs {
		if h.Time == "16:45" && (h.By == nil || *h.By != w.ids["opa"] || h.State != "set") {
			t.Errorf("after Opa's Yes: %+v", h)
		}
	}
	w.expect(400, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"to": []string{w.ids["opa"]}, "kind": "sick", "legs": legs}), nil)
	w.expect(400, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"to": []string{w.ids["opa"]}, "kind": "handoff", "legs": []string{}}), nil)
	w.expect(400, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"to": []string{w.ids["mila"]}, "kind": "handoff", "legs": legs}), nil)
	w.expect(404, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"to": []string{w.ids["opa"]}, "kind": "handoff", "legs": []string{"r:nothing:2026-11-11:pick"}}), nil)
	w.expect(403, "nina", "POST", "/api/care/asks", `{}`, nil)
}

func TestAsksForDaysThatPassedExpire(t *testing.T) {
	w := newWorld(t)
	a := askOmaAndOpa(t, w)
	if err := w.svc.ExpireAsks(); err != nil {
		t.Fatal(err)
	}
	var asks []askView_
	w.expect(200, "jelle", "GET", "/api/care/asks?state=asked", "", &asks)
	if len(asks) != 1 {
		t.Fatalf("asks before the day passes: %+v", asks)
	}
	w.now = time.Date(2026, 11, 12, 8, 0, 0, 0, time.FixedZone("CET", 3600))
	if err := w.svc.ExpireAsks(); err != nil {
		t.Fatal(err)
	}
	w.expect(200, "jelle", "GET", "/api/care/asks?state=withdrawn", "", &asks)
	if len(asks) != 1 || asks[0].ID != a.ID {
		t.Errorf("withdrawn = %+v", asks)
	}
}

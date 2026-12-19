// @file push_test.go
// @description Care notices: asking Oma and Opa (contacts of the Family book, with no account) mails each a notice with two answer links from Jelle; following Opa's Yes link applies the ask and tells Jelle; a contact with no address is not mailed.
package care_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"harbour/internal/care"
	"harbour/internal/push"
	"harbour/internal/push/fakepush"
)

type pushWorld struct {
	*world
	fake *fakepush.Service
	mail *push.RecordingMailer
}

func newPushWorld(t *testing.T) *pushWorld {
	t.Helper()
	w := newWorld(t)
	p := &pushWorld{world: w, fake: fakepush.New(), mail: &push.RecordingMailer{}}
	p.fake.Now = func() time.Time { return w.now }
	ps := push.New(w.srv.App, push.Options{
		Mailer: p.mail, Client: &http.Client{Transport: p.fake.Transport()}, AllowHosts: []string{fakepush.Host},
		Public: func() string { return "https://harbour.example" }, Address: w.svc.Address, Now: func() time.Time { return w.now },
	})
	w.svc.SetNotifier(care.PushNotifier{P: ps})
	return p
}

var linkRe = regexp.MustCompile(`https://harbour\.example/answer/([A-Za-z0-9_-]+)\?a=(yes|no)`)

// Oma and Opa are contacts of the Family book: no account, no phone. Harbour mails each the ask with two links, from
// Jelle, and Opa's Yes applies it once.
func TestAskingContactsMailsThemAndOpasYesIsTold(t *testing.T) {
	p := newPushWorld(t)
	a := askOmaAndOpa(t, p.world)

	notices := p.mail.Sent()
	if len(notices) != 2 {
		t.Fatalf("notices %+v", notices)
	}
	to := map[string]int{}
	for i, n := range notices {
		to[n.To] = i
		if n.From != p.ids["jelle"] || !strings.Contains(n.Text, a.Text) {
			t.Errorf("notice %+v", n)
		}
	}
	oma, opa := notices[to["oma@verbeek.example"]], notices[to["hans@verbeek.example"]]
	if oma.To == "" || opa.To == "" {
		t.Fatalf("recipients %v", to)
	}
	links := linkRe.FindAllStringSubmatch(opa.Text, -1)
	if len(links) != 2 || links[0][2] != "yes" || links[1][2] != "no" || links[0][1] != links[1][1] {
		t.Fatalf("links in %q: %v", opa.Text, links)
	}
	vias := map[string]string{}
	for _, s := range getAsk(t, p.world, a.ID).Sent {
		vias[s.To] = s.Via
	}
	if vias[p.ids["oma"]] != "mail" || vias[p.ids["opa"]] != "mail" {
		t.Errorf("sent = %v", vias)
	}

	// His Yes (no sign-in) applies the ask, once, and tells Jelle by mail (he has no subscription).
	p.expect(200, "", "POST", "/api/care/answers/"+links[0][1], `{"answer":"yes"}`, nil)
	p.expect(404, "", "POST", "/api/care/answers/"+links[0][1], `{"answer":"yes"}`, nil)
	if as := getAsk(t, p.world, a.ID); as.State != "yes" || as.AnsweredBy != p.ids["opa"] {
		t.Errorf("ask = %+v", as)
	}
	notices = p.mail.Sent()
	if last := notices[len(notices)-1]; last.To != "jelle@harbour.test" || !strings.Contains(last.Subject+last.Text, "yes") {
		t.Errorf("Jelle is told by mail: %+v", last)
	}
}

func getAsk(t *testing.T, w *world, id string) askView_ {
	t.Helper()
	var all []askView_
	w.expect(200, "jelle", "GET", "/api/care/asks", "", &all)
	for _, a := range all {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("ask %s not found", id)
	return askView_{}
}

// A contact whose card has no address is simply not mailed: the ask stands and says so ("none").
func TestAContactWithoutAnAddressIsNotMailed(t *testing.T) {
	p := newPushWorld(t)
	onWednesday(p.world)
	legs := legsAt(t, p.world, "2026-11-11", "16:45", "pick")
	eva := "5f0b6c1e-0000-4000-8000-00000000d002" // the babysitter's card has no e-mail address
	var a askView_
	p.expect(201, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"to": []string{eva}, "kind": "handoff", "legs": legs}), &a)
	if n := len(p.mail.Sent()); n != 0 {
		t.Errorf("%d mails for a contact without an address", n)
	}
	got := getAsk(t, p.world, a.ID)
	if len(got.Sent) != 1 || got.Sent[0].Via != "none" {
		t.Errorf("sent = %+v", got.Sent)
	}
	// Someone who is no card of the Family book cannot be asked.
	p.expect(400, "jelle", "POST", "/api/care/asks", jsonBody(t, obj{"to": []string{"5f0b6c1e-0000-4000-8000-0000000000ff"}, "kind": "handoff", "legs": legs}), nil)
}

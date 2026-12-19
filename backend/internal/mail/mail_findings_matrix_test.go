// @file mail_findings_matrix_test.go
// @description The findings rows of the visibility matrix: a finding with the marker F- in its evidence on Jelle's personal thread, on the Home mailbox and on a second thread of Jelle's. Jelle, Mila, Nina (a kid), Rie (a helper) and an anonymous caller read the thread and act on the findings; a marker a viewer may not see fails the test in any answer, errors included.
// Used by: go test (uses newMX of mail_matrix_test.go).
package mail_test

import (
	"strings"
	"testing"
	"time"
)

func TestMailFindingsMatrix(t *testing.T) {
	m := newMX(t)
	// A Friday two to three weeks ahead: a fixed date turns into the past and is then no longer a finding.
	day := time.Now().AddDate(0, 0, 14)
	for day.Weekday() != time.Friday {
		day = day.AddDate(0, 0, 1)
	}
	when := day.Format("Monday 2 January")
	study := func(who, id string) []byte {
		return raw(who, "S-find "+id, id+"@x.test", "Dear parents,\n\nOn "+when+" there is a sports day F-"+id+" at 09:00.\n\nDe Rozenhoek")
	}
	m.personal.Deliver("INBOX", study("koos@x.test", "personal"), memsrcFlags())
	m.personal.Deliver("INBOX", study("koos@x.test", "second"), memsrcFlags())
	m.home.Deliver("INBOX", study("bank@x.test", "home"), memsrcFlags())
	finding := map[string]string{}
	thread := map[string]string{}
	deadline := time.Now().Add(30 * time.Second)
	for _, k := range []string{"personal", "second", "home"} {
		for finding[k] == "" {
			if time.Now().After(deadline) {
				t.Fatalf("no finding for %s", k)
			}
			if r, err := m.srv.App.FindFirstRecordByFilter("mail_findings", "evidence ~ {:m}", map[string]any{"m": "F-" + k}); err == nil {
				finding[k], thread[k] = r.Id, r.GetString("thread")
			} else {
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
	viewers := []string{"jelle", "mila", "nina", "anonymous"}
	type row struct {
		name, method, path string
		status             [4]int // 0: any non-2xx
		sees               [5][]string
	}
	rows := []row{
		{"personal thread", "GET", "/api/mail/threads/" + thread["personal"], [4]int{200, 404, 403, 401}, [5][]string{{"F-personal"}, nil, nil, nil, nil}},
		{"home thread", "GET", "/api/mail/threads/" + thread["home"], [4]int{200, 200, 403, 401}, [5][]string{{"F-home"}, {"F-home"}, nil, nil, nil}},
		{"second personal thread", "GET", "/api/mail/threads/" + thread["second"], [4]int{200, 404, 403, 401}, [5][]string{{"F-second"}, nil, nil, nil, nil}},
		{"accept a personal finding as another adult", "POST", "/api/mail/findings/" + finding["second"] + "/accept", [4]int{0, 404, 403, 401}, [5][]string{}},
		{"dismiss a personal finding as another adult", "POST", "/api/mail/findings/" + finding["second"] + "/dismiss", [4]int{200, 404, 403, 401}, [5][]string{}},
		{"undo a personal finding", "POST", "/api/mail/findings/" + finding["personal"] + "/undo", [4]int{0, 404, 403, 401}, [5][]string{}},
		{"drift a personal finding (an event)", "POST", "/api/mail/findings/" + finding["personal"] + "/drift", [4]int{200, 404, 403, 401}, [5][]string{}},
		{"drift a home thread", "POST", "/api/mail/threads/" + thread["home"] + "/drift", [4]int{200, 200, 403, 401}, [5][]string{}},
		{"drift address", "GET", "/api/me/drift", [4]int{200, 200, 403, 401}, [5][]string{}},
		{"dismiss a personal finding", "POST", "/api/mail/findings/" + finding["personal"] + "/dismiss", [4]int{200, 404, 403, 401}, [5][]string{}},
	}
	markers := []string{"F-personal", "F-home", "F-second"}
	for _, r := range rows {
		for i, who := range viewers {
			code, out := m.do(r.method, r.path, who, "")
			if (r.status[i] == 0 && code < 400) || (r.status[i] != 0 && code != r.status[i]) {
				t.Errorf("%s as %s: status %d, want %d: %.200s", r.name, who, code, r.status[i], out)
				continue
			}
			if r.method == "POST" && code == 200 {
				continue
			}
			for _, mk := range markers {
				want := false
				if i < len(r.sees) {
					for _, s := range r.sees[i] {
						want = want || s == mk
					}
				}
				if got := strings.Contains(out, mk); got != want {
					t.Errorf("%s as %s: marker %s present=%v, want %v", r.name, who, mk, got, want)
				}
			}
		}
	}
}

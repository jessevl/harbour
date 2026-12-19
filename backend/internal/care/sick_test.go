// @file sick_test.go
// @description Handler tests of sick days: who can stay with Pip on Wednesday, and applying the choice with each option and both switches: the prepared mail to De Berkhof in the fake drafts, the 17:45 pick-up gone from Mila's day, the ask to Oma and Opa and its gap until Oma says yes.
package care_test

import (
	"strings"
	"testing"
	"time"
)

// onWednesday moves the clock to Wednesday 11 November, the day of the sick child.
func onWednesday(w *world) { w.now = time.Date(2026, 11, 11, 7, 42, 0, 0, time.FixedZone("CET", 3600)) }

type sickDay struct {
	Day struct {
		Blocks []struct {
			Child, Kind, State string
			People             []string
		}
		Handoffs []handoffView
	}
	Ask *struct {
		ID, Kind, State string
		To              []string
	}
	Draft  string
	Mailto string
	Drafts []map[string]any
}

func TestSickOptions(t *testing.T) {
	w := newWorld(t)
	onWednesday(w)
	var v struct {
		Blocks  []struct{ Kind, From, To string }
		Options []struct {
			Kind     string
			Selected bool
			Person   string
			Facts    []struct {
				Kind   string
				Time   string
				Count  int
				Starts []string
			}
		}
		Moves []handoffView
		Mail  *struct {
			Template, Subject string
			To                []string
		}
	}
	w.expect(200, "jelle", "GET", "/api/care/sick?child="+w.ids["pip"]+"&date=2026-11-11", "", &v)
	if len(v.Blocks) != 1 || v.Blocks[0].Kind != "day" || len(v.Moves) != 2 {
		t.Errorf("blocks %+v moves %d", v.Blocks, len(v.Moves))
	}
	if len(v.Options) != 3 || v.Options[0].Kind != "helper" || !v.Options[0].Selected || v.Options[0].Facts[0].Kind != "free-until" || v.Options[0].Facts[0].Time != "12:30" {
		t.Fatalf("options = %+v", v.Options)
	}
	if o := v.Options[1]; o.Person != w.ids["jelle"] || o.Facts[0].Kind != "meetings" || o.Facts[0].Count != 2 || strings.Join(o.Facts[0].Starts, ",") != "10:00,14:00" {
		t.Errorf("Jelle's option = %+v", o)
	}
	if o := v.Options[2]; o.Person != w.ids["mila"] || o.Facts[0].Kind != "office" {
		t.Errorf("Mila's option = %+v", o)
	}
	if v.Mail == nil || v.Mail.Template != "sick" || v.Mail.Subject != "Pip is ill today" || v.Mail.To[0] != "planning@berkhof.example" {
		t.Errorf("mail = %+v", v.Mail)
	}
	w.expect(400, "jelle", "GET", "/api/care/sick?child=nobody&date=2026-11-11", "", nil)
	w.expect(400, "jelle", "GET", "/api/care/sick?child="+w.ids["pip"]+"&date=eleven", "", nil)
	w.expect(403, "nina", "GET", "/api/care/sick?child="+w.ids["pip"], "", nil)
	w.expect(401, "", "GET", "/api/care/sick?child="+w.ids["pip"], "", nil)
}

func TestPipIsIll(t *testing.T) {
	w := newWorld(t)
	onWednesday(w)
	pip := w.ids["pip"]
	body := jsonBody(t, obj{"child": pip, "date": "2026-11-11", "stays": obj{"kind": "helper", "helpers": []string{w.ids["oma"], w.ids["opa"]}}, "tellPlace": true, "move": true})
	var got sickDay
	w.expect(201, "jelle", "POST", "/api/care/sick", body, &got)

	// The prepared mail to De Berkhof is in Jelle's drafts and nothing was sent.
	if got.Draft == "" || len(w.drafts.drafts) != 1 || w.drafts.owners[0] != w.ids["jelle"] {
		t.Fatalf("draft %q, drafts %+v", got.Draft, w.drafts.drafts)
	}
	d := w.drafts.drafts[0]
	if d.To[0] != "planning@berkhof.example" || d.Subject != "Pip is ill today" ||
		d.Body != "Hello De Berkhof,\n\nPip is ill and will not come today, Wednesday 11 November.\n\nKind regards,\nJelle" {
		t.Errorf("draft = %+v", d)
	}

	// Pip stays with Oma and Opa (asked); the 17:45 pick-up is no longer on Mila's day.
	var pipBlocks int
	for _, b := range got.Day.Blocks {
		if b.Child == pip {
			pipBlocks++
			if b.Kind != "helper-ours" || b.State != "asked" {
				t.Errorf("Pip's block = %+v", b)
			}
		}
	}
	if pipBlocks != 1 {
		t.Errorf("%d blocks for Pip", pipBlocks)
	}
	for _, h := range got.Day.Handoffs {
		if h.Time == "17:45" {
			t.Errorf("the 17:45 pick-up is still there: %+v", h)
		}
	}
	if got.Ask == nil || got.Ask.Kind != "sick" || got.Ask.State != "asked" || len(got.Ask.To) != 2 {
		t.Fatalf("ask = %+v", got.Ask)
	}

	// Oma says yes: the block loses its state.
	w.expect(200, "", "POST", "/api/care/answers/"+w.tokenFor(got.Ask.ID, "oma"), `{"answer":"yes"}`, nil)
	var day struct {
		Blocks []struct{ Child, State string }
	}
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-11-11", "", &day)
	for _, b := range day.Blocks {
		if b.Child == pip && b.State != "" {
			t.Errorf("state after yes: %q", b.State)
		}
	}
}

func TestSickWithAParentStayingAndTheSwitchesOff(t *testing.T) {
	w := newWorld(t)
	onWednesday(w)
	pip := w.ids["pip"]
	var got sickDay
	w.expect(201, "jelle", "POST", "/api/care/sick", jsonBody(t, obj{"child": pip, "date": "2026-11-11", "stays": obj{"kind": "adult", "person": w.ids["mila"]}, "tellPlace": false, "move": false}), &got)
	if got.Ask != nil || got.Draft != "" || len(w.drafts.drafts) != 0 {
		t.Errorf("ask %+v draft %q", got.Ask, got.Draft)
	}
	for _, b := range got.Day.Blocks {
		if b.Child == pip && (b.Kind != "home" || b.People[0] != w.ids["mila"]) {
			t.Errorf("Pip's block = %+v", b)
		}
	}
	// Without the switch, Jelle's drop-off and Mila's pick-up stay as stored handoffs (Mila is the one staying, so only Jelle's remains).
	if n, _ := w.srv.App.CountRecords("handoffs"); n != 5 {
		t.Errorf("%d stored handoffs, want the seed's 4 and Jelle's drop-off", n)
	}
}

func TestSickMailtoWithoutAMailAccountAndRefusals(t *testing.T) {
	w := newWorld(t)
	onWednesday(w)
	w.drafts.none = true
	pip := w.ids["pip"]
	var got sickDay
	w.expect(201, "jelle", "POST", "/api/care/sick", jsonBody(t, obj{"child": pip, "date": "2026-11-11", "stays": obj{"kind": "adult", "person": w.ids["jelle"]}, "tellPlace": true, "move": true}), &got)
	if !strings.HasPrefix(got.Mailto, "mailto:planning@berkhof.example?subject=Pip%20is%20ill%20today&body=Hello%20De%20Berkhof") || got.Draft != "" {
		t.Errorf("mailto = %q draft %q", got.Mailto, got.Draft)
	}
	stay := obj{"kind": "adult", "person": w.ids["mila"]}
	for name, bad := range map[string]obj{
		"no care that day":   {"child": pip, "date": "2026-11-14", "stays": stay},
		"not a kid":          {"child": w.ids["jelle"], "date": "2026-11-12", "stays": stay},
		"bad date":           {"child": pip, "date": "x", "stays": stay},
		"no helpers":         {"child": pip, "date": "2026-11-12", "stays": obj{"kind": "helper", "helpers": []string{}}},
		"a parent as helper": {"child": pip, "date": "2026-11-12", "stays": obj{"kind": "helper", "helpers": []string{w.ids["mila"]}}},
		"unknown stay":       {"child": pip, "date": "2026-11-12", "stays": obj{"kind": "robot"}},
	} {
		w.expect(400, "jelle", "POST", "/api/care/sick", jsonBody(t, bad), nil)
		_ = name
	}
	w.expect(403, "nina", "POST", "/api/care/sick", `{}`, nil)
	w.expect(401, "", "POST", "/api/care/sick", `{}`, nil)
}

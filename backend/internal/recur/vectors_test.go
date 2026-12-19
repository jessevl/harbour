// @file vectors_test.go
// @description Runs every case of shared/recur-vectors.json against Expand.
// Used by: go test.
package recur

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"harbour/internal/contentline"
)

type vectorInstance struct {
	RecurrenceID string `json:"recurrenceId"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Override     bool   `json:"override"`
	Status       string `json:"status"`
	Orphan       bool   `json:"orphan"`
}

type vectorCase struct {
	Name   string `json:"name"`
	Zone   string `json:"zone"`
	ICS    string `json:"ics"`
	Window struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"window"`
	ClosedDays []string         `json:"closedDays"`
	Expect     []vectorInstance `json:"expect"`
}

// sameMoment compares an expected RFC 3339 instant or date with got: the instant and the offset must both match;
// a date matches the civil date of got.
func sameMoment(t *testing.T, label, want string, got time.Time, display *time.Location) {
	t.Helper()
	if len(want) == 10 {
		if g := got.In(display).Format("2006-01-02"); g != want {
			t.Errorf("%s: got %s, want date %s", label, g, want)
		}
		return
	}
	w, err := time.Parse(time.RFC3339, want)
	if err != nil {
		t.Fatalf("%s: bad expectation %q: %v", label, want, err)
	}
	_, wantOff := w.Zone()
	_, gotOff := got.Zone()
	if !w.Equal(got) || wantOff != gotOff {
		t.Errorf("%s: got %s, want %s", label, got.Format(time.RFC3339), want)
	}
}

func TestVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "shared", "recur-vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []vectorCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) != 39 {
		t.Fatalf("expected 39 cases, found %d", len(file.Cases))
	}
	for _, c := range file.Cases {
		t.Run(c.Name, func(t *testing.T) {
			display, err := time.LoadLocation(c.Zone)
			if err != nil {
				t.Fatal(err)
			}
			root, err := contentline.Parse([]byte(c.ICS))
			if err != nil {
				t.Fatal(err)
			}
			from, _ := time.Parse(time.RFC3339, c.Window.From)
			to, _ := time.Parse(time.RFC3339, c.Window.To)
			opt := Options{From: from, To: to, Display: display}
			if len(c.ClosedDays) > 0 {
				closed := map[Date]bool{}
				for _, s := range c.ClosedDays {
					d, err := time.Parse("2006-01-02", s)
					if err != nil {
						t.Fatal(err)
					}
					closed[Date{d.Year(), d.Month(), d.Day()}] = true
				}
				opt.ClosedDay = func(d Date) bool { return closed[d] }
			}
			got, err := Expand(root, opt)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(c.Expect) {
				for _, g := range got {
					t.Logf("got %s - %s (rid %s)", g.Start.Format(time.RFC3339), g.End.Format(time.RFC3339), g.RecurrenceID.Format(time.RFC3339))
				}
				t.Fatalf("got %d instances, want %d", len(got), len(c.Expect))
			}
			for i, want := range c.Expect {
				g := got[i]
				label := "instance " + want.Start
				sameMoment(t, label+" start", want.Start, g.Start, display)
				sameMoment(t, label+" end", want.End, g.End, display)
				sameMoment(t, label+" recurrenceId", want.RecurrenceID, g.RecurrenceID, display)
				if g.Override != want.Override {
					t.Errorf("%s: override %v, want %v", label, g.Override, want.Override)
				}
				if g.Cancelled != (want.Status == "cancelled") {
					t.Errorf("%s: cancelled %v, want %q", label, g.Cancelled, want.Status)
				}
				if g.Orphan != want.Orphan {
					t.Errorf("%s: orphan %v, want %v", label, g.Orphan, want.Orphan)
				}
				if g.DateOnly != (len(want.Start) == 10) {
					t.Errorf("%s: dateOnly %v", label, g.DateOnly)
				}
			}
		})
	}
}

// @file vectors_test.go
// @description Runs every case of shared/care-vectors.json against the engine: the base household plus each case's added
// inputs, one query, and the expected answer. The expected JSON is matched as a subset of the engine's JSON (every key it
// names must be there and equal; arrays must be as long and in the same order), so fields a case does not pin are free.
// An unknown query kind fails the test: adding a case needs code.
// Used by: go test.
package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"harbour/internal/care/model"
)

type vectorFile struct {
	Base  Inputs       `json:"base"`
	Cases []vectorCase `json:"cases"`
}

type vectorQuery struct {
	Kind  string       `json:"kind"`
	From  model.Date   `json:"from"`
	To    model.Date   `json:"to"`
	Days  int          `json:"days"`
	Date  model.Date   `json:"date"`
	Child string       `json:"child"`
	Now   model.Time   `json:"now"`
	Draft []model.Rule `json:"draft"`
	Rule  string       `json:"rule"`
}

type vectorCase struct {
	Name   string          `json:"name"`
	Today  model.Date      `json:"today"`
	Viewer string          `json:"viewer"`
	Add    Inputs          `json:"add"`
	Query  vectorQuery     `json:"query"`
	Expect json.RawMessage `json:"expect"`
}

func loadVectors(t testing.TB) vectorFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "shared", "care-vectors.json"))
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var f vectorFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("decode vectors: %v", err)
	}
	return f
}

// merge appends a case's inputs to the base's lists.
func merge(base, add Inputs) Inputs {
	out := base
	out.TermCalendar = append(append([]model.Range(nil), base.TermCalendar...), add.TermCalendar...)
	out.Places = append(append([]model.Place(nil), base.Places...), add.Places...)
	out.Homes = append(append([]model.Home(nil), base.Homes...), add.Homes...)
	out.Rules = append(append([]model.Rule(nil), base.Rules...), add.Rules...)
	out.Overrides = append(append([]model.Override(nil), base.Overrides...), add.Overrides...)
	out.Closures = append(append([]model.Closure(nil), base.Closures...), add.Closures...)
	out.Handoffs = append(append([]model.StoredHandoff(nil), base.Handoffs...), add.Handoffs...)
	out.Marks = append(append([]model.Mark(nil), base.Marks...), add.Marks...)
	out.HelperAway = append(append([]model.Away(nil), base.HelperAway...), add.HelperAway...)
	out.Asks = append(append([]model.Ask(nil), base.Asks...), add.Asks...)
	out.Events = append(append([]model.BusyEvent(nil), base.Events...), add.Events...)
	out.People = append(append([]model.Person(nil), base.People...), add.People...)
	return out
}

// asJSON encodes a value and decodes it again as generic JSON, the form the expectations are compared in.
func asJSON(t testing.TB, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode answer: %v", err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("decode answer: %v", err)
	}
	return out
}

// subset reports where got differs from want, where want names the keys it pins.
func subset(path string, want, got any) error {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: want an object, got %s", path, brief(got))
		}
		keys := make([]string, 0, len(w))
		for k := range w {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			gv, present := g[k]
			if !present {
				if w[k] == nil {
					continue
				}
				return fmt.Errorf("%s/%s: missing, want %s", path, k, brief(w[k]))
			}
			if err := subset(path+"/"+k, w[k], gv); err != nil {
				return err
			}
		}
		return nil
	case []any:
		g, ok := got.([]any)
		if !ok {
			return fmt.Errorf("%s: want an array, got %s", path, brief(got))
		}
		if len(g) != len(w) {
			return fmt.Errorf("%s: want %d items, got %d: %s", path, len(w), len(g), brief(got))
		}
		for i := range w {
			if err := subset(fmt.Sprintf("%s/%d", path, i), w[i], g[i]); err != nil {
				return err
			}
		}
		return nil
	case float64:
		g, ok := got.(float64)
		if !ok || math.Abs(g-w) > 1e-9 {
			return fmt.Errorf("%s: want %v, got %s", path, w, brief(got))
		}
		return nil
	}
	if !reflect.DeepEqual(want, got) {
		return fmt.Errorf("%s: want %s, got %s", path, brief(want), brief(got))
	}
	return nil
}

func brief(v any) string {
	b, _ := json.Marshal(v)
	s := string(b)
	if len(s) > 600 {
		s = s[:600] + "…"
	}
	return s
}

// expectation decodes the case's expect object, removing keys the test handles itself.
func expectation(t testing.TB, c vectorCase, drop ...string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(c.Expect, &m); err != nil {
		t.Fatalf("decode expect: %v", err)
	}
	for _, k := range drop {
		delete(m, k)
	}
	return m
}

func TestVectors(t *testing.T) {
	f := loadVectors(t)
	if len(f.Cases) < 8 {
		t.Fatalf("expected at least 8 cases, got %d", len(f.Cases))
	}
	names := map[string]bool{}
	for _, c := range f.Cases {
		c := c
		if names[c.Name] {
			t.Fatalf("duplicate case name %q", c.Name)
		}
		names[c.Name] = true
		t.Run(c.Name, func(t *testing.T) {
			in := merge(f.Base, c.Add)
			in.Today = c.Today
			runVector(t, &in, c)
		})
	}
}

func runVector(t *testing.T, in *Inputs, c vectorCase) {
	q := c.Query
	check := func(want map[string]any, got any) {
		t.Helper()
		if err := subset("", want, asJSON(t, got)); err != nil {
			t.Error(err)
		}
	}
	switch q.Kind {
	case "week":
		w := Week(in, q.From)
		check(expectation(t, c, "panel"), w)
		if raw := expectation(t, c)["panel"]; raw != nil {
			checkPanel(t, in, raw.(map[string]any))
		}
	case "day":
		check(expectation(t, c), Day(in, q.Date))
	case "plan":
		check(expectation(t, c), Plan(in, q.Date))
	case "sick":
		check(expectation(t, c, "apply"), Sick(in, q.Child, q.Date, c.Viewer))
		if raw := expectation(t, c)["apply"]; raw != nil {
			checkSickApply(t, in, q, raw.(map[string]any))
		}
	case "today":
		check(expectation(t, c), map[string]any{"steps": Today(in, q.Date, q.Now)})
	case "preview":
		check(expectation(t, c), Preview(in, q.Draft))
	case "rule-dates":
		check(expectation(t, c), map[string]any{"dates": RuleDates(in, q.Rule, q.From, q.To)})
	default:
		t.Fatalf("unknown query kind %q: add code for it", q.Kind)
	}
}

// checkPanel compares the case's panel with the day panel of the block it names.
func checkPanel(t *testing.T, in *Inputs, want map[string]any) {
	t.Helper()
	child, date := want["child"].(string), model.Date(want["date"].(string))
	wantBlock := want["block"].(map[string]any)
	dv := Day(in, date)
	for _, b := range dv.Blocks {
		if b.Child != child || b.Kind != wantBlock["kind"] {
			continue
		}
		p := dv.Panel[b.Key]
		got := asJSON(t, p).(map[string]any)
		got["child"], got["date"], got["block"] = child, string(date), asJSON(t, b)
		if err := subset("panel", want, got); err != nil {
			t.Error(err)
		}
		return
	}
	t.Errorf("panel: no %s block for %s on %s", wantBlock["kind"], child, date)
}

// checkSickApply applies a sick day to the inputs and reads the day back.
func checkSickApply(t *testing.T, in *Inputs, q vectorQuery, want map[string]any) {
	t.Helper()
	staysJSON, _ := json.Marshal(want["stays"])
	var stays model.Stays
	if err := json.Unmarshal(staysJSON, &stays); err != nil {
		t.Fatal(err)
	}
	req := model.SickRequest{Child: q.Child, Date: q.Date, Stays: stays, TellPlace: want["tellPlace"] == true, Move: want["move"] == true}
	changes, err := ApplySick(in, req)
	if err != nil {
		t.Fatal(err)
	}
	next := *in
	next.Overrides = append(append([]model.Override(nil), in.Overrides...), changes.Override)
	next.Overrides[len(next.Overrides)-1].ID = "o-sick"
	next.Handoffs = append(append([]model.StoredHandoff(nil), in.Handoffs...), changes.Handoffs...)
	day := Day(&next, q.Date)
	var childBlocks []model.Block
	for _, b := range day.Blocks {
		if b.Child == q.Child {
			childBlocks = append(childBlocks, b)
		}
	}
	got := map[string]any{"blocks": childBlocks, "handoffs": day.Handoffs, "ask": changes.Ask}
	if req.TellPlace && len(changes.Mails) == 0 {
		t.Errorf("sick day with tellPlace made no mail")
	}
	if err := subset("apply", want["result"], asJSON(t, got)); err != nil {
		t.Error(err)
	}
	if strings.Contains(brief(asJSON(t, changes.Override)), `"block":null`) {
		t.Errorf("sick override has no block")
	}
}

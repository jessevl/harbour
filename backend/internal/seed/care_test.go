// @file care_test.go
// @description The seed's plan reproduces the seed's week exactly: after seed.Ensure, the care rows are loaded from the database for 9 to 15 November, the study day's closure is added as the vectors' case does, and the engine's week must match the case's expected blocks, handoffs, helpers row and status line.
// Also checks that Oma and Opa are contacts rather than people and that seeding twice writes the care once.
package seed_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/care"
	"harbour/internal/care/engine"
	"harbour/internal/care/model"
	"harbour/internal/seed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

type vectorCase struct {
	Name   string          `json:"name"`
	Expect json.RawMessage `json:"expect"`
}

// subset reports where got differs from want, where want names the keys it pins (as the engine's vectors test does).
func subset(path string, want, got any) error {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: want an object, got %v", path, got)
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
				return fmt.Errorf("%s/%s: missing, want %v", path, k, w[k])
			}
			if err := subset(path+"/"+k, w[k], gv); err != nil {
				return err
			}
		}
		return nil
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return fmt.Errorf("%s: want %d items, got %v", path, len(w), got)
		}
		for i := range w {
			if err := subset(fmt.Sprintf("%s/%d", path, i), w[i], g[i]); err != nil {
				return err
			}
		}
		return nil
	case float64:
		if g, ok := got.(float64); !ok || math.Abs(g-w) > 1e-9 {
			return fmt.Errorf("%s: want %v, got %v", path, w, got)
		}
		return nil
	}
	if !reflect.DeepEqual(want, got) {
		return fmt.Errorf("%s: want %v, got %v", path, want, got)
	}
	return nil
}

// realIDs replaces the vectors' symbolic ids in every string of the value.
func realIDs(v any, ids map[string]string) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = realIDs(e, ids)
		}
	case []any:
		for i, e := range x {
			x[i] = realIDs(e, ids)
		}
	case string:
		if id, ok := ids[x]; ok {
			return id
		}
	}
	return v
}

func TestTheSeedReproducesH13Exactly(t *testing.T) {
	app := testutil.NewApp(t)
	if err := seed.Ensure(app, testutil.Password); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "shared", "care-vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []vectorCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var h13 *vectorCase
	for i := range file.Cases {
		if strings.HasPrefix(file.Cases[i].Name, "the week of 9 November") {
			h13 = &file.Cases[i]
		}
	}
	if h13 == nil {
		t.Fatal("the vectors have no seed week case")
	}

	store := calstore.New(app)
	svc := care.New(app, store, visibility.New(app, store), care.Deps{Now: func() time.Time { return time.Date(2026, 11, 9, 7, 42, 0, 0, time.FixedZone("CET", 3600)) }})
	in, err := svc.LoadInputs(context.Background(), nil, "2026-11-09", "2026-11-22")
	if err != nil {
		t.Fatal(err)
	}

	// The vectors name people and places by symbols; the database has real ids.
	ids := map[string]string{}
	for _, p := range in.People {
		ids[strings.ToLower(strings.Fields(p.Name)[0])] = p.ID
	}
	ids["rie"], ids["hans"] = ids["oma"], ids["opa"]
	for _, p := range in.Places {
		ids[map[string]string{"De Rozenhoek": "rozenhoek", "Pre-school group": "preschool", "De Berkhof": "berkhof", "Het Speelhoek": "speelhoek"}[p.Name]] = p.ID
	}

	for _, o := range in.Overrides {
		if o.Reason == model.ReasonEvent {
			ids["o-sports-day"] = o.ID
		}
	}

	b, _ := json.Marshal(engine.Week(in, "2026-11-09"))
	var got any
	_ = json.Unmarshal(b, &got)
	var want map[string]any
	if err := json.Unmarshal(h13.Expect, &want); err != nil {
		t.Fatal(err)
	}
	want = realIDs(want, ids).(map[string]any)
	panel, _ := want["panel"].(map[string]any)
	delete(want, "panel")
	if err := subset("", want, got); err != nil {
		t.Errorf("the seed's week is not the vectors' week:\n%v", err)
	}
	// The day panel of the block the case names: its handoffs, group and leader.
	wb, _ := panel["block"].(map[string]any)
	dv := engine.Day(in, model.Date(panel["date"].(string)))
	found := false
	for _, blk := range dv.Blocks {
		if blk.Child != panel["child"] || blk.Kind != wb["kind"] {
			continue
		}
		found = true
		pj, _ := json.Marshal(dv.Panel[blk.Key])
		var gotPanel map[string]any
		_ = json.Unmarshal(pj, &gotPanel)
		wantPanel := map[string]any{}
		for k, v := range panel {
			if k != "child" && k != "date" && k != "block" {
				wantPanel[k] = v
			}
		}
		if err := subset("panel", wantPanel, gotPanel); err != nil {
			t.Errorf("the panel is not the vectors' panel: %v", err)
		}
	}
	if !found {
		t.Error("no block for the panel")
	}
}

func TestSeedingTwiceWritesTheCareOnce(t *testing.T) {
	app := testutil.NewApp(t)
	for i := 0; i < 2; i++ {
		if err := seed.Ensure(app, testutil.Password); err != nil {
			t.Fatal(err)
		}
	}
	for table, want := range map[string]int{"places": 4, "care_rules": 27, "care_overrides": 1, "handoffs": 4, "helper_away": 2} {
		if n, _ := app.CountRecords(table); int(n) != want {
			t.Errorf("%s: %d rows, want %d", table, n, want)
		}
	}
	// Oma and Opa are cards of the Family book: no account, and no kid signs in either.
	for _, email := range []string{"rie@harbour.test", "nina@harbour.test"} {
		if _, err := app.FindAuthRecordByEmail("users", email); err == nil {
			t.Errorf("%s can sign in", email)
		}
	}
	if n, _ := app.CountRecords("users"); n != 5 {
		t.Errorf("%d people, want Jelle, Mila and three kids", n)
	}
}

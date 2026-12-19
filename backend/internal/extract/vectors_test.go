// vectors_test.go: runs every case and every thread step of shared/extract-vectors.json (findings, the thread rollup). The same file gives the mail package its tray and children cases.
// A finding must equal the expected one in every field except evidence, which must be contained in the sentence the finding came from.

package extract

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

type vectorFile struct {
	Context Context      `json:"context"`
	Cases   []vectorCase `json:"cases"`
}

type vectorCase struct {
	Name     string           `json:"name"`
	Lang     string           `json:"lang"`
	Kind     string           `json:"kind"`
	Events   *[]ExistingEvent `json:"events"`
	Messages []Message        `json:"messages"`
	Expect   struct {
		Findings     []map[string]any `json:"findings"`
		Tray         *string          `json:"tray"`
		QuickReplies *bool            `json:"quickReplies"`
		ForPeople    []string         `json:"forPeople"`
	} `json:"expect"`
	Steps []struct {
		After    int              `json:"after"`
		Findings []map[string]any `json:"findings"`
	} `json:"steps"`
	Note string `json:"note"`
}

func loadVectors(t testing.TB) vectorFile {
	t.Helper()
	raw, err := os.ReadFile("../../../shared/extract-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectorFile
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// flat renders a finding in the vectors' shape: its base fields next to its payload's.
func flat(t testing.TB, f Finding) map[string]any {
	t.Helper()
	var payload any
	switch f.Kind {
	case KindEvent:
		payload = f.Event
	case KindInvite:
		payload = f.Invite
	case KindIcs:
		payload = f.Ics
	default:
		t.Fatalf("finding of kind %q", f.Kind)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["kind"], m["message"], m["state"] = f.Kind, f.Message, f.State
	if f.Evidence == "" {
		m["evidence"] = nil
	} else {
		m["evidence"] = f.Evidence
	}
	return m
}

func describe(m map[string]any) string {
	raw, _ := json.Marshal(m)
	return string(raw)
}

// compareFindings reports every difference between the findings found and the findings expected.
func compareFindings(t *testing.T, got []Finding, want []map[string]any) {
	t.Helper()
	var problems []string
	for i := 0; i < len(got) || i < len(want); i++ {
		switch {
		case i >= len(got):
			problems = append(problems, fmt.Sprintf("missing %d: %s", i, describe(want[i])))
		case i >= len(want):
			problems = append(problems, fmt.Sprintf("extra %d: %s", i, describe(flat(t, got[i]))))
		default:
			g, w := flat(t, got[i]), want[i]
			ge, we := g["evidence"], w["evidence"]
			delete(g, "evidence")
			delete(w, "evidence")
			if !reflect.DeepEqual(g, w) {
				problems = append(problems, fmt.Sprintf("finding %d differs\n   got  %s\n   want %s", i, describe(g), describe(w)))
			}
			switch we := we.(type) {
			case nil:
				if ge != nil {
					problems = append(problems, fmt.Sprintf("finding %d: evidence %v, want none", i, ge))
				}
			case string:
				if s, _ := ge.(string); !strings.Contains(s, we) {
					problems = append(problems, fmt.Sprintf("finding %d: evidence %q does not contain %q", i, s, we))
				}
			}
		}
	}
	if len(problems) > 0 {
		t.Errorf("%s", strings.Join(problems, "\n"))
	}
}

func TestVectors(t *testing.T) {
	v := loadVectors(t)
	if len(v.Cases) < 60 {
		t.Fatalf("only %d cases", len(v.Cases))
	}
	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			cx := v.Context
			if c.Events != nil {
				cx.Events = *c.Events
			}
			switch c.Kind {
			case "message":
				compareFindings(t, Find(c.Messages[0], cx), c.Expect.Findings)
			case "thread":
				for _, s := range c.Steps {
					rollup, _ := Thread(c.Messages[:s.After], cx)
					t.Run(fmt.Sprintf("after-%d", s.After), func(t *testing.T) { compareFindings(t, rollup, s.Findings) })
				}
				rollup, _ := Thread(c.Messages, cx)
				compareFindings(t, rollup, c.Expect.Findings)
			default:
				t.Fatalf("kind %q", c.Kind)
			}
			if c.Expect.QuickReplies != nil {
				last := c.Messages[len(c.Messages)-1]
				fs := Find(last, cx)
				asks := AsksReader(last)
				for _, f := range fs {
					asks = asks || f.State == StateOffered
				}
				if asks != *c.Expect.QuickReplies {
					t.Errorf("quick replies offered = %v, want %v", asks, *c.Expect.QuickReplies)
				}
			}
		})
	}
}

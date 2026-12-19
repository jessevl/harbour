// @file reader_for_test.go
// @description An event made from mail is for the reader when the mail named no one and is in their own account;
// the Home mailbox's stays for no one, and a mail that names someone keeps them.
package mail

import (
	"encoding/json"
	"slices"
	"testing"

	"harbour/internal/extract"
)

func TestReaderFor(t *testing.T) {
	cases := []struct {
		name          string
		forIDs        []string
		owner, reader string
		want          []string
	}{
		{"own account, no one named", nil, "jelle", "jelle", []string{"jelle"}},
		{"own account, empty list", []string{}, "jelle", "jelle", []string{"jelle"}},
		{"own account, someone named", []string{"nina"}, "jelle", "jelle", []string{"nina"}},
		{"Home mailbox", []string{}, "", "jelle", []string{}},
		{"another person's account", nil, "mila", "jelle", nil},
	}
	for _, c := range cases {
		if got := readerFor(c.forIDs, c.owner, c.reader); !slices.Equal(got, c.want) {
			t.Errorf("%s: readerFor = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestWithReaderShowsOnlyAnOfferedNewEvent(t *testing.T) {
	ev := json.RawMessage(`{"summary":"Party","for":[]}`)
	forOf := func(v FindingView) []string {
		var e struct {
			For []string `json:"for"`
		}
		_ = json.Unmarshal(v.Event, &e)
		return e.For
	}
	offered := FindingView{Kind: extract.KindEvent, State: extract.StateOffered, Event: ev}
	if got := forOf(withReader(offered, "jelle", "jelle")); !slices.Equal(got, []string{"jelle"}) {
		t.Errorf("own account: for = %v", got)
	}
	if got := forOf(withReader(offered, "", "jelle")); len(got) != 0 {
		t.Errorf("Home mailbox: for = %v", got)
	}
	matched := offered
	matched.Match = map[string]any{"object": "x"}
	if got := forOf(withReader(matched, "jelle", "jelle")); len(got) != 0 {
		t.Errorf("a match patches an event: for = %v", got)
	}
	accepted := offered
	accepted.State = StateAccepted
	if got := forOf(withReader(accepted, "jelle", "jelle")); len(got) != 0 {
		t.Errorf("an accepted finding stays as stored: for = %v", got)
	}
}

// @file reader_for.go
// @description Who an event made from mail is for when the mail named no one: the reader, when the mail is in their
// own account (a personal account has one owner, and only they read it); the Home mailbox's mail is the household's, so its
// events stay for no one until a person chooses. The rollup shows the offered event that way, and Accept creates it so.
// Used by: accept.go and rollup.go.
package mail

import (
	"encoding/json"

	"harbour/internal/extract"
)

// readerFor is who an event is for: forIDs when the mail named someone, else the reader for their own account.
func readerFor(forIDs []string, owner, reader string) []string {
	if len(forIDs) > 0 || owner == "" || owner != reader {
		return forIDs
	}
	return []string{reader}
}

// withReader shows an offered event finding as Accept would create it: for the reader when the mail named no one and is in
// their own account. A match (a patch of an existing event) and an acted finding stay as stored.
func withReader(v FindingView, owner, reader string) FindingView {
	if v.Kind != extract.KindEvent || v.State != extract.StateOffered || v.Match != nil || len(v.Event) == 0 {
		return v
	}
	var ev map[string]json.RawMessage
	if json.Unmarshal(v.Event, &ev) != nil {
		return v
	}
	var forIDs []string
	if raw, ok := ev["for"]; ok {
		_ = json.Unmarshal(raw, &forIDs)
	}
	who := readerFor(forIDs, owner, reader)
	if len(who) == len(forIDs) {
		return v
	}
	raw, err := json.Marshal(who)
	if err != nil {
		return v
	}
	ev["for"] = raw
	if out, err := json.Marshal(ev); err == nil {
		v.Event = out
	}
	return v
}

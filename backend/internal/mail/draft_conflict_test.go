// @file draft_conflict_test.go
// @description Two adults on one Home mailbox draft (compose.md, "Two people on one draft"): each version names who
// made it (`savedBy`), a stale save is refused with the current draft and changes nothing, and the account's realtime
// message carries the draft's new version, or 0 once the draft is gone, so an editor open elsewhere can follow.
package mail

import (
	"context"
	"errors"
	"testing"
)

func TestHomeDraftVersionsNameTheirWriterAndAreAnnounced(t *testing.T) {
	h := newHarness(t, Config{})
	home := h.addAccount("", "home@mail.test", testPassword)
	jelle, mila := h.person(h.jelle), h.person(h.mila)

	d, err := h.svc.CreateDraft(context.Background(), jelle, NewDraftInput{Account: home.Id, Kind: "new"})
	if err != nil {
		t.Fatal(err)
	}
	if d.SavedBy != h.jelle.Id {
		t.Errorf("a new draft's savedBy = %q, want Jelle", d.SavedBy)
	}
	h.svc.FlushRealtime()
	h.mu.Lock()
	h.out = nil
	h.mu.Unlock()

	// Mila saves first; Jelle's save from the version both opened is stale and changes nothing.
	theirs, err := h.svc.SaveDraft(mila, d.ID, DraftInput{Account: home.Id, Subject: "Mila's subject", Body: DraftBody{Text: "Mila's words"}, Version: d.Version})
	if err != nil {
		t.Fatal(err)
	}
	if theirs.SavedBy != h.mila.Id || theirs.Writer != h.jelle.Id {
		t.Errorf("after Mila's save savedBy = %q writer = %q", theirs.SavedBy, theirs.Writer)
	}
	_, err = h.svc.SaveDraft(jelle, d.ID, DraftInput{Account: home.Id, Subject: "Jelle's subject", Body: DraftBody{Text: "Jelle's words"}, Version: d.Version})
	var stale *StaleError
	if !errors.As(err, &stale) {
		t.Fatalf("a save from an old version = %v, want a StaleError", err)
	}
	if stale.Draft.Version != theirs.Version || stale.Draft.Subject != "Mila's subject" || stale.Draft.SavedBy != h.mila.Id {
		t.Errorf("the stale answer = version %d subject %q savedBy %q", stale.Draft.Version, stale.Draft.Subject, stale.Draft.SavedBy)
	}
	now, _ := h.svc.GetDraft(jelle, d.ID)
	if now.Body.Text != "Mila's words" {
		t.Errorf("the stale save changed the draft: %q", now.Body.Text)
	}

	h.svc.FlushRealtime()
	if v := h.draftVersion(t, "mail/"+home.Id, d.ID); v != theirs.Version {
		t.Errorf("the realtime message says version %d, want %d", v, theirs.Version)
	}

	// Gone (discarded or sent): the message says 0.
	if err := h.svc.DeleteDraft(mila, d.ID); err != nil {
		t.Fatal(err)
	}
	h.svc.FlushRealtime()
	if v := h.draftVersion(t, "mail/"+home.Id, d.ID); v != 0 {
		t.Errorf("a discarded draft is announced as version %d, want 0", v)
	}
}

// draftVersion is the version the last message on the topic gives the draft (-1 when it names none).
func (h *harness) draftVersion(t *testing.T, topic, id string) int {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.out) - 1; i >= 0; i-- {
		if h.out[i].topic != topic {
			continue
		}
		msg, ok := h.out[i].data.(map[string]any)
		if !ok || msg["drafts"] != true {
			continue
		}
		versions, ok := msg["draftVersions"].(map[string]int)
		if !ok {
			continue
		}
		if v, ok := versions[id]; ok {
			return v
		}
	}
	return -1
}

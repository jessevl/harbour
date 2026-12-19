// @file draft_remind_test.go
// @description The "Remind me if no reply" of a draft is kept with it: it survives a later save, comes back with the draft, does not make a new version, and can be cleared.
// Used by: go test.
package mail

import "testing"

func TestDraftKeepsItsReminder(t *testing.T) {
	h := newHarness(t, Config{})
	p := h.person(h.jelle)
	d := h.draftWith("Remind", "text", wil)
	if err := h.svc.SetDraftRemind(p, d.ID, &DraftRemind{Kind: "in", ID: "3d", Label: "3 days"}); err != nil {
		t.Fatal(err)
	}
	got, err := h.svc.GetDraft(p, d.ID)
	if err != nil || got.Remind == nil || got.Remind.ID != "3d" {
		t.Fatalf("reminder = %+v, %v", got.Remind, err)
	}
	if got.Version != d.Version {
		t.Errorf("version moved from %d to %d", d.Version, got.Version)
	}
	saved, err := h.svc.SaveDraft(p, d.ID, DraftInput{To: d.To, Subject: "Remind", Body: DraftBody{Text: "more"}, Version: got.Version})
	if err != nil || saved.Remind == nil {
		t.Fatalf("a later save lost the reminder: %+v, %v", saved.Remind, err)
	}
	if err := h.svc.SetDraftRemind(p, d.ID, &DraftRemind{Kind: "at"}); err == nil {
		t.Error("a picked reminder without a time was accepted")
	}
	if err := h.svc.SetDraftRemind(p, d.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ = h.svc.GetDraft(p, d.ID); got.Remind != nil {
		t.Error("the reminder was not cleared")
	}
}

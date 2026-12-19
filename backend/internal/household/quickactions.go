// @file quickactions.go
// @description A person's quick actions on a mail row (`users.quickActions`, migration 051): up to four in the desktop row's hover tray, in order, and one for each swipe on a phone (null leaves that way still). Each person changes only their own through PATCH /api/household/people/{id}, and only they see it, in their own entry of the household (docs/api/household.md). Unset, the entry carries none and the app shows its defaults (frontend lib/quickActions.ts, the one place they live).
// Used by: people.go (the patch), household.go (the person's view).
package household

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// QuickActionIDs are the actions a row can carry: what a thread's menu already does. The app's catalogue
// (frontend lib/quickActions.ts) has the same ids.
var QuickActionIDs = []string{"archive", "read", "snooze", "delete", "star", "move", "remind", "spam"}

// HoverSlots is how many actions the desktop row's tray holds (its … menu comes after them).
const HoverSlots = 4

// QuickActions is the shape stored on the person and sent to them.
type QuickActions struct {
	Hover      []string `json:"hover"`
	SwipeRight *string  `json:"swipeRight"`
	SwipeLeft  *string  `json:"swipeLeft"`
}

// parseQuickActions reads a PATCH value: JSON null clears the choice (back to the defaults, nil without an error);
// anything else must be a whole, valid choice.
func parseQuickActions(raw json.RawMessage) (*QuickActions, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	var q QuickActions
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		return nil, fieldError("quickActions", "Quick actions are hover, swipeRight and swipeLeft.")
	}
	if err := q.validate(); err != nil {
		return nil, err
	}
	return &q, nil
}

func (q *QuickActions) validate() error {
	if q.Hover == nil {
		q.Hover = []string{}
	}
	if len(q.Hover) > HoverSlots {
		return fieldError("quickActions", fmt.Sprintf("At most %d actions show on hover.", HoverSlots))
	}
	seen := map[string]bool{}
	for _, id := range q.Hover {
		if !contains(QuickActionIDs, id) {
			return fieldError("quickActions", "Unknown quick action: "+id+".")
		}
		if seen[id] {
			return fieldError("quickActions", "An action shows on hover once.")
		}
		seen[id] = true
	}
	for _, swipe := range []*string{q.SwipeRight, q.SwipeLeft} {
		if swipe != nil && !contains(QuickActionIDs, *swipe) {
			return fieldError("quickActions", "Unknown quick action: "+*swipe+".")
		}
	}
	return nil
}

// storedQuickActions reads the person's choice, or nil when they have none (or the stored value no longer reads,
// which shows the defaults rather than failing the household).
func storedQuickActions(raw string) *QuickActions {
	if raw == "" || raw == "null" {
		return nil
	}
	var q QuickActions
	if err := json.Unmarshal([]byte(raw), &q); err != nil || q.validate() != nil {
		return nil
	}
	return &q
}

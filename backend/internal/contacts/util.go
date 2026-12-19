// @file util.go
// @description Small helpers of the contacts package: JSON encoding of values for vcard.Apply and civil dates.
// Used by: cards.go, duplicates.go.
package contacts

import (
	"encoding/json"
	"time"

	"harbour/internal/recur"
)

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func dateOf(t time.Time) recur.Date {
	return recur.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

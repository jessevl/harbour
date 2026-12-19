// @file weekstart.go
// @description The household's first day of the week (docs/api/family.md, "Family space settings"): Monday unless the family settings say Sunday. It is the key `weekStart` of the household's `settings` JSON, set by any adult in Settings › Week and holidays and sent to everyone with the household, so every screen draws the same weeks. ISO week numbers stay ISO whatever it is, and CalDAV never sees it.
// Used by: household.go (the household's view), internal/family (the settings) and internal/care (the care week).
package household

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// WeekStartKey is the key of the household's settings JSON that holds the first day of the week.
const WeekStartKey = "weekStart"

var weekStarts = map[string]time.Weekday{"monday": time.Monday, "sunday": time.Sunday}

// ParseWeekStart reads a first day of the week as the API names it ("monday" or "sunday").
func ParseWeekStart(name string) (time.Weekday, bool) {
	d, ok := weekStarts[name]
	return d, ok
}

// WeekStartName is the API's name of a first day of the week: "sunday" for Sunday, else "monday".
func WeekStartName(d time.Weekday) string {
	if d == time.Sunday {
		return "sunday"
	}
	return "monday"
}

// WeekStart is the household's first day of the week: time.Monday unless its settings name another (an unreadable or
// unknown value is Monday, as is a nil household).
func WeekStart(h *core.Record) time.Weekday {
	if h == nil {
		return time.Monday
	}
	var raw map[string]any
	if txt := h.GetString("settings"); txt != "" {
		_ = json.Unmarshal([]byte(txt), &raw) // unreadable settings mean the default
	}
	name, _ := raw[WeekStartKey].(string)
	if d, ok := weekStarts[name]; ok {
		return d
	}
	return time.Monday
}

// Announce tells open screens that the household changed (the realtime `household` topic, with each viewer's view),
// for a change saved outside this package such as the first day of the week. It never fails.
func Announce(app core.App) { publish(app) }

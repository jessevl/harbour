// @file obj.go
// @description Small accessors for decoded Google JSON (strings, objects, lists, numbers), a JSON text writer that does not escape HTML, and the time of a Google start, end or originalStartTime.
// Used by: every mapping file of this package.
package google

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"harbour/internal/recur"
)

// obj is a decoded Google JSON object. The mapping works on the untyped form so a field Harbour does not know passes through untouched.
type obj = map[string]any

func str(v any) string { s, _ := v.(string); return s }

func sub(o obj, k string) obj { m, _ := o[k].(map[string]any); return m }

func asList(v any) []any { l, _ := v.([]any); return l }

func intOf(v any) int { f, _ := v.(float64); return int(f) }

// jsonText encodes a value as JSON without the HTML escaping encoding/json adds, so an X-HARBOUR-GOOGLE line stays readable.
func jsonText(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "null"
	}
	return strings.TrimSpace(b.String())
}

// gtime is a Google start, end or originalStartTime: its instant, the zone it is written in and whether it is a date.
func gtime(o obj) (t time.Time, loc *time.Location, allDay, ok bool) {
	if d := str(o["date"]); d != "" {
		t, err := time.ParseInLocation("2006-01-02", d, time.UTC)
		return t, time.UTC, true, err == nil
	}
	loc = time.UTC
	if tz := str(o["timeZone"]); tz != "" && tz != "UTC" {
		loc = recur.Zone(tz, nil, time.UTC)
	}
	t, err := time.Parse(time.RFC3339, str(o["dateTime"]))
	if err != nil { // a time without an offset is local to its zone (what Harbour writes)
		t, err = time.ParseInLocation("2006-01-02T15:04:05", str(o["dateTime"]), loc)
		if err != nil {
			return time.Time{}, time.UTC, false, false
		}
	}
	return t.In(loc), loc, false, true
}

// @file obj.go
// @description Small accessors for decoded Graph JSON: strings, numbers, nested objects and lists of an untyped object, and the time of a dateTimeTimeZone.
// Used by: every mapping file of this package.
package msgraph

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"harbour/internal/recur"
)

// obj is a decoded Graph JSON object. The mapping works on the untyped form so a field Harbour does not know passes through untouched.
type obj = map[string]any

func str(v any) string { s, _ := v.(string); return s }

func sub(o obj, k string) obj { m, _ := o[k].(map[string]any); return m }

func asList(v any) []any { l, _ := v.([]any); return l }

func isTrue(o obj, k string) bool { b, _ := o[k].(bool); return b }

// graphTime reads a dateTimeTimeZone. The provider asks for UTC, but a server that ignores the preference is read in its own zone.
func graphTime(o obj) (time.Time, bool) {
	s := strings.TrimSuffix(str(o["dateTime"]), "Z")
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	loc := time.UTC
	if tz := str(o["timeZone"]); tz != "" && tz != "UTC" {
		loc = recur.Zone(tz, nil, time.UTC)
	}
	t, err := time.ParseInLocation("2006-01-02T15:04:05", s, loc)
	return t.UTC(), err == nil
}

func anyList(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// jsonText encodes a value as JSON without the HTML escaping encoding/json adds, so the text of an X-HARBOUR-GRAPH line stays readable.
func jsonText(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "null"
	}
	return strings.TrimSpace(b.String())
}

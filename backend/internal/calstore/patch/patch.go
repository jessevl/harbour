// @file patch.go
// @description The shared pieces of a per-property JSON change: the from/to pair, decoding a value, and comparing a stored value with a JSON one.
// Used by: calstore/ical and calstore/vcard.
package patch

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// Change is one field of a PATCH: the value the writer started from and the value it wants.
type Change struct{ From, To json.RawMessage }

// UnmarshalJSON reads {"from": ..., "to": ...}.
func (c *Change) UnmarshalJSON(b []byte) error {
	var raw struct {
		From json.RawMessage `json:"from"`
		To   json.RawMessage `json:"to"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	c.From, c.To = raw.From, raw.To
	return nil
}

// MarshalJSON writes {"from": ..., "to": ...}.
func (c Change) MarshalJSON() ([]byte, error) {
	from, to := c.From, c.To
	if from == nil {
		from = json.RawMessage("null")
	}
	if to == nil {
		to = json.RawMessage("null")
	}
	return json.Marshal(struct {
		From json.RawMessage `json:"from"`
		To   json.RawMessage `json:"to"`
	}{from, to})
}

// Decode reads raw JSON into v; an empty message is null.
func Decode(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		raw = json.RawMessage("null")
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("bad value %s: %v", string(raw), err)
	}
	return nil
}

// Same compares a Go value (as the model holds it) with raw JSON, treating absent, null, "", false and [] as one.
func Same(current any, raw json.RawMessage) bool {
	a, _ := json.Marshal(current)
	var x, y any
	_ = json.Unmarshal(a, &x)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &y); err != nil {
			return false
		}
	}
	return reflect.DeepEqual(normalise(x), normalise(y))
}

func normalise(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if n := normalise(e); n != nil {
				out[k] = n
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []any:
		out := make([]any, 0, len(x))
		for _, e := range x {
			out = append(out, normalise(e))
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case string:
		if x == "" {
			return nil
		}
	case bool:
		if !x {
			return nil
		}
	}
	return v
}

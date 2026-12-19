// @file occurs.go
// @description Tells whether given instants are occurrences of a master's own rule and RDATEs (EXDATEs and overrides ignored).
// Used by: internal/calstore/ical (a rule change for all events drops overrides that no longer fall on it).
package recur

import (
	"errors"
	"time"

	"harbour/internal/contentline"
)

// Occurs reports for each of at whether it is an occurrence of master's DTSTART, RRULE or RDATE. EXDATE lines and
// overrides do not count: an exception is judged by the rule alone. Instants are matched the way overrides and
// exceptions are (the second for timed events, the day in display for all-day ones).
func Occurs(root, master *contentline.Component, display *time.Location, at []time.Time) ([]bool, error) {
	if master == nil || master.Get("DTSTART") == nil {
		return nil, errors.New("recur: no master")
	}
	if display == nil {
		display = time.UTC
	}
	m, err := parseMaster(root, master, display)
	if err != nil {
		return nil, err
	}
	var last time.Time
	for _, t := range at {
		if t.After(last) {
			last = t
		}
	}
	keys := map[int64]struct{}{}
	m.each(last.Add(48*time.Hour), func(s time.Time) bool {
		keys[m.key(s)] = struct{}{}
		return true
	})
	for _, rd := range m.rdates {
		keys[m.key(rd.t)] = struct{}{}
	}
	out := make([]bool, len(at))
	for i, t := range at {
		_, out[i] = keys[m.key(t)]
	}
	return out, nil
}

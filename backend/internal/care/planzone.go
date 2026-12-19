// @file planzone.go
// @description RezonePlanEvents: after the household's zone changed, moves the plan's drop-off and pick-up events to the new zone at the same wall-clock times, then writes the plan again.
// Used by: internal/zonechange (the household-zone job).
//
// The plan's times are wall-clock times in the household's zone (a pick-up at 18:00), and its events carry that zone
// as TZID. Other events keep their TZID whatever the household does (a time with a zone is a real time); these are
// the plan's own, so they follow it: every DTSTART, DTEND, RECURRENCE-ID, EXDATE and RDATE written in another zone is
// given the household's, with the same wall-clock value, and an RRULE's UNTIL (UTC) is moved to the same wall-clock
// moment in the new zone. One-off changes people made stay on their day and time. The sync that follows then finds
// every series, override and deleted day where it left them. Writes go through calstore, so the ETag and the modseq move.
package care

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/household"
)

// zonedLines are the properties whose values the plan writes with a TZID.
var zonedLines = map[string]bool{"DTSTART": true, "DTEND": true, "RECURRENCE-ID": true, "EXDATE": true, "RDATE": true}

// RezonePlanEvents rewrites the plan's events written in another zone than the household's, then runs the plan's
// sync. It returns how many events it rewrote.
func (s *Service) RezonePlanEvents(ctx context.Context) (int, error) {
	if s.store == nil {
		return 0, nil
	}
	n, err := s.rezonePlan(ctx)
	if err != nil {
		return n, err
	}
	return n, s.SyncPlanEvents(ctx)
}

func (s *Service) rezonePlan(ctx context.Context) (int, error) {
	s.planMu.Lock()
	defer s.planMu.Unlock()
	fam, err := s.store.CollectionBySlug(ctx, "", "calendar", "family")
	if errors.Is(err, calstore.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	h, err := household.Get(s.app)
	if err != nil {
		return 0, fmt.Errorf("read household: %w", err)
	}
	zone := s.zone(h)
	objs, err := s.store.List(ctx, fam.ID, true)
	if err != nil {
		return 0, fmt.Errorf("list the family calendar: %w", err)
	}
	n := 0
	for _, o := range objs {
		if o.Deleted || !strings.HasPrefix(o.UID, planUIDPrefix) {
			continue
		}
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue
		}
		if !rezone(root, zone) {
			continue
		}
		if _, err := s.store.Put(ctx, fam.ID, o.Href, root.Bytes(), calstore.PutOptions{Via: "api"}); err != nil {
			return n, fmt.Errorf("move plan event %s to %s: %w", o.Href, zone, err)
		}
		n++
	}
	return n, nil
}

// rezone gives every zoned line of the events in root the zone, keeping the wall-clock values. It reports whether it
// changed anything.
func rezone(root *contentline.Component, zone *time.Location) bool {
	changed := false
	for _, c := range root.Children {
		if c.Name != "VEVENT" {
			continue
		}
		var from *time.Location
		if l := c.Get("DTSTART"); l != nil {
			if tz, ok := l.Param("TZID"); ok && tz != zone.String() {
				from, _ = time.LoadLocation(tz)
			}
		}
		for _, l := range c.Lines {
			if zonedLines[l.Name] {
				if tz, ok := l.Param("TZID"); ok && tz != zone.String() {
					l.SetParam("TZID", zone.String())
					changed = true
				}
			}
			if l.Name == "RRULE" && from != nil {
				if v, ok := moveUntil(l.Value, from, zone); ok {
					l.Value = v
					changed = true
				}
			}
		}
	}
	return changed
}

// moveUntil moves a UTC UNTIL of a rule to the same wall-clock moment in the new zone.
func moveUntil(rule string, from, to *time.Location) (string, bool) {
	parts := strings.Split(rule, ";")
	for i, p := range parts {
		k, v, ok := strings.Cut(p, "=")
		if !ok || !strings.EqualFold(k, "UNTIL") || !strings.HasSuffix(v, "Z") {
			continue
		}
		t, err := time.Parse("20060102T150405Z", v)
		if err != nil {
			return "", false
		}
		w := t.In(from)
		moved := time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), 0, to).UTC().Format("20060102T150405Z")
		if moved == v {
			return "", false
		}
		parts[i] = k + "=" + moved
		return strings.Join(parts, ";"), true
	}
	return "", false
}

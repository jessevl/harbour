// @file planguard.go
// @description The rules for changing the care plan's drop-offs and pick-ups through the calendar: only adults
// change them (kids and helpers get 403, and their instances are read-only); a change touches one occurrence (the
// event itself for a one-day event); it stays on its day; its person is one adult (a helper is asked through care,
// POST /api/care/asks, and gets the event when she says yes); it stays on the Family calendar.
// Used by: patch.go (Patch, Delete), instances.go (readOnly).
package calendar

import (
	"encoding/json"
	"time"

	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/props"
	"harbour/internal/recur"
	"harbour/internal/visibility"
)

// planMaster is the master of an object the care plan wrote, or nil for any other object.
func planMaster(data []byte) (*contentline.Component, *contentline.Component) {
	root, err := contentline.Parse(data)
	if err != nil {
		return nil, nil
	}
	for _, ch := range root.Children {
		if ch.Name == "VEVENT" && ch.Get("RECURRENCE-ID") == nil {
			if ch.Get(props.PropCarePlan) == nil {
				return nil, nil
			}
			return root, ch
		}
	}
	return nil, nil
}

// adultOnly is the answer to anyone else changing a drop-off or pick-up.
func adultOnly(v visibility.Viewer) error {
	if v.Role != household.RoleAdult {
		return forbidden("Only adults change drop-offs and pick-ups.")
	}
	return nil
}

// guardPlanPatch checks a change to a plan event; nil for any other event.
func guardPlanPatch(v visibility.Viewer, ov objectView, f facts, in PatchInput, scope string) error {
	root, master := planMaster(ov.Obj.Data)
	if master == nil {
		return nil
	}
	if err := adultOnly(v); err != nil {
		return err
	}
	if in.Collection != "" && in.Collection != ov.Obj.Collection {
		return badFields("A drop-off or pick-up stays on the Family calendar.", map[string]string{"collection": "stays on the Family calendar"})
	}
	recurs := master.Get("RRULE") != nil
	if recurs && scope != scopeOccurrence {
		return badFields("A drop-off or pick-up changes one day at a time.", map[string]string{"scope": "occurrence"})
	}
	day := ""
	if in.RecurrenceID != "" {
		if rid, err := time.Parse(time.RFC3339, in.RecurrenceID); err == nil {
			day = rid.In(f.TZ).Format(time.DateOnly)
		}
	} else if ts, _, _, err := recur.DateTime(master.Get("DTSTART"), root, f.TZ); err == nil && len(ts) > 0 {
		day = ts[0].In(f.TZ).Format(time.DateOnly)
	}
	for _, name := range []string{"start", "end"} {
		c, ok := in.Changes[name]
		if !ok {
			continue
		}
		var dt ical.DateTime
		if json.Unmarshal(c.To, &dt) != nil || dt.DateTime == "" || dayOfDT(dt, f.TZ) != day {
			return badFields("A drop-off or pick-up stays on its day.", map[string]string{name: "stays on " + day})
		}
	}
	for _, name := range []string{"rrule", "rdates", "exdates"} {
		if _, ok := in.Changes[name]; ok {
			return badFields("A drop-off or pick-up repeats as the care plan says.", map[string]string{name: "set by the care plan"})
		}
	}
	if c, ok := in.Changes["for"]; ok {
		var ids []string
		if json.Unmarshal(c.To, &ids) != nil || len(ids) > 1 {
			return badFields("A drop-off or pick-up is done by one person.", map[string]string{"for": "one adult, or nobody"})
		}
		if len(ids) == 1 {
			if p := f.person(ids[0]); p == nil || p.GetString("role") != string(household.RoleAdult) {
				return badFields("Ask a helper from the care day: she gets it when she says yes.", map[string]string{"for": "an adult; ask a helper through care"})
			}
		}
	}
	return nil
}

// guardPlanDelete checks deleting a plan event (or one of its days); nil for any other event.
func guardPlanDelete(v visibility.Viewer, ov objectView, scope string) error {
	_, master := planMaster(ov.Obj.Data)
	if master == nil {
		return nil
	}
	if err := adultOnly(v); err != nil {
		return err
	}
	if master.Get("RRULE") != nil && scope != scopeOccurrence {
		return badFields("A drop-off or pick-up changes one day at a time.", map[string]string{"scope": "occurrence"})
	}
	return nil
}

// dayOfDT is the household day of a wall-clock or UTC date-time ("2026-11-19").
func dayOfDT(dt ical.DateTime, tz *time.Location) string {
	if len(dt.DateTime) > 0 && dt.DateTime[len(dt.DateTime)-1] == 'Z' {
		if t, err := time.Parse("2006-01-02T15:04:05Z", dt.DateTime); err == nil {
			return t.In(tz).Format(time.DateOnly)
		}
		return ""
	}
	if len(dt.DateTime) < 10 {
		return ""
	}
	return dt.DateTime[:10]
}

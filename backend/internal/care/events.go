// @file events.go
// @description CalendarEvents: the BusyEvents of care over the calendar service. Adults' timed events come from the viewer's own range answer, so they arrive already reduced to the viewer's level; care reduces them further to a person, a date, times and a category.
// Used by: internal/server (wiring).
//
// A parent's meetings are counted and timed, never named, below `titles`: the
// BusyEvent has no title at all. Free (transparent) events are not busy, and neither are drop-offs and pick-ups.
package care

import (
	"context"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/care/model"
	"harbour/internal/visibility"
)

// CalendarEvents reads busy events from the calendar service.
type CalendarEvents struct{ Cal *calendar.Service }

// Busy lists the timed events of everyone in [from, to] as the viewer sees them.
func (c CalendarEvents) Busy(ctx context.Context, viewer *core.Record, from, to model.Date) ([]model.BusyEvent, error) {
	res, err := c.Cal.Range(ctx, visibility.ViewerOf(viewer), calendar.RangeQuery{From: string(from), To: string(to.AddDays(1))})
	if err != nil {
		return nil, err
	}
	zone, err := c.Cal.Zone()
	if err != nil {
		return nil, err
	}
	var out []model.BusyEvent
	for _, in := range res.Instances {
		// A drop-off or pick-up is care's own leg, which the sick sheet names on its own, not a meeting.
		if in.AllDay || in.Status == "cancelled" || in.Handoff != "" {
			continue
		}
		start, err1 := time.Parse(time.RFC3339, in.Start)
		end, err2 := time.Parse(time.RFC3339, in.End)
		if err1 != nil || err2 != nil {
			continue
		}
		start, end = start.In(zone), end.In(zone)
		endTime := model.Time(end.Format("15:04"))
		if model.DateOf(end) != model.DateOf(start) {
			endTime = "23:59"
		}
		cat := ""
		if in.Place == "online" || in.Place == "office" || in.Place == "out" {
			cat = in.Place
		}
		for _, lane := range in.Lanes {
			out = append(out, model.BusyEvent{
				Person: lane, Date: model.DateOf(start), Start: model.Time(start.Format("15:04")), End: endTime,
				Busy: !strings.EqualFold(in.Transp, "transparent"), Category: cat,
			})
		}
	}
	return out, nil
}

// BusyVersion is the calendar's range version for the window Busy reads, at the viewer's level (BusyVersioner).
func (c CalendarEvents) BusyVersion(ctx context.Context, viewer *core.Record, from, to model.Date) (string, error) {
	return c.Cal.RangeVersion(ctx, visibility.ViewerOf(viewer), calendar.RangeQuery{From: string(from), To: string(to.AddDays(1))})
}

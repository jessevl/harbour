// @file home.go
// @description GET /api/home: the family home page, Today read for the family-page viewer under the person at the screen, with each person's next item (docs/api/sharing.md).
// Used by: routes.go.
//
// The family page is shown on a laptop at home where someone is signed in, so it reads as the `family-page` viewer
// capped by that person (visibility.FamilyPage): never more than the person sees in their own app. Everything else is
// Today's: the lanes, the timeline, the dinner and, for adults, the question. The headline is left out.
//
// Care (the CareToday seam) adds the care block as a person's next item ("School till 15:00") and `with`, the person who
// takes them, from care's day as the family-page viewer sees it.
package family

import (
	"context"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

// Next is what a person does next, for the lane of the family page.
type Next struct {
	Start   *string `json:"start"` // RFC 3339; null for an all-day item
	Summary string  `json:"summary"`
	AllDay  bool    `json:"allDay"`
	Until   string  `json:"until,omitempty"` // HH:MM when a block ends (care)
	With    *string `json:"with"`            // the person who takes them (care)
}

// HomePerson is one lane of the family page.
type HomePerson struct {
	User  string      `json:"user"`
	Where Whereabouts `json:"where"`
	Next  *Next       `json:"next"`
}

// Home is the answer of GET /api/home.
type Home struct {
	Date     string                  `json:"date"`
	TZ       string                  `json:"tz"`
	Version  string                  `json:"version"`
	People   []HomePerson            `json:"people"`
	Timeline []calendar.InstanceJSON `json:"timeline"`
	Dinner   *calendar.MealJSON      `json:"dinner"`
	Question *Question               `json:"question"`
}

// buildHome builds the page; ver is its version from HomeVersion, empty to hash the answer instead. The version is read
// before the build, so a write in between leaves the ETag older than the body, which costs a 200, never a stale 304.
func (s *Service) buildHome(ctx context.Context, p *household.Person, date, ver string) (*Home, error) {
	t, err := s.todayAs(ctx, p, visibility.FamilyPage(visibility.ViewerOf(p.Record())), date)
	if err != nil {
		return nil, err
	}
	out := &Home{Date: t.Date, TZ: t.TZ, People: make([]HomePerson, 0, len(t.People)), Timeline: []calendar.InstanceJSON{}, Dinner: t.Dinner, Question: t.Question}
	// Drop-offs and pick-ups stay off the family page: its care reads as `with`, and care's places are not shown there.
	for _, in := range t.Timeline {
		if in.Handoff == "" {
			out.Timeline = append(out.Timeline, in)
		}
	}
	for _, pt := range t.People {
		out.People = append(out.People, HomePerson{User: pt.User, Where: pt.Where, Next: nextOf(t.live, t.care, pt.User, t.at)})
	}
	if out.Version = ver; ver == "" {
		if out.Version, err = versionOf(out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// nextOf is the person's next timed item that has not ended at the moment at (with the person who takes them, from care's
// legs), else their care block until it ends, else their all-day place; nil when there is none. Drop-off and pick-up
// events are left out: the leg near an item already says who takes the child.
func nextOf(live []calendar.InstanceJSON, care *CareDay, person string, at time.Time) *Next {
	var best *calendar.InstanceJSON
	var bestStart, bestEnd time.Time
	var place *calendar.InstanceJSON
	for i := range live {
		in := &live[i]
		if in.Status == "cancelled" || in.Handoff != "" || !contains(in.Lanes, person) {
			continue
		}
		start, err1 := time.Parse(time.RFC3339, in.Start)
		end, err2 := time.Parse(time.RFC3339, in.End)
		if err1 != nil || err2 != nil {
			continue
		}
		if in.AllDay {
			if place == nil && hasPlace(*in) {
				place = in
			}
			continue
		}
		if end.After(at) && (best == nil || start.Before(bestStart)) {
			best, bestStart, bestEnd = in, start, end
		}
	}
	switch {
	case best != nil:
		start := best.Start
		return &Next{Start: &start, Summary: best.Summary, With: legBy(care, person, bestStart.Add(-90*time.Minute), bestEnd, "")}
	case careNext(care, person, at) != nil:
		return careNext(care, person, at)
	case place != nil:
		return &Next{Summary: place.Summary, AllDay: true}
	}
	return nil
}

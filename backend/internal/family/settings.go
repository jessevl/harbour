// @file settings.go
// @description GET and PATCH /api/family/settings: the term calendar (a calendar or a built-in school holidays list), the dinner time, the first day of the week and the country of the public holidays, set by any adult; the household's name and zone stay with admins.
// Used by: routes.go.
//
// The term calendar, the first day of the week and the country are keys of the household's `settings` JSON, which is
// read once and merged so other keys (phoneRegion, care) stay; the dinner time is a household column. A country not
// chosen follows the zone (holidays.CountryFor); choosing none stores "none". Saving the household row queues the
// term-exdates job through calendar's household hook, so phones get the closed days as EXDATE lines. The settings are
// read by calendar, care and the household's view, never copied here. A new first day of the week is announced on the
// `household` topic too, since every member's screens draw weeks with it (adults alone hear `family/settings`).
package family

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/holidays"
	"harbour/internal/household"
	"harbour/internal/realtime"
)

// TopicSettings announces that the family-space settings changed; adults receive it.
const TopicSettings = "family/settings"

var dinnerTimeRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// CalendarChoice is a calendar that may be the term calendar. Builtin is set for the shipped school holidays, which
// cover the days up to Until.
type CalendarChoice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Builtin bool   `json:"builtin"`
	Until   string `json:"until,omitempty"`
}

// Settings is the answer of GET and PATCH /api/family/settings.
type Settings struct {
	TermCalendar string           `json:"termCalendar"`
	DinnerTime   string           `json:"dinnerTime"`
	WeekStart    string           `json:"weekStart"`
	Calendars    []CalendarChoice `json:"calendars"`
	// Country is the country of the public holidays ("" for none); Countries are the ones Harbour has rules for.
	Country   string             `json:"country"`
	Countries []holidays.Country `json:"countries"`
	Version   string             `json:"version"`
}

// SettingsChange is the body of PATCH /api/family/settings; a nil field is left alone, "" clears the term calendar
// and "" as the country means no public holidays.
type SettingsChange struct {
	TermCalendar *string `json:"termCalendar"`
	DinnerTime   *string `json:"dinnerTime"`
	Country      *string `json:"country"`
	WeekStart    *string `json:"weekStart"`
}

// usable says whether the person may pick the collection as the term calendar: a VEVENT calendar of the family space,
// or one of their own local calendars. Computed calendars (Dinners, Birthdays) never are.
func usable(c *calstore.Collection, person string) bool {
	if c.Kind != "calendar" || c.Component != "VEVENT" || c.Computed != "" {
		return false
	}
	return c.Owner == "" || (c.Owner == person && c.Source == "local")
}

// dinnerTime is the household's dinner time, "18:00" when none is set.
func (s *Service) dinnerTime() string {
	if h, err := household.Get(s.app); err == nil {
		if t := h.GetString("dinnerTime"); t != "" {
			return t
		}
	}
	return defaultDinnerTime
}

const defaultDinnerTime = "18:00"

// Settings reads the settings for an adult.
func (s *Service) Settings(ctx context.Context, p *household.Person) (*Settings, error) {
	h, err := household.Get(s.app)
	if err != nil {
		return nil, err
	}
	out := &Settings{DinnerTime: h.GetString("dinnerTime"), WeekStart: household.WeekStartName(household.WeekStart(h)), Calendars: []CalendarChoice{}}
	if out.DinnerTime == "" {
		out.DinnerTime = defaultDinnerTime
	}
	var raw map[string]any
	if txt := h.GetString("settings"); txt != "" {
		_ = json.Unmarshal([]byte(txt), &raw) // unreadable settings mean no term calendar, as in calendar
	}
	out.TermCalendar, _ = raw["termCalendar"].(string)
	country, _ := raw["country"].(string)
	out.Country = holidays.CountryFor(country, h.GetString("timeZone"))
	out.Countries = holidays.Countries()
	all, err := s.store.Collections(ctx, calstore.CollectionFilter{Kind: "calendar"})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Order < all[j].Order })
	for i := range all {
		if usable(&all[i], p.ID) {
			out.Calendars = append(out.Calendars, CalendarChoice{ID: all[i].ID, Name: all[i].Name})
		}
	}
	for _, c := range holidays.SchoolCalendars() {
		out.Calendars = append(out.Calendars, CalendarChoice{ID: c.ID, Name: c.Name, Builtin: true, Until: c.Until})
	}
	if out.Version, err = versionOf(out); err != nil {
		return nil, err
	}
	return out, nil
}

// Change applies a PATCH and returns the settings as they are afterwards.
func (s *Service) Change(ctx context.Context, p *household.Person, in SettingsChange) (*Settings, error) {
	h, err := household.Get(s.app)
	if err != nil {
		return nil, err
	}
	changed := false
	if in.DinnerTime != nil {
		if !dinnerTimeRe.MatchString(*in.DinnerTime) {
			return nil, &fieldError{"dinnerTime", "must be a time, HH:MM"}
		}
		if h.GetString("dinnerTime") != *in.DinnerTime {
			h.Set("dinnerTime", *in.DinnerTime)
			changed = true
		}
	}
	settings := map[string]any{}
	if txt := h.GetString("settings"); txt != "" {
		_ = json.Unmarshal([]byte(txt), &settings)
	}
	if settings == nil {
		settings = map[string]any{}
	}
	settingsChanged, weekChanged := false, false
	if in.TermCalendar != nil {
		id := *in.TermCalendar
		if _, builtin := holidays.School(id); id != "" && !builtin { // a built-in list needs no collection
			c, err := s.store.Collection(ctx, id)
			if errors.Is(err, calstore.ErrNotFound) || (err == nil && !usable(c, p.ID)) {
				return nil, &fieldError{"termCalendar", "choose a calendar of the family space or one of your own"}
			}
			if err != nil {
				return nil, err
			}
		}
		if cur, _ := settings["termCalendar"].(string); cur != id {
			if id == "" {
				delete(settings, "termCalendar")
			} else {
				settings["termCalendar"] = id
			}
			settingsChanged = true
		}
	}
	if in.Country != nil {
		code := *in.Country
		if code == "" {
			code = holidays.None
		} else if !holidays.Known(code) {
			return nil, &fieldError{"country", "choose one of the countries listed, or none"}
		}
		if cur, _ := settings["country"].(string); cur != code {
			settings["country"] = code
			settingsChanged = true
		}
	}
	if in.WeekStart != nil {
		d, ok := household.ParseWeekStart(*in.WeekStart)
		if !ok {
			return nil, &fieldError{"weekStart", "must be monday or sunday"}
		}
		if household.WeekStart(h) != d {
			settings[household.WeekStartKey] = household.WeekStartName(d)
			settingsChanged, weekChanged = true, true
		}
	}
	if settingsChanged {
		h.Set("settings", settings)
		changed = true
	}
	if changed {
		if err := s.app.Save(h); err != nil {
			return nil, err
		}
	}
	out, err := s.Settings(ctx, p)
	if err != nil {
		return nil, err
	}
	if weekChanged {
		household.Announce(s.app)
	}
	if changed {
		realtime.Publish(s.app, TopicSettings, func(viewer *core.Record) (any, bool) {
			return map[string]string{"version": out.Version}, viewer.GetString("role") == string(household.RoleAdult)
		})
	}
	return out, nil
}

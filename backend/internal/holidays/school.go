// @file school.go
// @description The built-in term calendars: the Dutch school holidays per region (noord, midden, zuid), shipped in school-nl.json and never fetched at runtime. A household picks one as its term calendar, or a place for its closed days, by an id such as `builtin:school-nl-midden` where a collection id would go.
// Used by: internal/calendar (term time), internal/care (closed days), internal/family (the term calendar picker).
//
// school-nl.json is written by scripts/gen-school-holidays.mjs from the government's open data; its header names
// the source and the day it was fetched. Ids start with `builtin:`, which no collection id (15 letters and digits) can.
package holidays

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

//go:embed school-nl.json
var schoolNL []byte

// Prefix starts every built-in calendar id.
const Prefix = "builtin:"

// Period is one school holiday: its name as published and its first and last day off, YYYY-MM-DD (both included).
type Period struct {
	SchoolYear string `json:"schoolYear"`
	Name       string `json:"name"`
	From       string `json:"from"`
	To         string `json:"to"`
	// Compulsory is false for dates the ministry only advises (autumn, spring, the extra May week).
	Compulsory bool `json:"compulsory"`
}

// SchoolCalendar is a built-in term calendar.
type SchoolCalendar struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Country string `json:"country"`
	Region  string `json:"region"`
	// Until is the last day the shipped data covers.
	Until   string `json:"until"`
	periods []Period
}

type schoolFile struct {
	Source  string              `json:"source"`
	Fetched string              `json:"fetched"`
	Regions map[string][]Period `json:"regions"`
}

var school = mustSchool()

// schoolVersion is the shipped data's fetch date; it changes whenever the data does.
var schoolVersion string

// SchoolVersion changes whenever the shipped data does.
func SchoolVersion() string { return schoolVersion }

func mustSchool() map[string]*SchoolCalendar {
	var f schoolFile
	if err := json.Unmarshal(schoolNL, &f); err != nil {
		panic(fmt.Sprintf("holidays: school-nl.json: %v", err)) // the embedded file is checked by the tests
	}
	schoolVersion = "nl:" + f.Fetched
	out := map[string]*SchoolCalendar{}
	for region, ps := range f.Regions {
		sort.Slice(ps, func(i, j int) bool { return ps[i].From < ps[j].From })
		c := &SchoolCalendar{ID: Prefix + "school-nl-" + region, Name: "School holidays · Netherlands, region " + region, Country: "NL", Region: region, periods: ps}
		for _, p := range ps {
			if p.To > c.Until {
				c.Until = p.To
			}
		}
		out[c.ID] = c
	}
	return out
}

// IsBuiltin says whether an id names a built-in calendar (known or not).
func IsBuiltin(id string) bool { return strings.HasPrefix(id, Prefix) }

// SchoolCalendars lists the built-in term calendars, by name.
func SchoolCalendars() []SchoolCalendar {
	out := make([]SchoolCalendar, 0, len(school))
	for _, c := range school {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return regionOrder(out[i].Region) < regionOrder(out[j].Region) })
	return out
}

func regionOrder(r string) int {
	switch r {
	case "noord":
		return 0
	case "midden":
		return 1
	}
	return 2
}

// School returns a built-in term calendar by id.
func School(id string) (SchoolCalendar, bool) {
	c, ok := school[id]
	if !ok {
		return SchoolCalendar{}, false
	}
	return *c, true
}

// Periods lists the calendar's holidays in date order.
func (c SchoolCalendar) Periods() []Period { return append([]Period(nil), c.periods...) }

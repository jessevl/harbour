// @file views.go
// @description What the care engine computes for the week: blocks, handoffs, the helpers row, the day with its panel, and gaps.
// JSON tags follow docs/api/care.md and shared/care-vectors.json; handlers encode these structs as they are.
// Used by: care/engine, care (handlers, projection), visibility (RedactCare).
package model

// Block is one child at one kind of care for a stretch of one day.
type Block struct {
	Key      string   `json:"key"`
	Child    string   `json:"child"`
	Kind     string   `json:"kind"`
	Place    string   `json:"place,omitempty"`
	People   []string `json:"people"`
	From     Time     `json:"from"`
	To       Time     `json:"to"`
	Halves   []string `json:"halves"`
	Label    string   `json:"label"`
	Where    string   `json:"where"`
	Event    Opt      `json:"event"`
	Rule     Opt      `json:"rule"`
	Override Opt      `json:"override"`
	Reason   Opt      `json:"reason"`
	State    Opt      `json:"state"`
}

// Handoff states in the week.
const (
	HandoffOpen  = "open"
	HandoffAsked = "asked"
	HandoffSet   = "set"
	HandoffDone  = "done"
)

// Handoff is one or more legs at the same time, of the same kind and by the same person.
type Handoff struct {
	Legs     []string `json:"legs"`
	Time     Time     `json:"time"`
	Kind     string   `json:"kind"`
	By       Who      `json:"by"`
	Children []string `json:"children"`
	At       []string `json:"at"`
	Where    string   `json:"where"`
	Event    Opt      `json:"event"`
	State    string   `json:"state"`
	DoneAt   Opt      `json:"doneAt"`
	DoneBy   Opt      `json:"doneBy"`
}

// HelperEntry is what one kind of helper care asks of a group of helpers on a day: its earliest start and its children.
type HelperEntry struct {
	Kind     string   `json:"kind"`
	From     Time     `json:"from"`
	Children []string `json:"children"`
}

// Helper states of a day.
const (
	HelpersFree = "free"
	HelpersAway = "away"
	HelpersBusy = "busy"
)

// HelperRow is the helpers row of the week for one group of helpers on one day.
type HelperRow struct {
	Helpers []string      `json:"helpers"`
	State   string        `json:"state"`
	Entries []HelperEntry `json:"entries"`
}

// Day is one date of the week.
type Day struct {
	Date     Date        `json:"date"`
	Blocks   []Block     `json:"blocks"`
	Handoffs []Handoff   `json:"handoffs"`
	Helpers  []HelperRow `json:"helpers"`
}

// OpenHandoff is a handoff nobody has yet.
type OpenHandoff struct {
	Date Date `json:"date"`
	Time Time `json:"time"`
}

// Status is the week's status line.
type Status struct {
	Children     int           `json:"children"`
	CareDays     int           `json:"careDays"`
	OpenHandoffs []OpenHandoff `json:"openHandoffs"`
}

// WeekChild is a child who needs care, for the rows of the grid.
type WeekChild struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group,omitempty"`
}

// Week is seven days from the household's first day of the week (Monday or Sunday); Days holds the care weekdays only. Version is filled by the handler (a hash of the inputs).
// Away lists, for every day of the seven, the adults who are away that day (helpers are in each day's helpers row).
type Week struct {
	From     Date        `json:"from"`
	To       Date        `json:"to"`
	Version  string      `json:"version,omitempty"`
	Children []WeekChild `json:"children"`
	Days     []Day       `json:"days"`
	Away     []AwayDay   `json:"away"`
	Status   Status      `json:"status"`
}

// AwayDay is a date with the adults away on it, in household order.
type AwayDay struct {
	Date   Date     `json:"date"`
	People []string `json:"people"`
}

// PanelEntry is what the side panel of a block shows.
type PanelEntry struct {
	Drop   *HandoffRef `json:"drop"`
	Pick   *HandoffRef `json:"pick"`
	Group  string      `json:"group,omitempty"`
	Leader string      `json:"leader,omitempty"`
}

// DayView is one day with the panel of each block (GET /api/care/day).
type DayView struct {
	Date     Date                  `json:"date"`
	Blocks   []Block               `json:"blocks"`
	Handoffs []Handoff             `json:"handoffs"`
	Helpers  []HelperRow           `json:"helpers"`
	Panel    map[string]PanelEntry `json:"panel"`
}

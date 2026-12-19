// @file views_plan.go
// @description The plan and the live preview: the answers of GET /api/care/plan and POST /api/care/preview
// (docs/api/care.md).
// Used by: care/engine, care (handlers), visibility (RedactCare).
package model

// UsualDay is one weekday of a child's usual week: a kind per half, or one kind for the whole day.
type UsualDay struct {
	Full string `json:"full,omitempty"`
	AM   string `json:"am,omitempty"`
	PM   string `json:"pm,omitempty"`
}

// HelperDayPlan is a group of helpers' usual day in the plan.
type HelperDayPlan struct {
	Helpers  []string `json:"helpers"`
	Weekday  int      `json:"weekday"`
	Kind     string   `json:"kind"`
	From     Time     `json:"from"`
	To       Time     `json:"to"`
	Children []string `json:"children"`
}

// NextAway is the next stretch of days helpers are away (the helper card's line).
type NextAway struct {
	Helpers []string `json:"helpers"`
	From    Date     `json:"from"`
	To      Date     `json:"to"`
}

// PlacePlan is a place card of the plan.
type PlacePlan struct {
	Place      string   `json:"place"`
	Children   []string `json:"children"`
	NextClosed *Range   `json:"nextClosed"`
}

// Plan weeks.
const (
	WeeksEvery = "every"
	WeeksAB    = "ab"
)

// PlanView is the usual week as of a date (GET /api/care/plan). Usual maps a child to five weekdays; with A and B weeks it
// maps "A" and "B" to such maps.
type PlanView struct {
	Usual           any             `json:"usual"`
	Weeks           string          `json:"weeks"`
	CareDaysPerWeek int             `json:"careDaysPerWeek"`
	HelperDays      []HelperDayPlan `json:"helperDays"`
	NextAway        *NextAway       `json:"nextAway"`
	Away            []AwayStretch   `json:"away"`
	Places          []PlacePlan     `json:"places"`
}

// AwayStretch is a run of away days the plan lists (the Away card): its row, who is away and the days.
type AwayStretch struct {
	ID     string   `json:"id"`
	People []string `json:"people"`
	From   Date     `json:"from"`
	To     Date     `json:"to"`
}

// PreviewBlock is a block of the preview week.
type PreviewBlock struct {
	Date Date   `json:"date"`
	Kind string `json:"kind"`
	From Time   `json:"from"`
	To   Time   `json:"to"`
	New  bool   `json:"new"`
}

// TakenDay is the state of the half-day grid before the draft: the kind that holds each half, or none.
type TakenDay struct {
	Weekday int     `json:"weekday"`
	AM      *string `json:"am"`
	PM      *string `json:"pm"`
}

// PreviewAsk is an ask the drafts will make on save.
type PreviewAsk struct {
	To       []string `json:"to"`
	Kind     string   `json:"kind"`
	Weekdays []int    `json:"weekdays"`
	Handoff  string   `json:"handoff"`
	Time     Time     `json:"time"`
	From     Date     `json:"from"`
}

// Clash is a block that overlaps another of the same child on some date.
type Clash struct {
	Date Date   `json:"date"`
	Rule string `json:"rule"`
	With string `json:"with"`
}

// PreviewView is Add care's live preview.
type PreviewView struct {
	Week           Date           `json:"week"`
	Blocks         []PreviewBlock `json:"blocks"`
	Taken          []TakenDay     `json:"taken"`
	HalvesPerWeek  int            `json:"halvesPerWeek"`
	MinutesPerWeek int            `json:"minutesPerWeek"`
	Clashes        []Clash        `json:"clashes"`
	Asks           []PreviewAsk   `json:"asks"`
}

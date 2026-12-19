// @file inputs.go
// @description The rows the care engine reads: people, places, homes, plan rules, overrides, closures, stored handoffs,
// marks, away days, asks and the adults' busy events. JSON tags are the field names of shared/care-vectors.json
// and docs/api/care.md, so the vectors decode straight into these types and handlers encode the same structs.
// Used by: care/engine, care (store, loaders, handlers), visibility (RedactCare).
package model

import (
	"encoding/json"
	"fmt"
)

// Roles of people (the users collection's roles).
const (
	RoleAdult = "adult"
	RoleKid   = "kid"
	// RoleContact is a card of the Family book that holds care: no account, no sign-in, told by e-mail.
	RoleContact = "contact"
)

// Halves of the care day, split at the settings' midday.
const (
	HalfAM = "am"
	HalfPM = "pm"
)

// Reasons of an override.
const (
	ReasonSwap  = "swap"
	ReasonSick  = "sick"
	ReasonCover = "cover"
	ReasonExtra = "extra"
	ReasonEvent = "event"
)

// Person is a member of the household as the engine needs them.
type Person struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Short string `json:"short"`
	Role  string `json:"role"`
	Group string `json:"group,omitempty"`
	Email string `json:"email,omitempty"`
}

// DaySpec is the care day: the settings' start, midday and end, and the weekdays that need care.
type DaySpec struct {
	Start    Time  `json:"start"`
	Midday   Time  `json:"midday"`
	End      Time  `json:"end"`
	Weekdays []int `json:"weekdays"`
}

// Range is a run of dates, both included, with an optional label ("Autumn break").
type Range struct {
	From  Date   `json:"from"`
	To    Date   `json:"to"`
	Label string `json:"label,omitempty"`
}

// Contains reports whether the date is inside the range.
func (r Range) Contains(d Date) bool { return d >= r.From && d <= r.To }

// OpeningHours are a place's hours on some weekdays; Group narrows them to one school group.
type OpeningHours struct {
	Weekdays []int  `json:"weekdays"`
	Group    string `json:"group,omitempty"`
	From     Time   `json:"from"`
	To       Time   `json:"to"`
}

// Closed says where a place's closed days come from: its own days (from its calendar), the term calendar, another place's days.
type Closed struct {
	TermCalendar bool    `json:"termCalendar,omitempty"`
	Like         string  `json:"like,omitempty"`
	Days         []Range `json:"days,omitempty"`
}

// ExtraDays are the extra days a place offers, with their hours and price in words.
type ExtraDays struct {
	From  Time   `json:"from"`
	To    Time   `json:"to"`
	Price string `json:"price"`
}

// Place is a school, pre-school group, daycare or after-school care.
type Place struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Kind         string         `json:"kind"`
	Children     []string       `json:"children"`
	Site         string         `json:"site,omitempty"`
	CollectsFrom string         `json:"collectsFrom,omitempty"`
	Group        string         `json:"group,omitempty"`
	Leader       string         `json:"leader,omitempty"`
	Hours        []OpeningHours `json:"hours"`
	Closed       Closed         `json:"closed"`
	PickupNote   string         `json:"pickupNote,omitempty"`
	Mail         string         `json:"mail,omitempty"`
	ExtraDays    *ExtraDays     `json:"extraDays"`
}

// HomeMember is a person of another household in the Family book. Role is the card's role (PARENT or CHILD).
type HomeMember struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Short string `json:"short"`
	Role  string `json:"role"`
	Email string `json:"email"`
}

// KnowsVia says which of our children a home knows us through ("same class as Linde").
type KnowsVia struct {
	Person string `json:"person"`
	Text   string `json:"text"`
}

// Home is a household of the Family book with its members.
type Home struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Members  []HomeMember `json:"members"`
	KnowsVia []KnowsVia   `json:"knowsVia"`
}

// HandoffRef is the usual drop-off or pick-up of a block. By is empty for "Who?". State is "asked" while a helper has not answered.
// Minutes is how long the handoff's calendar event lasts, 5 to 120; 0 (left out) is DefaultHandoffMinutes.
type HandoffRef struct {
	Time    Time   `json:"time"`
	By      Who    `json:"by"`
	State   string `json:"state,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
}

// Handoff lengths, in minutes (docs/api/care.md, "minutes").
const (
	DefaultHandoffMinutes = 15
	MinHandoffMinutes     = 5
	MaxHandoffMinutes     = 120
)

// Length is the handoff's length in minutes: its own, else the default.
func (r *HandoffRef) Length() int {
	if r == nil || r.Minutes == 0 {
		return DefaultHandoffMinutes
	}
	return r.Minutes
}

// Rule is one child, one weekday and one block of the usual week.
type Rule struct {
	ID       string      `json:"id"`
	Series   string      `json:"series,omitempty"`
	Child    string      `json:"child"`
	Weekday  int         `json:"weekday"`
	Kind     string      `json:"kind"`
	Place    string      `json:"place,omitempty"`
	People   []string    `json:"people,omitempty"`
	Halves   []string    `json:"halves"`
	From     Time        `json:"from"`
	To       Time        `json:"to"`
	Follows  bool        `json:"follows,omitempty"`
	Weeks    string      `json:"weeks"`
	Start    Date        `json:"start"`
	End      Date        `json:"end"`
	TermOnly bool        `json:"termOnly"`
	Drop     *HandoffRef `json:"drop"`
	Pick     *HandoffRef `json:"pick"`
	Draft    bool        `json:"draft,omitempty"`
}

// BlockSpec is a block an override adds, or a proposal makes: the same fields as a block, with its own handoffs.
type BlockSpec struct {
	Kind   string      `json:"kind"`
	Place  string      `json:"place,omitempty"`
	People []string    `json:"people,omitempty"`
	Halves []string    `json:"halves,omitempty"`
	From   Time        `json:"from"`
	To     Time        `json:"to"`
	Label  string      `json:"label,omitempty"`
	Where  string      `json:"where,omitempty"`
	Event  string      `json:"event,omitempty"`
	Drop   *HandoffRef `json:"drop,omitempty"`
	Pick   *HandoffRef `json:"pick,omitempty"`
}

// Override is a one-off change of one child's day: it removes the rules (or earlier overrides' blocks) in Replaces and adds Block.
type Override struct {
	ID       string     `json:"id"`
	Date     Date       `json:"date"`
	Child    string     `json:"child"`
	Reason   string     `json:"reason"`
	Replaces []string   `json:"replaces"`
	Block    *BlockSpec `json:"block"`
	Pair     string     `json:"pair,omitempty"`
	State    string     `json:"state,omitempty"`
	Ask      string     `json:"ask,omitempty"`
}

// TimeSpan is a stretch of the day, for a closure that closes only part of it.
type TimeSpan struct {
	From Time `json:"from"`
	To   Time `json:"to"`
}

// Closure is a closed day (or part of one) of a place that its calendar does not list.
type Closure struct {
	ID        string    `json:"id"`
	Place     string    `json:"place"`
	From      Date      `json:"from"`
	To        Date      `json:"to"`
	Times     *TimeSpan `json:"times"`
	AllGroups bool      `json:"allGroups"`
	Label     string    `json:"label"`
}

// StoredHandoff is a drop-off or pick-up a person made, usually for an event. It is on Date, or every Weekday from Start to End.
type StoredHandoff struct {
	ID       string   `json:"id"`
	Date     Date     `json:"date,omitempty"`
	Weekday  int      `json:"weekday,omitempty"`
	Start    Date     `json:"start,omitempty"`
	End      Date     `json:"end,omitempty"`
	Time     Time     `json:"time"`
	Kind     string   `json:"kind"`
	Children []string `json:"children"`
	By       Who      `json:"by"`
	Event    string   `json:"event,omitempty"`
}

// Mark states of a leg.
const (
	MarkAsked = "asked"
	MarkYes   = "yes"
	MarkNo    = "no"
	MarkDone  = "done"
	// MarkGone is never stored: the loader sets it when a person deleted that day's drop-off or pick-up from the
	// calendar, and the engine then leaves the leg out.
	MarkGone = "gone"
)

// Mark changes one leg: who does it, when, and where it stands. PersonSet tells "no change" from "Who?" (person null).
type Mark struct {
	Leg       string `json:"leg"`
	State     string `json:"state"`
	At        Time   `json:"at,omitempty"`
	By        string `json:"by,omitempty"`
	Person    string `json:"-"`
	PersonSet bool   `json:"-"`
	Time      Time   `json:"time,omitempty"`
}

type markJSON Mark

// UnmarshalJSON reads "person" so that null (Who?) differs from absent (no change).
func (m *Mark) UnmarshalJSON(b []byte) error {
	var aux struct {
		markJSON
		Person json.RawMessage `json:"person"`
	}
	if err := json.Unmarshal(b, &aux); err != nil {
		return fmt.Errorf("mark: %w", err)
	}
	*m = Mark(aux.markJSON)
	if aux.Person != nil {
		m.PersonSet = true
		if string(aux.Person) != "null" {
			if err := json.Unmarshal(aux.Person, &m.Person); err != nil {
				return fmt.Errorf("mark person: %w", err)
			}
		}
	}
	return nil
}

// MarshalJSON writes "person" when it is set, null for "Who?".
func (m Mark) MarshalJSON() ([]byte, error) {
	out := struct {
		markJSON
		Person *Opt `json:"person,omitempty"`
	}{markJSON: markJSON(m)}
	if m.PersonSet {
		p := Opt(m.Person)
		out.Person = &p
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("mark: %w", err)
	}
	return b, nil
}

// Away is a run of days on which people are away: helpers, and adults since away days are for everyone. The field keeps
// its name (helpers) from when only helpers had away days; it holds person ids of either role.
type Away struct {
	ID      string   `json:"id"`
	Helpers []string `json:"helpers"`
	From    Date     `json:"from"`
	To      Date     `json:"to"`
}

// ProposalBlock is one block of an ask's proposal: the child, the times and halves, and the handoffs the block brings.
type ProposalBlock struct {
	Child  string      `json:"child"`
	From   Time        `json:"from"`
	To     Time        `json:"to"`
	Halves []string    `json:"halves,omitempty"`
	Drop   *HandoffRef `json:"drop,omitempty"`
	Pick   *HandoffRef `json:"pick,omitempty"`
}

// Proposal is what a Yes applies: blocks of one kind, for the people of the ask (or People, for a parent staying home).
type Proposal struct {
	Kind   string          `json:"kind"`
	People []string        `json:"people,omitempty"`
	Blocks []ProposalBlock `json:"blocks"`
}

// Ask states.
const (
	AskAsked     = "asked"
	AskYes       = "yes"
	AskNo        = "no"
	AskWithdrawn = "withdrawn"
)

// Ask is a question to helpers.
type Ask struct {
	ID         string    `json:"id"`
	From       string    `json:"from"`
	To         []string  `json:"to"`
	Kind       string    `json:"kind"`
	Date       Date      `json:"date,omitempty"`
	Child      string    `json:"child,omitempty"`
	Children   []string  `json:"children,omitempty"`
	Text       string    `json:"text,omitempty"`
	Proposal   *Proposal `json:"proposal,omitempty"`
	State      string    `json:"state"`
	AnsweredBy string    `json:"answeredBy,omitempty"`
}

// BusyEvent is an adult's event, reduced to what care needs, at the viewer's level. Category is online, office or out.
type BusyEvent struct {
	Person   string `json:"person"`
	Date     Date   `json:"date"`
	Start    Time   `json:"start"`
	End      Time   `json:"end"`
	Busy     bool   `json:"busy"`
	Category string `json:"category,omitempty"`
}

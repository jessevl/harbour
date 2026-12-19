// @file model.go
// @description The JSON model of an event (calendars.md, The event model) and the errors of the ical package.
// Used by: internal/calendar (through Read, Apply and New), internal/visibility (RedactEvent), tests.
//
// Fields are modelled one to one on iCalendar properties. Everything else in the stored object is kept untouched by
// every write; the model never grows to hold it.
package ical

import (
	"fmt"

	"harbour/internal/calstore/patch"
)

// InvalidError is a failed precondition of a calendar object resource (RFC 4791 §5.3.2.1). calstore maps it to its
// own InvalidError; Precondition is the element name without its namespace prefix, for example "valid-calendar-data".
type InvalidError struct{ Precondition, Message string }

func (e *InvalidError) Error() string { return fmt.Sprintf("%s: %s", e.Precondition, e.Message) }

func invalid(pre, format string, args ...any) error {
	return &InvalidError{Precondition: pre, Message: fmt.Sprintf(format, args...)}
}

// DateTime is a start, end or exception time: a date, a local date-time with its TZID, a UTC date-time or a floating one.
type DateTime struct {
	Date     string `json:"date,omitempty"`     // 2026-11-14
	DateTime string `json:"dateTime,omitempty"` // 2026-11-11T16:45:00, with a trailing Z for UTC
	TZID     string `json:"tzid,omitempty"`
}

// IsZero reports whether the value is empty.
func (d DateTime) IsZero() bool { return d.Date == "" && d.DateTime == "" }

// Reminder is a VALARM with ACTION DISPLAY or AUDIO.
type Reminder struct {
	ID      string `json:"id"`
	Trigger string `json:"trigger"`           // -PT15M, or a UTC date-time like 2026-11-11T07:00:00Z
	Related string `json:"related,omitempty"` // start | end
}

// Person is an ATTENDEE or the ORGANIZER.
type Person struct {
	Email    string `json:"email"`
	Name     string `json:"name,omitempty"`
	Partstat string `json:"partstat,omitempty"`
	Role     string `json:"role,omitempty"`
}

// Event holds the modelled fields of one VEVENT (a master or an override).
type Event struct {
	UID          string     `json:"uid,omitempty"`
	Summary      string     `json:"summary,omitempty"`
	Description  string     `json:"description,omitempty"`
	Location     string     `json:"location,omitempty"`
	Place        string     `json:"place,omitempty"`
	Start        *DateTime  `json:"start,omitempty"`
	End          *DateTime  `json:"end,omitempty"`
	AllDay       bool       `json:"allDay,omitempty"`
	RRule        string     `json:"rrule,omitempty"`
	ExDates      []DateTime `json:"exdates,omitempty"`
	RDates       []DateTime `json:"rdates,omitempty"`
	For          []string   `json:"for,omitempty"`
	TermOnly     bool       `json:"termOnly,omitempty"`
	Car          bool       `json:"car,omitempty"`
	Travel       int        `json:"travel,omitempty"` // minutes of travel before the start
	Reminders    []Reminder `json:"reminders,omitempty"`
	Status       string     `json:"status,omitempty"` // confirmed | tentative | cancelled
	Transp       string     `json:"transp,omitempty"` // opaque | transparent
	Class        string     `json:"class,omitempty"`  // public | private | confidential
	URL          string     `json:"url,omitempty"`
	Conference   string     `json:"conference,omitempty"` // the video call a person added: RFC 7986 CONFERENCE;VALUE=URI;FEATURE=VIDEO
	Attendees    []Person   `json:"attendees,omitempty"`
	Organizer    *Person    `json:"organizer,omitempty"`
	Source       string     `json:"source,omitempty"`
	Sequence     int        `json:"sequence,omitempty"`
	Created      string     `json:"created,omitempty"`
	LastModified string     `json:"lastModified,omitempty"`
}

// Override is an Event for one occurrence, with the instant it replaces.
type Override struct {
	RecurrenceID string `json:"recurrenceId"` // RFC 3339 with the display zone's offset
	Event
}

// Change is one field of a PATCH: the value the writer started from and the value it wants.
type Change = patch.Change

// Scope says which component a change applies to.
type Scope string

// The scopes Apply handles. A "following" change is a whole-object change that splits the series; it is made by the
// calendar package from Clone, Override and these two.
const (
	ScopeSeries     Scope = "series"
	ScopeOccurrence Scope = "occurrence"
)

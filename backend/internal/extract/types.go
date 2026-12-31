// @file types.go
// @description The input and output types of extract: a message, the household context (people, places, cards, events the reader sees) and the findings. The input types mirror shared/extract-vectors.json so the vectors load straight into them; the mail package fills them from its own rows.
// Used by: internal/mail (findings, rollup).
//
// extract does not import mail: the mail package turns an indexed message and the household into these types, and the
// findings come back as plain data (their JSON names are the vectors' names).
package extract

import (
	"sync"
	"time"
)

// Address is a name and an address.
type Address struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

// Message is one message as extract reads it. Text is the plain text part as decoded (or the HTML as text); quoted text
// and signatures may still be in it. Date is the reference time of relative dates (a draft: now).
type Message struct {
	ID          string            `json:"id"`
	From        Address           `json:"from"`
	To          []string          `json:"to"`
	Date        time.Time         `json:"date"`
	Subject     string            `json:"subject"`
	Headers     map[string]string `json:"headers"`
	Text        string            `json:"text"`
	Attachments []string          `json:"attachments"`
	Calendar    *string           `json:"calendar"`
}

// Person is a household member, in household order.
type Person struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Role      string   `json:"role"` // adult, kid (a contact in the vectors)
	Group     *string  `json:"group"`
	Addresses []string `json:"addresses"`
}

// KnownPlace is a place or home of the Family book.
type KnownPlace struct {
	Ref      string   `json:"ref"`
	Name     string   `json:"name"`
	Aliases  []string `json:"aliases"`
	Kind     string   `json:"kind"`
	Children []string `json:"children"`
}

// Sender is a card with an e-mail address.
type Sender struct {
	Address  string   `json:"address"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"` // person, org
	Folder   string   `json:"folder"`
	Place    *string  `json:"place"`
	Home     *string  `json:"home"`
	KnowsVia []string `json:"knowsVia"`
}

// ExistingEvent is an event the reader already sees, for matching. Start and End are wall-clock values
// ("2026-11-13T09:00:00") or dates.
type ExistingEvent struct {
	ID      string   `json:"id"`
	UID     string   `json:"uid"`
	Summary string   `json:"summary"`
	Start   string   `json:"start"`
	End     string   `json:"end"`
	RRule   *string  `json:"rrule"`
	For     []string `json:"for"`
	Car     bool     `json:"car"`
	// Details and Occurrences (sorted) are what the event and its changed occurrences say (ical.Details, ical.Occurrence).
	// Details is nil for an event the reader cannot change or that its provider keeps up to date: then only times are compared.
	Details     *string  `json:"details,omitempty"`
	Occurrences []string `json:"occurrences,omitempty"`
}

// Context is what extraction needs besides the message: the household and what the reader's calendars hold.
type Context struct {
	TZ      string          `json:"tz"`
	Me      string          `json:"me"`
	People  []Person        `json:"people"`
	Places  []KnownPlace    `json:"places"`
	Senders []Sender        `json:"senders"`
	Events  []ExistingEvent `json:"events"`
}

var zones sync.Map // name -> *time.Location

// Location is the household's zone; UTC when the name is unknown.
func (c *Context) Location() *time.Location {
	if v, ok := zones.Load(c.TZ); ok {
		return v.(*time.Location)
	}
	loc, err := time.LoadLocation(c.TZ)
	if err != nil {
		loc = time.UTC
	}
	zones.Store(c.TZ, loc)
	return loc
}

// Finding kinds and states.
const (
	KindEvent  = "event"
	KindInvite = "invite"
	KindIcs    = "ics"

	StateOffered    = "offered"
	StateKnown      = "known"
	StateSuperseded = "superseded"
)

// PlaceRef is a place: Ref is nil for free text.
type PlaceRef struct {
	Ref  *string `json:"ref"`
	Text string  `json:"text"`
}

// Changes is what an event finding would change on the instance it matched.
type Changes struct {
	Car bool `json:"car,omitempty"`
}

// Match ties an event finding to an instance the reader already has. RecurrenceID is nil for a one-off event and for a
// weekly finding that matched the series.
type Match struct {
	Event        string  `json:"event"`
	RecurrenceID *string `json:"recurrenceId"`
	Changes      Changes `json:"changes"`
}

// EventData is the payload of an event finding. Start and End are wall-clock values in the household's zone, or dates
// (End exclusive) when AllDay.
type EventData struct {
	Title    string    `json:"title"`
	Start    string    `json:"start"`
	End      *string   `json:"end"`
	AllDay   bool      `json:"allDay"`
	Place    *PlaceRef `json:"place"`
	For      []string  `json:"for"`
	Car      bool      `json:"car"`
	ArriveBy *string   `json:"arriveBy"`
	RRule    *string   `json:"rrule"`
	Role     *string   `json:"role"` // pickup, dropoff
	Match    *Match    `json:"match"`
}

// InviteData is the payload of an iMIP invitation or cancellation.
type InviteData struct {
	Method    string  `json:"method"` // REQUEST, CANCEL
	UID       string  `json:"uid"`
	Title     string  `json:"title"`
	Start     string  `json:"start"`
	End       *string `json:"end"`
	Organizer string  `json:"organizer"`
}

// IcsEvent is one event of a calendar file. Start and End are wall-clock values (a TZID or floating time as written, UTC converted to the household zone) or dates (End exclusive) when AllDay.
type IcsEvent struct {
	UID      string  `json:"uid"`
	Title    string  `json:"title"`
	Start    string  `json:"start"`
	End      *string `json:"end"`
	AllDay   bool    `json:"allDay"`
	Location *string `json:"location"`
	RRule    *string `json:"rrule"`
	Known    bool    `json:"known"` // already stored under this UID, saying the same
}

// IcsData is the payload of a plain calendar file: its name (X-WR-CALNAME, or "") and the events not yet over, by start.
type IcsData struct {
	Name   string     `json:"name"`
	Events []IcsEvent `json:"events"`
}

// Finding is one suggestion made from a message. Exactly the payload of its Kind is set. Evidence is the sentence it came
// from (empty for an invitation). Confidence is between 0 and 1; only 0.6 and above are returned. Key identifies the
// thing found across a thread: a later finding with the same key supersedes the earlier. SupersededBy is the id of the
// message that did so, in a thread's full list.
type Finding struct {
	Kind         string
	Message      string
	Evidence     string
	State        string
	Confidence   float64
	Key          string
	SupersededBy string
	named        bool // the event's title came from an event word (same.go)

	Event  *EventData
	Invite *InviteData
	Ics    *IcsData
}

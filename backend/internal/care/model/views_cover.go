// @file views_cover.go
// @description The sick sheet and its requests, and care today's steps: the answers of
// GET /api/care/sick and care today (docs/api/care.md).
// Used by: care/engine, care (handlers), visibility (RedactCare).
package model

// Fact is one structured fact of a sick-day option; the frontend puts words to it. Its "kind" says which other
// keys are set (care.md "Sick days").
type Fact map[string]any

// SickOption is one who-can-stay option of the sick sheet.
type SickOption struct {
	Kind     string   `json:"kind"`
	Helpers  []string `json:"helpers,omitempty"`
	Person   string   `json:"person,omitempty"`
	Selected bool     `json:"selected"`
	Facts    []Fact   `json:"facts"`
}

// MailSpec is a prepared mail to a place: the template, the addresses, the subject and the place it is for.
type MailSpec struct {
	Template string   `json:"template"`
	To       []string `json:"to"`
	Subject  string   `json:"subject"`
	Place    string   `json:"place"`
}

// SickView is the sick sheet (GET /api/care/sick).
type SickView struct {
	Blocks  []Block      `json:"blocks"`
	Options []SickOption `json:"options"`
	Moves   []Handoff    `json:"moves"`
	Mail    *MailSpec    `json:"mail"`
}

// Stays says who stays with a sick child: helpers, or one adult.
type Stays struct {
	Kind    string   `json:"kind"`
	Helpers []string `json:"helpers,omitempty"`
	Person  string   `json:"person,omitempty"`
}

// SickRequest is POST /api/care/sick.
type SickRequest struct {
	Child     string `json:"child"`
	Date      Date   `json:"date"`
	Stays     Stays  `json:"stays"`
	TellPlace bool   `json:"tellPlace"`
	Move      bool   `json:"move"`
}

// SickChanges are the rows a sick day writes: an override, an ask (helpers staying), stored handoffs (legs that stay
// when the switch to move them is off) and the prepared mails.
type SickChanges struct {
	Override Override        `json:"override"`
	Ask      *Ask            `json:"ask"`
	Handoffs []StoredHandoff `json:"handoffs"`
	Mails    []MailSpec      `json:"mails"`
}

// Step states of care today.
const (
	StepDone  = "done"
	StepOpen  = "open"
	StepAsked = "asked"
	StepLater = "later"
)

// Step is one handoff on care today with its check-in.
type Step struct {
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
	Current  bool     `json:"current"`
	Askable  []string `json:"askable,omitempty"`
}

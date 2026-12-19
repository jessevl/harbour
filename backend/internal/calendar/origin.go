// @file origin.go
// @description Where an event comes from, as the one origin line of its panel says it: per calendar ("Your calendar", "Family calendar", "Mila's calendar", "Outlook (work) · read-only"), answered as the collection's `origin`; per event, the mail it was made from (source.go) and the care plan that wrote it (`plan`, filled by the care package through SetPlanResolver). Also whether an event still needs a person (`open`): a drop-off or pick-up (X-HARBOUR-HANDOFF) that names nobody: neither a person still in the household nor a person card of the Family book (a contact who holds care).
// Used by: collections.go (the collection's origin), instances.go (plan and open).
package calendar

import (
	"context"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/visibility"
)

// PlanJSON says that an event was written by the care plan, for which children ("From Nina's care plan"), and which
// legs of the plan the occurrence does that day (the leg keys care's handoff endpoints take: an ask to a helper).
type PlanJSON struct {
	Children []string `json:"children"`
	Legs     []string `json:"legs"`
}

// PlanResolver tells whether an event component was written by the care plan, for which children (user ids), and
// the leg keys of its occurrence on date (YYYY-MM-DD). ok is false for any other event.
type PlanResolver func(component *contentline.Component, date string) (children, legs []string, ok bool)

// SetPlanResolver plugs in the care plan's mark; call it before the server starts.
func (s *Service) SetPlanResolver(r PlanResolver) { s.plan = r }

// planOf is the care plan an instance's component came from, or nil.
func (s *Service) planOf(component *contentline.Component, date string) *PlanJSON {
	if s.plan == nil || component == nil {
		return nil
	}
	children, legs, ok := s.plan(component, date)
	if !ok {
		return nil
	}
	if children == nil {
		children = []string{}
	}
	if legs == nil {
		legs = []string{}
	}
	return &PlanJSON{Children: children, Legs: legs}
}

// needsPerson reports whether a component is a drop-off or pick-up that nobody does yet: an open event. Nobody
// is neither a person still in the household (forPeople) nor a person card of the Family book among the names (named):
// a grandparent who picks up is a card, not a member, and that pick-up has a person.
func needsPerson(component *contentline.Component, forPeople, named []string, f facts) bool {
	if component == nil || component.Get(props.PropHandoff) == nil || len(forPeople) > 0 {
		return false
	}
	return !f.Cards.namesOne(named)
}

// familyCards reads the UIDs of the Family book's person cards on first use, once per request.
type familyCards struct {
	s    *Service
	once sync.Once
	uids map[string]bool
}

// namesOne reports whether any of the ids is a person card of the Family book (in either UID form). Nil knows no cards.
func (c *familyCards) namesOne(ids []string) bool {
	if c == nil || len(ids) == 0 {
		return false
	}
	c.once.Do(func() { c.uids = c.s.familyCardUIDs() })
	for _, id := range ids {
		if c.uids[normCardUID(id)] {
			return true
		}
	}
	return false
}

// familyCardUIDs lists the person cards of the Family book (not groups, not deleted), by their normalised UID. A read
// that fails knows no cards, so a handoff named only by a card shows as open rather than failing the answer.
func (s *Service) familyCardUIDs() map[string]bool {
	out := map[string]bool{}
	book, err := s.store.CollectionBySlug(context.Background(), "", "addressbook", "family-book")
	if err != nil {
		return out
	}
	var uids []string
	err = s.app.DB().Select("uid").From("dav_objects").
		Where(dbx.HashExp{"collection": book.ID, "deletedAt": ""}).
		AndWhere(dbx.NewExp("kind != 'group'")).Column(&uids)
	if err != nil {
		return out
	}
	for _, uid := range uids {
		out[normCardUID(uid)] = true
	}
	return out
}

// normCardUID compares card UIDs as care and contacts do: 4.0 cards carry urn:uuid: where 3.0 cards carry the bare UUID.
func normCardUID(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "urn:uuid:")
}

// providerWords names the providers of connected calendars as people know them.
var providerWords = map[string]string{"microsoft": "Outlook", "google": "Google", "icloud": "iCloud"}

// feedHosts names a feed by the host it comes from: a published Outlook or Google calendar reads as that provider.
var feedHosts = []struct{ part, name string }{
	{"outlook", "Outlook"}, {"office365", "Outlook"}, {"live.com", "Outlook"}, {"google", "Google"}, {"icloud", "iCloud"},
}

// origins names the calendars for one viewer, reading each connector once.
type origins struct {
	viewer     visibility.Viewer
	app        core.App
	names      map[string]string
	connectors map[string]string
}

func (s *Service) originsFor(v visibility.Viewer, f facts) *origins {
	names := map[string]string{}
	for _, p := range f.People {
		names[p.Id] = p.GetString("name")
	}
	return &origins{viewer: v, app: s.app, names: names, connectors: map[string]string{}}
}

// connectorName is what a connected calendar is called after its provider ("Outlook", "Google", "iCloud"), or the
// connector's own label.
func (o *origins) connectorName(id string) string {
	if name, ok := o.connectors[id]; ok {
		return name
	}
	name := ""
	if rec, err := o.app.FindRecordById("connectors", id); err == nil {
		provider := rec.GetString("provider")
		name = providerWords[provider]
		if provider == "ics" {
			host := strings.ToLower(rec.GetString("account"))
			for _, h := range feedHosts {
				if strings.Contains(host, h.part) {
					name = h.name
					break
				}
			}
		}
		if name == "" {
			name = rec.GetString("label")
		}
	}
	o.connectors[id] = name
	return name
}

// line is the origin line of the events of a calendar, as this viewer sees it.
func (o *origins) line(x view) string {
	c := x.C
	switch c.Computed {
	case "meals":
		return "Dinners"
	case "birthdays":
		return "Birthdays from Contacts"
	case HolidaysKind:
		return "Public holidays"
	case CareKind:
		return "From the care plan"
	}
	whose := ""
	if c.Owner != "" && c.Owner != o.viewer.User {
		whose = possessive(o.names[c.Owner])
	}
	var out string
	switch {
	case c.Connector != "" && c.Source == "ics" && !c.Work:
		// A feed that is not a work calendar says what it is: its own name, and that it comes from a link.
		out = strings.TrimSpace(c.Name)
		if out == "" {
			out = "Calendar"
		}
		out += " · from a link"
	case c.Connector != "":
		name := o.connectorName(c.Connector)
		if name == "" {
			name = c.Name
		}
		if c.Work {
			name += " (work)"
		}
		out = strings.TrimSpace(whose + " " + name)
	case c.Owner == "":
		out = "Family calendar"
	case whose == "" && c.Work:
		out = "Your work calendar"
	case whose == "":
		return "Your calendar"
	case c.Work:
		out = whose + " work calendar"
	default:
		out = whose + " calendar"
	}
	if x.ReadOnly {
		out += " · read-only"
	}
	return out
}

// possessive is "Mila’s", with the apostrophe the app writes everywhere; an unknown person reads "Someone's".
func possessive(name string) string {
	if name == "" {
		name = "Someone"
	}
	if strings.HasSuffix(name, "s") {
		return name + "’"
	}
	return name + "’s"
}

// handoffOf is "drop" or "pick" for a drop-off or pick-up (X-HARBOUR-HANDOFF), else "".
func handoffOf(component *contentline.Component) string {
	if component == nil {
		return ""
	}
	if l := component.Get(props.PropHandoff); l != nil {
		switch v := strings.ToLower(strings.TrimSpace(l.Value)); v {
		case "drop", "pick":
			return v
		}
	}
	return ""
}

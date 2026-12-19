// @file level.go
// @description Levels, viewers and the view of a collection: the vocabulary of visibility.
// Used by: every package that returns calendar or contact data (calendar, contacts, dav, calstore/live).
//
// Levels, in order: hidden < busy < busy-place < titles < everything (docs/api/calendars.md, Visibility).
package visibility

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/household"
)

// Level is how much of a collection or an object a viewer sees.
type Level uint8

// The levels, in order.
const (
	Hidden Level = iota
	Busy
	BusyPlace
	Titles
	Everything
)

var levelNames = [...]string{"hidden", "busy", "busy-place", "titles", "everything"}

// ParseLevel reads a level name.
func ParseLevel(s string) (Level, error) {
	for i, n := range levelNames {
		if n == s {
			return Level(i), nil
		}
	}
	return Hidden, fmt.Errorf("unknown visibility level %q", s)
}

// String returns the level's name.
func (l Level) String() string {
	if int(l) < len(levelNames) {
		return levelNames[l]
	}
	return "hidden"
}

// Min returns the lower of two levels.
func Min(a, b Level) Level {
	if a < b {
		return a
	}
	return b
}

// Viewer is who looks. Kind is "user" for a signed-in person and "family-page" for the family home page (viewers.go).
// Any other kind resolves to hidden. A "user" viewer with no role is a reader who is nobody (a published feed).
type Viewer struct {
	Kind  string
	User  string
	Role  household.Role
	Admin bool
	// Under, for a family-page viewer, is the signed-in person at the shared screen: nothing is shown above what they
	// may see themselves (the cap-by-person rule, FamilyPage).
	Under *Viewer
}

// ViewerOf returns the viewer for a signed-in person's record (an API caller, a realtime client, a DAV device's owner).
func ViewerOf(rec *core.Record) Viewer {
	return Viewer{Kind: "user", User: rec.Id, Role: household.Role(rec.GetString("role")), Admin: rec.GetBool("admin")}
}

// View is a collection as one viewer sees it.
type View struct {
	Collection calstore.Collection
	Level      Level
	ReadOnly   bool
}

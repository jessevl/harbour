// @file viewers.go
// @description The viewer that is not a person: the family home page ("family-page"), its built-in levels, its rules, and the cap-by-person rule for the shared screen (docs/api/sharing.md, Visibility).
// Used by: internal/family (GET /api/home), this package's routes (Who sees your events).
//
// They resolve like a user viewer without the role caps: the collection's rule for the viewer, the owner's default
// for it, else the built-in level (family space everything; for family-page an adult's personal calendar titles, a work
// calendar busy, a kid's titles; ). The family page is read at a
// laptop where someone is signed in, so FamilyPage puts that person under it: no level is above what they see.
package visibility

import (
	"harbour/internal/calstore"
	"harbour/internal/household"
)

// The viewer kinds that are not people.
const (
	KindFamilyPage = "family-page"
)

// FamilyPage is the family-page viewer for the person signed in at the screen: every level is the lower of the family
// page's and that person's own, and an object they would not see (leave-out, a private event) is left out too.
func FamilyPage(under Viewer) Viewer {
	u := under
	return Viewer{Kind: KindFamilyPage, Under: &u}
}

// builtinVirtual is the default level of family-page when no rule exists.
func builtinVirtual(kind string, c *calstore.Collection, ownerRole household.Role) Level {
	if c.Owner == "" {
		return Everything
	}
	switch ownerRole {
	case household.RoleAdult:
		if c.Work {
			return Busy
		}
		return Titles
	case household.RoleKid:
		return Titles
	}
	return Hidden
}

// resolveVirtual works out the level of family-page. Address books are the Family book (names of places, at titles).
func (s *Service) resolveVirtual(v Viewer, c *calstore.Collection, ownerRole household.Role) (Resolved, error) {
	if v.Kind != KindFamilyPage {
		return Resolved{From: FromDefault}, nil // an unknown viewer sees nothing
	}
	if c.Kind == "addressbook" {
		if c.Owner == "" {
			return s.capUnder(v, c, ownerRole, Resolved{Level: Titles, From: FromDefault, Cap: Titles, Set: Titles})
		}
		return Resolved{From: FromDefault}, nil
	}
	level, from, found := Hidden, FromDefault, false
	lookup := func(key, src string) error {
		if found {
			return nil
		}
		m, err := s.ruleMap(key)
		if err != nil {
			return err
		}
		if l, ok := m[v.Kind]; ok {
			level, from, found = l, src, true
		}
		return nil
	}
	if err := lookup("c:"+c.ID, FromRule); err != nil {
		return Resolved{}, err
	}
	if c.Owner != "" {
		if err := lookup("o:"+c.Owner, FromOwnerDefault); err != nil {
			return Resolved{}, err
		}
	}
	if !found {
		level = builtinVirtual(v.Kind, c, ownerRole)
	}
	return s.capUnder(v, c, ownerRole, Resolved{Level: level, From: from, Cap: Everything, Set: level})
}

// capUnder lowers a family-page resolution to the level of the person under it.
func (s *Service) capUnder(v Viewer, c *calstore.Collection, ownerRole household.Role, r Resolved) (Resolved, error) {
	if v.Under == nil {
		return r, nil
	}
	u, err := s.resolve(*v.Under, c, ownerRole)
	if err != nil {
		return Resolved{}, err
	}
	r.Level, r.Cap = Min(r.Level, u.Level), Min(r.Cap, u.Level)
	return r, nil
}

// @file service.go
// @description The visibility service: a viewer's level for a collection (rule order, defaults, role caps), for an object and for a component, and who may write.
// Used by: internal/calendar, internal/contacts, internal/dav, internal/calstore/live, this package's routes.
//
// The order of rules: the owner sees everything; otherwise the first that exists of the collection's
// rule for the user, its rule for the role, the owner's default for the user, the owner's default for the role, and the
// built-in default; then the role cap. Rules are read from the database through a small cache that every write here
// clears. Address books are not rule-driven: the Family book is for adults and kids, Only mine for its owner.
package visibility

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/household"
)

// Service answers what a viewer may see and write.
type Service struct {
	app   core.App
	store *calstore.Store

	mu    sync.Mutex
	gen   uint64
	cache map[string]map[string]Level // "c:<collection>" and "o:<owner>" to viewer to level

}

// New returns the visibility service of the app.
func New(app core.App, store *calstore.Store) *Service {
	return &Service{app: app, store: store, cache: map[string]map[string]Level{}}
}

// invalidate forgets every cached rule; a reader that started before the call does not store its result.
func (s *Service) invalidate() {
	s.mu.Lock()
	s.gen++
	s.cache = map[string]map[string]Level{}
	s.mu.Unlock()
}

// ruleMap returns the rules of a collection ("c:") or of an owner's defaults ("o:") as viewer to level.
func (s *Service) ruleMap(key string) (map[string]Level, error) {
	s.mu.Lock()
	if m, ok := s.cache[key]; ok {
		s.mu.Unlock()
		return m, nil
	}
	gen := s.gen
	s.mu.Unlock()

	var q string
	if strings.HasPrefix(key, "c:") {
		q = "SELECT viewer, level FROM visibility_rules WHERE collection = {:id}"
	} else {
		q = "SELECT viewer, level FROM visibility_rules WHERE collection = '' AND owner = {:id}"
	}
	var rows []struct {
		Viewer string `db:"viewer"`
		Level  string `db:"level"`
	}
	if err := s.app.DB().NewQuery(q).Bind(dbx.Params{"id": key[2:]}).All(&rows); err != nil {
		return nil, fmt.Errorf("read visibility rules: %w", err)
	}
	m := make(map[string]Level, len(rows))
	for _, r := range rows {
		if l, err := ParseLevel(r.Level); err == nil {
			m[r.Viewer] = l
		}
	}
	s.mu.Lock()
	if s.gen == gen {
		s.cache[key] = m
	}
	s.mu.Unlock()
	return m, nil
}

// roleOf returns the role of a person, "" when the person is gone.
func (s *Service) roleOf(id string) (household.Role, error) {
	var role string
	err := s.app.DB().NewQuery("SELECT role FROM users WHERE id = {:id}").Bind(dbx.Params{"id": id}).Row(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read role of %s: %w", id, err)
	}
	return household.Role(role), nil
}

// Where a level came from, as the visibility endpoints report it.
const (
	FromRule         = "rule"
	FromOwnerDefault = "owner-default"
	FromDefault      = "default"
)

// Resolved is a viewer's level for a collection with how it was found.
type Resolved struct {
	Level Level  // after the cap
	From  string // FromRule, FromOwnerDefault or FromDefault
	Cap   Level  // the highest level the viewer's role may have for this collection
	Set   Level  // the level before the cap
}

// builtin is the default level for a viewer (calendars.md, Built-in defaults).
func builtin(v Viewer, c *calstore.Collection, ownerRole household.Role) Level {
	if c.Owner == "" {
		return Everything
	}
	switch ownerRole {
	case household.RoleKid:
		switch v.Role {
		case household.RoleAdult:
			return Everything
		case household.RoleKid:
			return Titles
		}
	case household.RoleAdult:
		switch v.Role {
		case household.RoleAdult:
			if c.Work {
				return Busy
			}
			return Titles
		case household.RoleKid:
			return Busy
		}
	default:
		if v.Role == household.RoleAdult {
			return Titles
		}
	}
	return Hidden
}

// roleCap is the highest level a role may have for a collection: kids see an adult's calendars at busy at most.
// The Care calendar is redacted per person by care.
func roleCap(v Viewer, c *calstore.Collection, ownerRole household.Role) Level {
	if c.Owner == "" {
		return Everything
	}
	switch v.Role {
	case household.RoleKid:
		if ownerRole == household.RoleAdult {
			return Busy
		}
	}
	return Everything
}

func isOwner(v Viewer, c *calstore.Collection) bool { return c.Owner != "" && c.Owner == v.User }

// resolve works out the level; ownerRole is the role of the collection's owner ("" for the family space).
func (s *Service) resolve(v Viewer, c *calstore.Collection, ownerRole household.Role) (Resolved, error) {
	if v.Kind != "user" && v.Kind != "" {
		return s.resolveVirtual(v, c, ownerRole) // family-page (viewers.go)
	}
	all := Resolved{Level: Everything, From: FromDefault, Cap: Everything, Set: Everything}
	if c.Kind == "addressbook" {
		if isOwner(v, c) || (c.Owner == "" && (v.Role == household.RoleAdult || v.Role == household.RoleKid)) {
			return all, nil
		}
		return Resolved{From: FromDefault}, nil
	}
	if isOwner(v, c) {
		return all, nil
	}
	cp := roleCap(v, c, ownerRole)

	level, from, found := Hidden, FromDefault, false
	lookup := func(key, src string) error {
		if found {
			return nil
		}
		m, err := s.ruleMap(key)
		if err != nil {
			return err
		}
		if l, ok := m["user:"+v.User]; ok && v.User != "" {
			level, from, found = l, src, true
		} else if l, ok := m["role:"+string(v.Role)]; ok {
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
		level = builtin(v, c, ownerRole)
	}
	return Resolved{Level: Min(level, cp), From: from, Cap: cp, Set: level}, nil
}

// Resolve returns a viewer's level for a collection with its source and cap, for the visibility endpoints.
func (s *Service) Resolve(ctx context.Context, v Viewer, c *calstore.Collection) (Resolved, error) {
	var ownerRole household.Role
	if c.Owner != "" && !isOwner(v, c) {
		r, err := s.roleOf(c.Owner)
		if err != nil {
			return Resolved{}, err
		}
		ownerRole = r
	}
	return s.resolve(v, c, ownerRole)
}

// CollectionLevel returns the viewer's level for the collection.
func (s *Service) CollectionLevel(ctx context.Context, v Viewer, c *calstore.Collection) (Level, error) {
	r, err := s.Resolve(ctx, v, c)
	return r.Level, err
}

// Collections lists the collections of a kind ("" for all) that the viewer sees at busy or above, in pane order: the
// viewer's own, Family, the computed ones, then other people's.
func (s *Service) Collections(ctx context.Context, v Viewer, kind string) ([]View, error) {
	all, err := s.store.Collections(ctx, calstore.CollectionFilter{Kind: kind})
	if err != nil {
		return nil, err
	}
	roles := map[string]household.Role{}
	var groups [4][]View
	for i := range all {
		c := all[i]
		var ownerRole household.Role
		if c.Owner != "" && !isOwner(v, &c) {
			r, ok := roles[c.Owner]
			if !ok {
				if r, err = s.roleOf(c.Owner); err != nil {
					return nil, err
				}
				roles[c.Owner] = r
			}
			ownerRole = r
		}
		res, err := s.resolve(v, &c, ownerRole)
		if err != nil {
			return nil, err
		}
		if res.Level < Busy {
			continue
		}
		g := 3
		switch {
		case isOwner(v, &c):
			g = 0
		case c.Owner == "" && c.Computed == "":
			g = 1
		case c.Owner == "":
			g = 2
		}
		groups[g] = append(groups[g], View{Collection: c, Level: res.Level, ReadOnly: !s.canWrite(v, &c)})
	}
	var out []View
	for _, g := range groups {
		out = append(out, g...)
	}
	return out, nil
}

// leftOut says whether leave-out hides an event with these properties from everyone but its owner.
func leftOut(transp, status, class string) bool {
	return strings.EqualFold(transp, "TRANSPARENT") || strings.EqualFold(status, "TENTATIVE") || isPrivate(class)
}

func isPrivate(class string) bool {
	return strings.EqualFold(class, "PRIVATE") || strings.EqualFold(class, "CONFIDENTIAL")
}

func objectLevel(v Viewer, c *calstore.Collection, collLevel Level, transp, status, class string) Level {
	if isOwner(v, c) || collLevel == Hidden {
		return collLevel
	}
	if c.LeaveOut && leftOut(transp, status, class) {
		return Hidden
	}
	if isPrivate(class) {
		return Min(collLevel, Busy)
	}
	return collLevel
}

// ObjectLevel is the level of one object, from its index: leave-out hides transparent, tentative and private events,
// and without it private and confidential events show as busy. The owner is never limited.
func (s *Service) ObjectLevel(v Viewer, c *calstore.Collection, collLevel Level, ix calstore.Index) Level {
	if c.Kind == "addressbook" {
		return collLevel
	}
	l := objectLevel(v, c, collLevel, ix.Transp, ix.Status, ix.Class)
	if v.Under != nil {
		l = Min(l, objectLevel(*v.Under, c, collLevel, ix.Transp, ix.Status, ix.Class))
	}
	return l
}

// ComponentLevel applies the same tests to one component of an object (an override has its own lines).
func (s *Service) ComponentLevel(v Viewer, c *calstore.Collection, collLevel Level, comp *contentline.Component) Level {
	text := func(name string) string {
		if l := comp.Get(name); l != nil {
			return strings.TrimSpace(l.Value)
		}
		return ""
	}
	l := objectLevel(v, c, collLevel, text("TRANSP"), text("STATUS"), text("CLASS"))
	if v.Under != nil {
		l = Min(l, objectLevel(*v.Under, c, collLevel, text("TRANSP"), text("STATUS"), text("CLASS")))
	}
	return l
}

func (s *Service) canWrite(v Viewer, c *calstore.Collection) bool {
	if c.ReadOnly() || (v.Kind != "user" && v.Kind != "") {
		return false
	}
	if c.Connector != "" && s.connectorReadOnly(c) {
		return false
	}
	if c.Owner != "" {
		return c.Owner == v.User && (v.Role == household.RoleAdult || v.Role == household.RoleKid)
	}
	return v.Role == household.RoleAdult // Family and the Family book
}

// connectorReadOnly says whether the connector that keeps the collection may only read its provider (permission "read"
// or "none" for the collection's kind). It is a primary-key lookup on connected collections only. A connector that
// cannot be read leaves the collection writable: the fault is not the person's to pay for.
func (s *Service) connectorReadOnly(c *calstore.Collection) bool {
	var raw string
	err := s.app.DB().NewQuery("SELECT COALESCE(permissions, '') FROM connectors WHERE id = {:id}").Bind(dbx.Params{"id": c.Connector}).Row(&raw)
	if err != nil || raw == "" {
		return false
	}
	var perms map[string]any
	if json.Unmarshal([]byte(raw), &perms) != nil {
		return false
	}
	key := "calendar"
	if c.Kind == "addressbook" {
		key = "contacts"
	}
	p, _ := perms[key].(string)
	return p == "read" || p == "none"
}

// CanWrite says whether the viewer may add, change or delete objects of the collection: the owner for their own, adults
// for Family and the Family book, nobody for computed collections.
func (s *Service) CanWrite(ctx context.Context, v Viewer, c *calstore.Collection) bool {
	return s.canWrite(v, c)
}

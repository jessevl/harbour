// @file rules.go
// @description Reading and writing visibility rules, per collection and as an owner's defaults; every change raises the rule epoch so phones refetch under the new levels.
// Used by: this package's routes, internal/calendar (collection settings).
//
// Rules are written with SQL in one transaction. The epoch is raised after the commit and after the rule cache is
// cleared, so the realtime message that follows already sees the new levels.
package visibility

import (
	"context"
	"fmt"
	"regexp"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"harbour/internal/calstore"
)

// ViewerRe is the shape of a rule's viewer: a user, a role or the family page.
var ViewerRe = regexp.MustCompile(`^(user:[a-z0-9]{15}|role:(adult|kid)|family-page)$`)

// Rule is one stored rule. Exactly one of Collection and Owner is set; Owner alone is an owner's default.
type Rule struct {
	Collection, Owner, Viewer string
	Level                     Level
}

// RuleChange sets a viewer's level, or removes the rule when Level is nil so that the default applies again.
type RuleChange struct {
	Viewer string
	Level  *Level
}

func selectRules(app core.App, where string, p dbx.Params) ([]Rule, error) {
	var rows []struct {
		Collection string `db:"collection"`
		Owner      string `db:"owner"`
		Viewer     string `db:"viewer"`
		Level      string `db:"level"`
	}
	if err := app.DB().NewQuery("SELECT collection, owner, viewer, level FROM visibility_rules WHERE " + where + " ORDER BY viewer").Bind(p).All(&rows); err != nil {
		return nil, fmt.Errorf("read visibility rules: %w", err)
	}
	out := make([]Rule, 0, len(rows))
	for _, r := range rows {
		l, err := ParseLevel(r.Level)
		if err != nil {
			continue
		}
		out = append(out, Rule{Collection: r.Collection, Owner: r.Owner, Viewer: r.Viewer, Level: l})
	}
	return out, nil
}

// Rules returns the rules of a collection.
func (s *Service) Rules(ctx context.Context, collectionID string) ([]Rule, error) {
	return selectRules(s.app, "collection = {:c}", dbx.Params{"c": collectionID})
}

// OwnerDefaults returns an owner's default rules.
func (s *Service) OwnerDefaults(ctx context.Context, owner string) ([]Rule, error) {
	return selectRules(s.app, "collection = '' AND owner = {:o}", dbx.Params{"o": owner})
}

// apply writes the changes and reports whether any row differs from before.
func (s *Service) apply(collection, owner string, changes []RuleChange) (bool, error) {
	for _, ch := range changes {
		if !ViewerRe.MatchString(ch.Viewer) {
			return false, &calstore.InvalidError{Precondition: "viewer", Message: "unknown viewer " + ch.Viewer}
		}
	}
	changed := false
	err := s.app.RunInTransaction(func(tx core.App) error {
		for _, ch := range changes {
			p := dbx.Params{"c": collection, "o": owner, "v": ch.Viewer}
			cur, err := selectRules(tx, "collection = {:c} AND owner = {:o} AND viewer = {:v}", p)
			if err != nil {
				return err
			}
			switch {
			case ch.Level == nil && len(cur) == 0:
			case ch.Level == nil:
				if _, err := tx.DB().NewQuery("DELETE FROM visibility_rules WHERE collection = {:c} AND owner = {:o} AND viewer = {:v}").Bind(p).Execute(); err != nil {
					return fmt.Errorf("delete visibility rule: %w", err)
				}
				changed = true
			case len(cur) == 1 && cur[0].Level == *ch.Level:
			case len(cur) == 1:
				p["l"], p["now"] = ch.Level.String(), types.NowDateTime().String()
				if _, err := tx.DB().NewQuery("UPDATE visibility_rules SET level = {:l}, updated = {:now} WHERE collection = {:c} AND owner = {:o} AND viewer = {:v}").Bind(p).Execute(); err != nil {
					return fmt.Errorf("update visibility rule: %w", err)
				}
				changed = true
			default:
				p["id"], p["l"], p["now"] = core.GenerateDefaultRandomId(), ch.Level.String(), types.NowDateTime().String()
				if _, err := tx.DB().NewQuery("INSERT INTO visibility_rules (id, collection, owner, viewer, level, created, updated) VALUES ({:id}, {:c}, {:o}, {:v}, {:l}, {:now}, {:now})").Bind(p).Execute(); err != nil {
					return fmt.Errorf("insert visibility rule: %w", err)
				}
				changed = true
			}
		}
		return nil
	})
	s.invalidate()
	return changed, err
}

// SetRules applies the changes to a collection's rules and, when leaveOut is given, to its leave-out setting. It raises
// the collection's rule epoch when anything changed.
func (s *Service) SetRules(ctx context.Context, collectionID string, rules []RuleChange, leaveOut *bool) error {
	cur, err := s.store.Collection(ctx, collectionID)
	if err != nil {
		return err
	}
	changed, err := s.apply(collectionID, "", rules)
	if err != nil {
		return err
	}
	if leaveOut != nil && *leaveOut != cur.LeaveOut {
		// UpdateCollection raises the epoch itself.
		if _, err := s.store.UpdateCollection(ctx, collectionID, calstore.CollectionPatch{LeaveOut: leaveOut}); err != nil {
			return err
		}
		s.invalidate()
		if !changed {
			return nil
		}
	}
	if !changed {
		return nil
	}
	return s.store.BumpRuleEpoch(ctx, collectionID)
}

// SetOwnerDefaults applies the changes to an owner's default rules and raises the epoch of every collection they own.
func (s *Service) SetOwnerDefaults(ctx context.Context, owner string, rules []RuleChange) error {
	changed, err := s.apply("", owner, rules)
	if err != nil || !changed {
		return err
	}
	return s.bumpWhere(ctx, &owner)
}

// bumpWhere raises the epoch of the collections of one owner, or of every collection when owner is nil.
func (s *Service) bumpWhere(ctx context.Context, owner *string) error {
	cols, err := s.store.Collections(ctx, calstore.CollectionFilter{Owner: owner})
	if err != nil {
		return err
	}
	ids := make([]string, len(cols))
	for i, c := range cols {
		ids[i] = c.ID
	}
	sort.Strings(ids)
	return s.store.BumpRuleEpoch(ctx, ids...)
}

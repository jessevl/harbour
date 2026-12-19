// @file collections.go
// @description Collections: lookups, create, update, delete, and the rule epoch that invalidates sync tokens when visibility changes.
// Used by: internal/visibility, internal/calendar, internal/contacts, internal/dav.
package calstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

var slugRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

var (
	kinds      = map[string]bool{"calendar": true, "addressbook": true}
	components = map[string]bool{"VEVENT": true, "VCARD": true}
	sources    = map[string]bool{"local": true, "computed": true, "ics": true, "graph": true, "google": true, "icloud": true, "caldav": true}
)

// CollectionFilter selects collections. A nil Owner matches every owner; a pointer to "" is the family space.
type CollectionFilter struct {
	Owner *string
	Kind  string
}

// CollectionPatch holds the fields UpdateCollection may change; nil leaves one alone.
type CollectionPatch struct {
	Name, Hue, Description, AlarmTimed, AlarmDay *string
	Work, LeaveOut                               *bool
	Order                                        *int
}

func one(rows []collectionRow) (*Collection, error) {
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	c := rows[0].collection()
	return &c, nil
}

func loadCollection(app core.App, id string) (*Collection, error) {
	var rows []collectionRow
	if err := app.DB().NewQuery("SELECT " + collectionCols + " FROM dav_collections WHERE id = {:id}").Bind(dbx.Params{"id": id}).All(&rows); err != nil {
		return nil, fmt.Errorf("load collection %s: %w", id, err)
	}
	return one(rows)
}

// Collection returns a collection by id.
func (s *Store) Collection(ctx context.Context, id string) (*Collection, error) {
	return loadCollection(s.app, id)
}

// CollectionBySlug finds a collection by owner ("" for the family space), kind and slug.
func (s *Store) CollectionBySlug(ctx context.Context, owner, kind, slug string) (*Collection, error) {
	var rows []collectionRow
	err := s.app.DB().NewQuery("SELECT " + collectionCols + " FROM dav_collections WHERE owner = {:o} AND kind = {:k} AND slug = {:s}").
		Bind(dbx.Params{"o": owner, "k": kind, "s": slug}).All(&rows)
	if err != nil {
		return nil, fmt.Errorf("find collection %s: %w", slug, err)
	}
	return one(rows)
}

// Collections lists the collections that match, in pane order.
func (s *Store) Collections(ctx context.Context, f CollectionFilter) ([]Collection, error) {
	q := "SELECT " + collectionCols + " FROM dav_collections WHERE 1 = 1"
	p := dbx.Params{}
	if f.Owner != nil {
		q += " AND owner = {:o}"
		p["o"] = *f.Owner
	}
	if f.Kind != "" {
		q += " AND kind = {:k}"
		p["k"] = f.Kind
	}
	q += " ORDER BY `order`, slug, id"
	var rows []collectionRow
	if err := s.app.DB().NewQuery(q).Bind(p).All(&rows); err != nil {
		return nil, fmt.Errorf("list collections: %w", err)
	}
	out := make([]Collection, len(rows))
	for i, r := range rows {
		out[i] = r.collection()
	}
	return out, nil
}

func checkCollection(c Collection) error {
	switch {
	case !slugRe.MatchString(c.Slug):
		return &InvalidError{Precondition: "slug", Message: "the slug must be lower-case letters, digits and dashes, starting with a letter"}
	case !kinds[c.Kind]:
		return &InvalidError{Precondition: "kind", Message: "unknown kind " + c.Kind}
	case !components[c.Component]:
		return &InvalidError{Precondition: "component", Message: "unknown component " + c.Component}
	case !sources[c.Source]:
		return &InvalidError{Precondition: "source", Message: "unknown source " + c.Source}
	case len(strings.TrimSpace(c.Name)) == 0 || len(c.Name) > 100:
		return &InvalidError{Precondition: "name", Message: "the name must be 1 to 100 characters"}
	case len(c.Description) > 1000:
		return &InvalidError{Precondition: "description", Message: "the description is over 1000 characters"}
	case !ValidAlarm(c.AlarmTimed) || !ValidAlarm(c.AlarmDay):
		return &InvalidError{Precondition: "alarm", Message: "a default reminder is empty or a duration such as -PT15M"}
	}
	return nil
}

// CreateCollection makes a collection. ErrExists means the (owner, kind, slug) is taken.
func (s *Store) CreateCollection(ctx context.Context, c Collection) (*Collection, error) {
	if err := checkCollection(c); err != nil {
		return nil, err
	}
	if _, err := s.CollectionBySlug(ctx, c.Owner, c.Kind, c.Slug); err == nil {
		return nil, ErrExists
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	c.ID = core.GenerateDefaultRandomId()
	now := types.NowDateTime().String()
	_, err := s.app.DB().NewQuery("INSERT INTO dav_collections (id, owner, kind, component, slug, name, hue, description, source, computed, connector, remote, work, leaveOut, `order`, modseq, purgedModseq, ruleEpoch, created, updated) " +
		"VALUES ({:id}, {:owner}, {:kind}, {:component}, {:slug}, {:name}, {:hue}, {:description}, {:source}, {:computed}, {:connector}, {:remote}, {:work}, {:leaveOut}, {:order}, 0, 0, 0, {:now}, {:now})").
		Bind(dbx.Params{
			"id": c.ID, "owner": c.Owner, "kind": c.Kind, "component": c.Component, "slug": c.Slug, "name": c.Name, "hue": c.Hue,
			"description": c.Description, "source": c.Source, "computed": c.Computed, "connector": c.Connector, "remote": c.Remote, "work": c.Work, "leaveOut": c.LeaveOut, "order": c.Order, "now": now,
		}).Execute()
	if err != nil {
		return nil, fmt.Errorf("create collection %s: %w", c.Slug, err)
	}
	return s.Collection(ctx, c.ID)
}

// UpdateCollection applies the patch. A change of `work` or `leaveOut` raises the rule epoch, because it alters what
// viewers see without any write to an object.
func (s *Store) UpdateCollection(ctx context.Context, id string, patch CollectionPatch) (*Collection, error) {
	var events []event
	err := s.app.RunInTransaction(func(tx core.App) error {
		cur, err := loadCollection(tx, id)
		if err != nil {
			return err
		}
		next := *cur
		if patch.Name != nil {
			next.Name = *patch.Name
		}
		if patch.Hue != nil {
			next.Hue = *patch.Hue
		}
		if patch.Description != nil {
			next.Description = *patch.Description
		}
		if patch.AlarmTimed != nil {
			next.AlarmTimed = *patch.AlarmTimed
		}
		if patch.AlarmDay != nil {
			next.AlarmDay = *patch.AlarmDay
		}
		if patch.Work != nil {
			next.Work = *patch.Work
		}
		if patch.LeaveOut != nil {
			next.LeaveOut = *patch.LeaveOut
		}
		if patch.Order != nil {
			next.Order = *patch.Order
		}
		if err := checkCollection(next); err != nil {
			return err
		}
		epoch := cur.RuleEpoch
		if next.Work != cur.Work || next.LeaveOut != cur.LeaveOut {
			epoch++
		}
		_, err = tx.DB().NewQuery("UPDATE dav_collections SET name = {:name}, hue = {:hue}, description = {:description}, alarmTimed = {:alarmTimed}, alarmDay = {:alarmDay}, work = {:work}, leaveOut = {:leaveOut}, " +
			"`order` = {:order}, ruleEpoch = {:epoch}, updated = {:now} WHERE id = {:id}").
			Bind(dbx.Params{"id": id, "name": next.Name, "hue": next.Hue, "description": next.Description, "alarmTimed": next.AlarmTimed, "alarmDay": next.AlarmDay, "work": next.Work, "leaveOut": next.LeaveOut,
				"order": next.Order, "epoch": epoch, "now": types.NowDateTime().String()}).Execute()
		if err != nil {
			return fmt.Errorf("update collection %s: %w", id, err)
		}
		if epoch != cur.RuleEpoch {
			events = append(events, event{collection: id, rules: true, ruleEpoch: epoch})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.notify(events)
	return s.Collection(ctx, id)
}

// HandOver gives a collection to another owner under the name "<from> (kept)" (the suite's data=keep). The slug
// gets a suffix so it cannot clash with the heir's own, and the rule epoch rises so phones refetch what they see.
func (s *Store) HandOver(ctx context.Context, id, newOwner, from string) error {
	who := []rune(strings.TrimSpace(from))
	if len(who) > 90 {
		who = who[:90]
	}
	name := string(who) + " (kept)"
	if _, err := s.app.DB().NewQuery("UPDATE dav_collections SET owner = {:owner}, name = {:name}, slug = slug || '-kept-' || substr(id, 1, 6), `order` = 90, updated = {:now} WHERE id = {:id}").
		Bind(dbx.Params{"id": id, "owner": newOwner, "name": name, "now": types.NowDateTime().String()}).Execute(); err != nil {
		return fmt.Errorf("hand over collection %s: %w", id, err)
	}
	return s.BumpRuleEpoch(ctx, id)
}

// BumpRuleEpoch raises the rule epoch of collections, so sync tokens issued before become invalid and phones refetch.
func (s *Store) BumpRuleEpoch(ctx context.Context, collectionIDs ...string) error {
	if len(collectionIDs) == 0 {
		return nil
	}
	var events []event
	err := s.app.RunInTransaction(func(tx core.App) error {
		for _, id := range collectionIDs {
			var epoch int64
			err := tx.DB().NewQuery("UPDATE dav_collections SET ruleEpoch = ruleEpoch + 1 WHERE id = {:id} RETURNING ruleEpoch").Bind(dbx.Params{"id": id}).Row(&epoch)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("bump rule epoch of %s: %w", id, err)
			}
			events = append(events, event{collection: id, rules: true, ruleEpoch: epoch})
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.notify(events)
	return nil
}

// DeleteCollection deletes a collection with its objects, tombstones, folders, keys, preferences and kept deleted events.
func (s *Store) DeleteCollection(ctx context.Context, id string) error {
	return s.app.RunInTransaction(func(tx core.App) error {
		if _, err := loadCollection(tx, id); err != nil {
			return err
		}
		stmts := []string{
			"DELETE FROM dav_contact_keys WHERE collection = {:id}",
			"DELETE FROM dav_objects WHERE collection = {:id}",
			"DELETE FROM contact_folders WHERE book = {:id}",
			"DELETE FROM dav_collection_prefs WHERE collection = {:id}",
		}
		if tableExists(tx, "visibility_rules") {
			stmts = append(stmts, "DELETE FROM visibility_rules WHERE collection = {:id}")
		}
		if tableExists(tx, "deleted_objects") {
			stmts = append(stmts, "DELETE FROM deleted_objects WHERE collection = {:id}") // Recently deleted: nothing to restore into
		}
		stmts = append(stmts, "DELETE FROM dav_collections WHERE id = {:id}")
		for _, q := range stmts {
			if _, err := tx.DB().NewQuery(q).Bind(dbx.Params{"id": id}).Execute(); err != nil {
				return fmt.Errorf("delete collection %s: %w", id, err)
			}
		}
		return nil
	})
}

func tableExists(app core.App, name string) bool {
	var n int
	err := app.DB().NewQuery("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = {:n}").Bind(dbx.Params{"n": name}).Row(&n)
	return err == nil && n == 1
}

var alarmRe = regexp.MustCompile(`^[-+]?P(?:\d+W|(?:\d+D)?(?:T(?:\d+H)?(?:\d+M)?(?:\d+S)?)?)$`)

// ValidAlarm reports whether s is a default reminder: empty (none) or an iCalendar duration, which a VALARM's TRIGGER takes.
func ValidAlarm(s string) bool {
	return s == "" || (alarmRe.MatchString(s) && !strings.HasSuffix(s, "P") && !strings.HasSuffix(s, "T"))
}

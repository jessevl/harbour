// @file objects.go
// @description Reading objects: by href, id and UID, listings, time windows, changes since a modseq, birthdays, places, contact keys and search.
// Used by: internal/dav, internal/calendar, internal/contacts, internal/visibility.
package calstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func rowByHref(app core.App, collectionID, href string) (*objectRow, error) {
	var rows []objectRow
	if err := app.DB().NewQuery(qHref(objectCols("", true))).Bind(dbx.Params{"c": collectionID, "h": href}).All(&rows); err != nil {
		return nil, fmt.Errorf("read %s: %w", href, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func rowByID(app core.App, id string) (*objectRow, error) {
	var rows []objectRow
	if err := app.DB().NewQuery("SELECT " + objectCols("", true) + " FROM dav_objects WHERE id = {:id}").Bind(dbx.Params{"id": id}).All(&rows); err != nil {
		return nil, fmt.Errorf("read object %s: %w", id, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func objects(rows []objectRow) []Object {
	out := make([]Object, len(rows))
	for i, r := range rows {
		out[i] = r.object()
	}
	return out
}

// Object returns the live object at (collection, href); a tombstone is ErrNotFound.
func (s *Store) Object(ctx context.Context, collectionID, href string) (*Object, error) {
	r, err := rowByHref(s.app, collectionID, href)
	if err != nil {
		return nil, err
	}
	if r == nil || r.DeletedAt != "" {
		return nil, ErrNotFound
	}
	o := r.object()
	return &o, nil
}

// ObjectByID returns a live object by id.
func (s *Store) ObjectByID(ctx context.Context, id string) (*Object, error) {
	r, err := rowByID(s.app, id)
	if err != nil {
		return nil, err
	}
	if r == nil || r.DeletedAt != "" {
		return nil, ErrNotFound
	}
	o := r.object()
	return &o, nil
}

// ObjectByUID returns the live object of a collection with that UID.
func (s *Store) ObjectByUID(ctx context.Context, collectionID, uid string) (*Object, error) {
	var rows []objectRow
	if err := s.app.DB().NewQuery(qUIDLive(objectCols("", true))).Bind(dbx.Params{"c": collectionID, "u": uid}).All(&rows); err != nil {
		return nil, fmt.Errorf("read uid %s: %w", uid, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	o := rows[0].object()
	return &o, nil
}

// ObjectsByUID returns the live objects with that UID across collections (places, merges).
func (s *Store) ObjectsByUID(ctx context.Context, uid string) ([]Object, error) {
	var rows []objectRow
	if err := s.app.DB().NewQuery(qByUID(objectCols("", true))).Bind(dbx.Params{"u": uid}).All(&rows); err != nil {
		return nil, fmt.Errorf("read uid %s: %w", uid, err)
	}
	return objects(rows), nil
}

// List returns the live objects of a collection, by href. Without data the text is left out.
func (s *Store) List(ctx context.Context, collectionID string, withData bool) ([]Object, error) {
	var rows []objectRow
	q := "SELECT " + objectCols("", withData) + " FROM dav_objects WHERE collection = {:c} AND deletedAt = '' ORDER BY href"
	if err := s.app.DB().NewQuery(q).Bind(dbx.Params{"c": collectionID}).All(&rows); err != nil {
		return nil, fmt.Errorf("list %s: %w", collectionID, err)
	}
	return objects(rows), nil
}

// Window returns the live objects of the collections whose span [rangeStart, rangeEnd) overlaps [from, to), with
// their text. The span is a superset of the instances, so callers expand and filter.
func (s *Store) Window(ctx context.Context, collectionIDs []string, from, to time.Time) ([]Object, error) {
	if len(collectionIDs) == 0 {
		return nil, nil
	}
	p := bindList(dbx.Params{"from": fmtTime(from), "to": fmtTime(to)}, "c", collectionIDs)
	var rows []objectRow
	if err := s.app.DB().NewQuery(qWindow(objectCols("", true), len(collectionIDs))).Bind(p).All(&rows); err != nil {
		return nil, fmt.Errorf("window: %w", err)
	}
	return objects(rows), nil
}

// Birthdays returns the live cards whose birthday falls between two "MM-DD" values (inclusive).
func (s *Store) Birthdays(ctx context.Context, fromMD, toMD string) ([]Object, error) {
	var rows []objectRow
	if err := s.app.DB().NewQuery(qBirthdays(objectCols("", true))).Bind(dbx.Params{"a": fromMD, "b": toMD}).All(&rows); err != nil {
		return nil, fmt.Errorf("birthdays: %w", err)
	}
	return objects(rows), nil
}

// ByPlace returns the live events whose X-HARBOUR-PLACE is the given card or home UID.
func (s *Store) ByPlace(ctx context.Context, place string) ([]Object, error) {
	var rows []objectRow
	if err := s.app.DB().NewQuery(qPlace(objectCols("", true))).Bind(dbx.Params{"p": place}).All(&rows); err != nil {
		return nil, fmt.Errorf("by place: %w", err)
	}
	return objects(rows), nil
}

// BySource returns the live events made from any of the given messages: their X-HARBOUR-SOURCE is one of the bare
// Message-IDs (ical.BareMessageID). Nothing is asked for an empty list.
func (s *Store) BySource(ctx context.Context, messageIDs []string) ([]Object, error) {
	if len(messageIDs) == 0 {
		return nil, nil
	}
	var rows []objectRow
	if err := s.app.DB().NewQuery(qBySource(objectCols("", true), len(messageIDs))).Bind(bindList(dbx.Params{}, "m", messageIDs)).All(&rows); err != nil {
		return nil, fmt.Errorf("by source: %w", err)
	}
	return objects(rows), nil
}

// FolderCount counts the live cards in a folder.
func (s *Store) FolderCount(ctx context.Context, folderID string) (int, error) {
	var n int
	if err := s.app.DB().NewQuery(qFolderCount).Bind(dbx.Params{"f": folderID}).Row(&n); err != nil {
		return 0, fmt.Errorf("count folder %s: %w", folderID, err)
	}
	return n, nil
}

// KeyHit is a card that has an email or phone key.
type KeyHit struct{ Object, Collection, Kind string }

// ByKey finds the cards with a normalised email address or phone number.
func (s *Store) ByKey(ctx context.Context, value string) ([]KeyHit, error) {
	var rows []struct {
		Object     string `db:"object"`
		Collection string `db:"collection"`
		Kind       string `db:"kind"`
	}
	if err := s.app.DB().NewQuery(qKeysByValue).Bind(dbx.Params{"v": value}).All(&rows); err != nil {
		return nil, fmt.Errorf("keys %s: %w", value, err)
	}
	out := make([]KeyHit, len(rows))
	for i, r := range rows {
		out[i] = KeyHit{Object: r.Object, Collection: r.Collection, Kind: r.Kind}
	}
	return out, nil
}

// Changes returns the objects of a collection (tombstones included) whose modseq is above since, in modseq order,
// at most limit of them. last is the modseq of the last object returned (since when there are none); more says there
// are further changes.
func (s *Store) Changes(ctx context.Context, collectionID string, since int64, limit int) (objs []Object, last int64, more bool, err error) {
	if limit <= 0 {
		limit = 1000
	}
	var rows []objectRow
	q := qChanges(objectCols("", true))
	if err = s.app.DB().NewQuery(q).Bind(dbx.Params{"c": collectionID, "since": since, "limit": limit + 1}).All(&rows); err != nil {
		return nil, since, false, fmt.Errorf("changes of %s: %w", collectionID, err)
	}
	if len(rows) > limit {
		rows, more = rows[:limit], true
	}
	last = since
	if n := len(rows); n > 0 {
		last = rows[n-1].Modseq
	}
	return objects(rows), last, more, nil
}

var tokenRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

// ftsQuery turns what a person typed into an FTS5 expression: every word is a prefix, all must match.
func ftsQuery(q string) string {
	words := tokenRe.FindAllString(q, -1)
	parts := make([]string, 0, len(words))
	for _, w := range words {
		parts = append(parts, `"`+strings.ReplaceAll(w, `"`, "")+`"*`)
	}
	return strings.Join(parts, " ")
}

// Search finds live objects of the collections by words in their summary, location, notes and names (cards), best
// match first. The caller redacts what the viewer may not see.
func (s *Store) Search(ctx context.Context, collectionIDs []string, q string, limit int) ([]Object, error) {
	return s.SearchBetween(ctx, collectionIDs, q, limit, time.Time{}, time.Time{})
}

// SearchBetween is Search for the objects with something in [from, to): their span overlaps it. A zero from or to
// leaves that side open. A repeating object with no end has an unbounded span, so it matches any later window.
func (s *Store) SearchBetween(ctx context.Context, collectionIDs []string, q string, limit int, from, to time.Time) ([]Object, error) {
	match := ftsQuery(q)
	if match == "" || len(collectionIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	p := bindList(dbx.Params{"q": match, "limit": limit}, "c", collectionIDs)
	ranged := !from.IsZero() || !to.IsZero()
	if ranged {
		if from.IsZero() {
			from = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
		}
		if to.IsZero() {
			to = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
		}
		p["from"], p["to"] = fmtTime(from), fmtTime(to)
	}
	var rows []objectRow
	if err := s.app.DB().NewQuery(qSearch(objectCols("o.", true), len(collectionIDs), ranged)).Bind(p).All(&rows); err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	return objects(rows), nil
}

// ReindexSearch rebuilds the full-text index from the live rows. Needed only after something renumbered the rowids
// (a VACUUM of a table without an integer primary key).
func (s *Store) ReindexSearch(ctx context.Context) error {
	return s.app.RunInTransaction(func(tx core.App) error {
		if _, err := tx.DB().NewQuery("INSERT INTO dav_objects_fts(dav_objects_fts) VALUES('delete-all')").Execute(); err != nil {
			return fmt.Errorf("clear the search index: %w", err)
		}
		_, err := tx.DB().NewQuery("INSERT INTO dav_objects_fts(rowid, summary, location, notes, names) SELECT rowid, summary, location, notes, fn FROM dav_objects WHERE deletedAt = ''").Execute()
		if err != nil {
			return fmt.Errorf("rebuild the search index: %w", err)
		}
		return nil
	})
}

// SetFolder files a card in a folder ("" for none). It raises the modseq so the apps see it, and leaves the ETag and
// the text alone, so phones fetch nothing.
func (s *Store) SetFolder(ctx context.Context, objectID, folderID string) error {
	var events []event
	err := s.app.RunInTransaction(func(tx core.App) error {
		r, err := rowByID(tx, objectID)
		if err != nil {
			return err
		}
		if r == nil || r.DeletedAt != "" {
			return ErrNotFound
		}
		if err := checkFolder(tx, r.Collection, folderID); err != nil {
			return err
		}
		modseq, err := nextModseq(tx, r.Collection)
		if err != nil {
			return err
		}
		_, err = tx.DB().NewQuery("UPDATE dav_objects SET folder = {:f}, modseq = {:m}, updated = {:now} WHERE id = {:id}").
			Bind(dbx.Params{"f": folderID, "m": modseq, "now": fmtTime(time.Now()), "id": objectID}).Execute()
		if err != nil {
			return fmt.Errorf("set folder: %w", err)
		}
		events = append(events, event{collection: r.Collection, modseq: modseq, changed: []string{objectID}})
		return nil
	})
	if err != nil {
		return err
	}
	s.notify(events)
	return nil
}

// checkFolder makes sure a folder belongs to the book.
func checkFolder(app core.App, book, folderID string) error {
	if folderID == "" {
		return nil
	}
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM contact_folders WHERE id = {:f} AND book = {:b}").Bind(dbx.Params{"f": folderID, "b": book}).Row(&n); err != nil {
		return fmt.Errorf("check folder: %w", err)
	}
	if n == 0 {
		return &InvalidError{Precondition: "folder", Message: "the folder is not in this book"}
	}
	return nil
}

// nextModseq raises the collection's modseq by one and returns the new value. Inside a transaction this is the only
// writer of the counter, so the values a collection hands out are strictly increasing.
func nextModseq(app core.App, collectionID string) (int64, error) {
	var m int64
	err := app.DB().NewQuery("UPDATE dav_collections SET modseq = modseq + 1 WHERE id = {:id} RETURNING modseq").Bind(dbx.Params{"id": collectionID}).Row(&m)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("raise modseq of %s: %w", collectionID, err)
	}
	return m, nil
}

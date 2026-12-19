// @file deleted.go
// @description Recently deleted: the kept copy of an event a person deleted, its listing, Restore (the same UID and text back in the same calendar as a new write), Forget and the 30-day purge.
// Used by: internal/calendar (the API and Undo, the dav-purge job), internal/dav (DELETE from a phone).
//
// The copy lives in deleted_objects, written in the delete's own transaction, so a delete never loses the text it
// removed. Only DeleteKeeping keeps one: the calendar API and DAV call it for a person's delete; the care plan's own
// writes, a connector's pull, a Move and the store's internal clean-ups call Delete and keep nothing. A copy is kept only
// for an event (a VEVENT collection) that is not one of the care plan's drop-offs and pick-ups, which care owns.
package calstore

import (
	"context"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/contentline"
	"harbour/internal/props"
)

// KeepDeleted is how long a deleted event can be restored.
const KeepDeleted = 30 * 24 * time.Hour

// Deleter says who deleted an object and through what ("api" for the app, "dav" for a phone).
type Deleter struct{ Person, Via string }

// Deleted is a kept copy of a deleted event: its last stored text and where it was.
type Deleted struct {
	ID, Object, Collection, Href, UID string
	Data                              []byte
	DeletedBy, Via                    string
	DeletedAt                         time.Time
}

type deletedRow struct {
	ID         string `db:"id"`
	Object     string `db:"object"`
	Collection string `db:"collection"`
	Href       string `db:"href"`
	UID        string `db:"uid"`
	Data       string `db:"data"`
	DeletedBy  string `db:"deletedBy"`
	Via        string `db:"via"`
	DeletedAt  string `db:"deletedAt"`
}

func (r deletedRow) deleted() Deleted {
	return Deleted{ID: r.ID, Object: r.Object, Collection: r.Collection, Href: r.Href, UID: r.UID, Data: []byte(r.Data),
		DeletedBy: r.DeletedBy, Via: r.Via, DeletedAt: parseTime(r.DeletedAt)}
}

// DeleteKeeping is Delete for a person's delete: an event's last text is kept in Recently deleted for KeepDeleted. A
// live-only connector calendar keeps no rows, so its deletes go to the provider and keep nothing.
func (s *Store) DeleteKeeping(ctx context.Context, collectionID, href, ifMatch string, by Deleter) error {
	if handled, err := s.deleteRemote(ctx, collectionID, href, ifMatch); handled {
		return err
	}
	var events []event
	err := s.app.RunInTransaction(func(tx core.App) error {
		var err error
		events, err = s.deleteTx(tx, collectionID, href, ifMatch, false, &by)
		return err
	})
	if err != nil {
		return err
	}
	s.notify(events)
	return nil
}

// keepable says whether a delete of the row keeps a copy: an event with text that the care plan did not write.
func keepable(c *Collection, r *objectRow) bool {
	if c.Component != "VEVENT" || r.Data == "" {
		return false
	}
	root, err := contentline.Parse([]byte(r.Data))
	if err != nil {
		return true // kept as stored: Restore writes it back only if it is valid
	}
	for _, ch := range root.Children {
		if ch.Name == "VEVENT" && ch.Get(props.PropCarePlan) != nil {
			return false
		}
	}
	return true
}

func keepCopy(tx core.App, r *objectRow, by Deleter) error {
	_, err := tx.DB().NewQuery("INSERT INTO deleted_objects (id, object, collection, href, uid, data, deletedBy, via, deletedAt) " +
		"VALUES ({:id}, {:o}, {:c}, {:h}, {:u}, {:d}, {:by}, {:via}, {:at})").Bind(dbx.Params{
		"id": core.GenerateDefaultRandomId(), "o": r.ID, "c": r.Collection, "h": r.Href, "u": r.UID, "d": r.Data,
		"by": by.Person, "via": by.Via, "at": fmtTime(time.Now()),
	}).Execute()
	if err != nil {
		return fmt.Errorf("keep %s: %w", r.Href, err)
	}
	return nil
}

// DeletedIn lists the kept copies of the collections deleted since then, newest first, at most limit.
func (s *Store) DeletedIn(ctx context.Context, collectionIDs []string, since time.Time, limit int) ([]Deleted, error) {
	if len(collectionIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}
	var rows []deletedRow
	p := bindList(dbx.Params{"since": fmtTime(since), "limit": limit}, "c", collectionIDs)
	if err := s.app.DB().NewQuery(qDeletedIn(len(collectionIDs))).Bind(p).All(&rows); err != nil {
		return nil, fmt.Errorf("recently deleted: %w", err)
	}
	out := make([]Deleted, len(rows))
	for i, r := range rows {
		out[i] = r.deleted()
	}
	return out, nil
}

func deletedByID(app core.App, id string) (*Deleted, error) {
	var rows []deletedRow
	if err := app.DB().NewQuery(qDeletedByID).Bind(dbx.Params{"id": id}).All(&rows); err != nil {
		return nil, fmt.Errorf("read deleted %s: %w", id, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	d := rows[0].deleted()
	return &d, nil
}

// DeletedByID returns one kept copy.
func (s *Store) DeletedByID(ctx context.Context, id string) (*Deleted, error) {
	return deletedByID(s.app, id)
}

// LastDeletedOf returns the newest kept copy of an object (by its dav_objects id): what Undo of its delete restores.
func (s *Store) LastDeletedOf(ctx context.Context, objectID string) (*Deleted, error) {
	var rows []deletedRow
	if err := s.app.DB().NewQuery(qDeletedOfObject).Bind(dbx.Params{"o": objectID}).All(&rows); err != nil {
		return nil, fmt.Errorf("read deleted of %s: %w", objectID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	d := rows[0].deleted()
	return &d, nil
}

// Restore writes a kept copy back into its collection as a new write: the same UID and text (after fn, which may touch
// it, and the rewriters), at its old href when that is free and at a new one otherwise, so the ETag and modseq move,
// phones fetch it on their next sync and a connector pushes it again. The copy is removed in the same transaction. An
// object with the UID already live in the collection is ErrExists; a collection that is gone is ErrNotFound.
func (s *Store) Restore(ctx context.Context, id string, fn func(root *contentline.Component) error, o PutOptions) (*PutResult, error) {
	var (
		res    *PutResult
		events []event
	)
	err := s.app.RunInTransaction(func(tx core.App) error {
		d, err := deletedByID(tx, id)
		if err != nil {
			return err
		}
		var live []objectRow
		if err := tx.DB().NewQuery(qUIDLive(objectCols("", false))).Bind(dbx.Params{"c": d.Collection, "u": d.UID}).All(&live); err != nil {
			return fmt.Errorf("check uid %s: %w", d.UID, err)
		}
		if len(live) > 0 {
			return ErrExists
		}
		href := d.Href
		if r, err := rowByHref(tx, d.Collection, href); err != nil {
			return err
		} else if r != nil && r.DeletedAt == "" {
			href = core.GenerateDefaultRandomId() + ".ics"
		}
		root, err := contentline.Parse(d.Data)
		if err != nil {
			return &InvalidError{Precondition: "valid-calendar-data", Message: err.Error()}
		}
		if fn != nil {
			if err := fn(root); err != nil {
				return err
			}
		}
		o.IfMatch, o.IfNoneMatch = "", ""
		if res, events, err = s.putTx(ctx, tx, d.Collection, href, root.Bytes(), o); err != nil {
			return err
		}
		if _, err := tx.DB().NewQuery("DELETE FROM deleted_objects WHERE id = {:id}").Bind(dbx.Params{"id": id}).Execute(); err != nil {
			return fmt.Errorf("forget restored %s: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.notify(events)
	return res, nil
}

// ForgetDeleted removes a kept copy for good (Delete for good). A missing one is ErrNotFound.
func (s *Store) ForgetDeleted(ctx context.Context, id string) error {
	res, err := s.app.DB().NewQuery("DELETE FROM deleted_objects WHERE id = {:id}").Bind(dbx.Params{"id": id}).Execute()
	if err != nil {
		return fmt.Errorf("forget deleted %s: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// PurgeDeleted removes the kept copies older than olderThan, and those whose collection is gone, for the daily
// dav-purge job. It returns the number of copies removed.
func (s *Store) PurgeDeleted(ctx context.Context, olderThan time.Duration) (int, error) {
	res, err := s.app.DB().NewQuery(qPurgeDeleted).Bind(dbx.Params{"t": fmtTime(time.Now().Add(-olderThan))}).Execute()
	if err != nil {
		return 0, fmt.Errorf("purge deleted: %w", err)
	}
	n, _ := res.RowsAffected()
	orphans, err := s.app.DB().NewQuery("DELETE FROM deleted_objects WHERE collection NOT IN (SELECT id FROM dav_collections)").Execute()
	if err != nil {
		return int(n), fmt.Errorf("purge deleted of gone calendars: %w", err)
	}
	m, _ := orphans.RowsAffected()
	return int(n + m), nil
}

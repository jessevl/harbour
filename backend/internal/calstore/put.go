// @file put.go
// @description Writing objects: Put, Edit, Delete and Move, each one transaction that keeps the text, the index columns, the ETag, the contact keys and the collection's modseq consistent.
// Used by: internal/dav (PUT, DELETE, MOVE), internal/calendar, internal/contacts, jobs.
//
// A Put follows these invariants: read the row at (collection, href); check If-Match and
// If-None-Match; normalise line endings and parse; validate; carry over Harbour's properties for DAV writes; run the
// rewriters; check the UID; return Unchanged when the bytes equal the stored ones; read the index; raise the modseq;
// write the row; announce after the commit. The transaction is the one writer of dav_collections.modseq, which is
// why the values a collection hands out are strictly increasing under concurrent writers.
package calstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore/ical"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
)

// MaxObjectSize is the largest object text the store keeps (dav.md: C:max-resource-size).
const MaxObjectSize = 1 << 20

// ETagOf is the ETag of a text: the quoted hex SHA-256.
func ETagOf(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

// etagMatch compares an If-Match or If-None-Match header value (a comma-separated list, weak marks allowed) with an ETag.
func etagMatch(header, etag string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimPrefix(strings.TrimSpace(part), "W/")
		if part == "*" || part == etag {
			return true
		}
	}
	return false
}

// Put stores the object at (collection, href). See PutOptions and PutResult.
func (s *Store) Put(ctx context.Context, collectionID, href string, data []byte, o PutOptions) (*PutResult, error) {
	if res, handled, err := s.putRemote(ctx, collectionID, href, data, o); handled {
		return res, err
	}
	var (
		res    *PutResult
		events []event
	)
	err := s.app.RunInTransaction(func(tx core.App) error {
		var err error
		res, events, err = s.putTx(ctx, tx, collectionID, href, data, o)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.notify(events)
	return res, nil
}

// Edit reads an object, lets fn change its tree, and stores the result as one write. fn runs inside the transaction:
// it must not call the store. An ifMatch that is not the object's ETag is ErrPrecondition.
func (s *Store) Edit(ctx context.Context, objectID, ifMatch string, fn func(root *contentline.Component) error, o PutOptions) (*PutResult, error) {
	var (
		res    *PutResult
		events []event
	)
	err := s.app.RunInTransaction(func(tx core.App) error {
		r, err := rowByID(tx, objectID)
		if err != nil {
			return err
		}
		if r == nil || r.DeletedAt != "" {
			return ErrNotFound
		}
		if ifMatch != "" && !etagMatch(ifMatch, r.ETag) {
			return ErrPrecondition
		}
		root, err := contentline.Parse([]byte(r.Data))
		if err != nil {
			return fmt.Errorf("parse stored object %s: %w", r.Href, err)
		}
		if err := fn(root); err != nil {
			return err
		}
		o.IfMatch, o.IfNoneMatch = "", ""
		res, events, err = s.putTx(ctx, tx, r.Collection, r.Href, root.Bytes(), o)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.notify(events)
	return res, nil
}

func (s *Store) putTx(ctx context.Context, tx core.App, collectionID, href string, data []byte, o PutOptions) (*PutResult, []event, error) {
	coll, err := loadCollection(tx, collectionID)
	if err != nil {
		return nil, nil, err
	}
	if coll.Source == "computed" || (coll.ReadOnly() && !(o.Via == "connector" && coll.Source == "ics")) { // computed rows are never stored; a live-only write is the remote's (remote.go)
		return nil, nil, ErrReadOnly
	}
	if href == "" || len(href) > 255 || strings.ContainsAny(href, "/\r\n") {
		return nil, nil, &InvalidError{Precondition: "valid-resource-name", Message: "bad object name"}
	}
	if len(data) > MaxObjectSize {
		return nil, nil, &InvalidError{Precondition: "max-resource-size", Message: "the object is over 1 MiB"}
	}
	existing, err := rowByHref(tx, collectionID, href)
	if err != nil {
		return nil, nil, err
	}
	live := existing != nil && existing.DeletedAt == ""
	if o.IfNoneMatch != "" && live && etagMatch(o.IfNoneMatch, existing.ETag) {
		return nil, nil, ErrPrecondition
	}
	if o.IfMatch != "" && (!live || !etagMatch(o.IfMatch, existing.ETag)) {
		return nil, nil, ErrPrecondition
	}

	card := coll.Component == "VCARD"
	invalidPre := "valid-calendar-data"
	if card {
		invalidPre = "valid-address-data"
	}
	norm := contentline.Normalize(data)
	root, err := contentline.Parse(norm)
	if err != nil {
		return nil, nil, &InvalidError{Precondition: invalidPre, Message: err.Error()}
	}
	if card {
		err = vcard.Validate(root)
	} else {
		err = ical.Validate(root, coll.Component)
	}
	if err != nil {
		return nil, nil, mapInvalid(err)
	}
	var uid string
	if card {
		uid = vcard.UID(root)
	} else {
		uid = ical.UID(root)
	}

	if live {
		if !sameUID(uid, existing.UID) {
			return nil, nil, &InvalidError{Precondition: "valid-calendar-object-resource", Message: "a UID never changes"}
		}
		if o.Via == "dav" || o.Via == "connector" {
			if prev, err := contentline.Parse([]byte(existing.Data)); err == nil {
				if card {
					vcard.CarryOver(prev, root)
				} else {
					ical.CarryOver(prev, root)
				}
			}
		}
	}
	if !card {
		for _, rw := range s.rewritersCopy() {
			if _, err := rw(ctx, coll, root); err != nil {
				return nil, nil, fmt.Errorf("rewrite %s: %w", href, err)
			}
		}
	}
	if err := root.Check(); err != nil {
		return nil, nil, &InvalidError{Precondition: invalidPre, Message: err.Error()}
	}
	final := root.Bytes()
	if len(final) > MaxObjectSize {
		return nil, nil, &InvalidError{Precondition: "max-resource-size", Message: "the object is over 1 MiB"}
	}
	rewritten := !bytes.Equal(final, data)

	folder := ""
	if live {
		folder = existing.Folder
	}
	if o.Folder != nil {
		if err := checkFolder(tx, collectionID, *o.Folder); err != nil {
			return nil, nil, err
		}
		folder = *o.Folder
	}
	if live && bytes.Equal(final, []byte(existing.Data)) && folder == existing.Folder {
		obj := existing.object()
		return &PutResult{Object: &obj, Rewritten: rewritten, Unchanged: true}, nil, nil
	}

	var other string
	err = tx.DB().NewQuery("SELECT href FROM dav_objects WHERE collection = {:c} AND uid = {:u} AND deletedAt = '' AND href != {:h}").
		Bind(dbx.Params{"c": collectionID, "u": uid, "h": href}).Row(&other)
	if err == nil {
		return nil, nil, &UIDConflictError{Href: other}
	}
	if !isNoRows(err) {
		return nil, nil, fmt.Errorf("check uid of %s: %w", href, err)
	}

	display, region := s.household(tx)
	var ix Index
	if card {
		ix, err = vcard.ReadIndex(root, region)
	} else {
		ix, err = ical.ReadIndex(root, display)
	}
	if err != nil {
		return nil, nil, mapInvalid(err)
	}

	modseq, err := nextModseq(tx, collectionID)
	if err != nil {
		return nil, nil, err
	}
	now := fmtTime(time.Now())
	p := indexParams(ix)
	p["c"], p["h"], p["u"], p["comp"] = collectionID, href, uid, coll.Component
	p["data"], p["etag"], p["size"], p["m"], p["folder"], p["now"] = string(final), ETagOf(final), len(final), modseq, folder, now

	var id string
	created := !live
	if existing != nil {
		id = existing.ID
		p["id"] = id
		_, err = tx.DB().NewQuery("UPDATE dav_objects SET uid = {:u}, component = {:comp}, data = {:data}, etag = {:etag}, size = {:size}, modseq = {:m}, " +
			"deletedAt = '', folder = {:folder}, updated = {:now}, " + indexSet + " WHERE id = {:id}").Bind(p).Execute()
	} else {
		id = core.GenerateDefaultRandomId()
		p["id"] = id
		_, err = tx.DB().NewQuery("INSERT INTO dav_objects (id, collection, href, uid, component, data, etag, size, modseq, deletedAt, folder, created, updated, " + indexInsertCols +
			") VALUES ({:id}, {:c}, {:h}, {:u}, {:comp}, {:data}, {:etag}, {:size}, {:m}, '', {:folder}, {:now}, {:now}, " + indexInsertVals + ")").Bind(p).Execute()
	}
	if err != nil {
		return nil, nil, fmt.Errorf("write %s: %w", href, err)
	}
	if err := writeKeys(tx, id, collectionID, ix.Keys); err != nil {
		return nil, nil, err
	}

	r, err := rowByID(tx, id)
	if err != nil || r == nil {
		return nil, nil, fmt.Errorf("read back %s: %v", href, err)
	}
	obj := r.object()
	return &PutResult{Object: &obj, Created: created, Rewritten: rewritten}, []event{{collection: collectionID, modseq: modseq, changed: []string{id}}}, nil
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

// sameUID compares UIDs as clients write them: vCard 4.0 cards carry urn:uuid: URIs where 3.0 cards carry the bare UUID.
func sameUID(a, b string) bool {
	norm := func(s string) string {
		return strings.ToLower(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "urn:uuid:"))
	}
	return a == b || norm(a) == norm(b)
}

func writeKeys(tx core.App, object, collection string, keys []ContactKey) error {
	if _, err := tx.DB().NewQuery("DELETE FROM dav_contact_keys WHERE object = {:o}").Bind(dbx.Params{"o": object}).Execute(); err != nil {
		return fmt.Errorf("clear keys: %w", err)
	}
	for _, k := range keys {
		_, err := tx.DB().NewQuery("INSERT OR IGNORE INTO dav_contact_keys (object, collection, kind, value) VALUES ({:o}, {:c}, {:k}, {:v})").
			Bind(dbx.Params{"o": object, "c": collection, "k": k.Kind, "v": k.Value}).Execute()
		if err != nil {
			return fmt.Errorf("write key: %w", err)
		}
	}
	return nil
}

// Delete turns the object into a tombstone: no text, a new modseq, no keys. A missing or already deleted object is ErrNotFound.
func (s *Store) Delete(ctx context.Context, collectionID, href, ifMatch string) error {
	if handled, err := s.deleteRemote(ctx, collectionID, href, ifMatch); handled {
		return err
	}
	return s.DeleteVia(ctx, collectionID, href, ifMatch, "")
}

// DeleteVia is Delete for a writer that says who it is: "connector" may delete in the ICS feed it keeps.
func (s *Store) DeleteVia(ctx context.Context, collectionID, href, ifMatch, via string) error {
	var events []event
	err := s.app.RunInTransaction(func(tx core.App) error {
		var err error
		events, err = s.deleteTx(tx, collectionID, href, ifMatch, via == "connector", nil)
		return err
	})
	if err != nil {
		return err
	}
	s.notify(events)
	return nil
}

// deleteTx makes the tombstone. With keep, an event's last text is copied to deleted_objects first (deleted.go).
func (s *Store) deleteTx(tx core.App, collectionID, href, ifMatch string, connector bool, keep *Deleter) ([]event, error) {
	coll, err := loadCollection(tx, collectionID)
	if err != nil {
		return nil, err
	}
	if coll.Source == "computed" || (coll.ReadOnly() && !(connector && coll.Source == "ics")) {
		return nil, ErrReadOnly
	}
	r, err := rowByHref(tx, collectionID, href)
	if err != nil {
		return nil, err
	}
	if r == nil || r.DeletedAt != "" {
		return nil, ErrNotFound
	}
	if ifMatch != "" && !etagMatch(ifMatch, r.ETag) {
		return nil, ErrPrecondition
	}
	if keep != nil && keepable(coll, r) {
		if err := keepCopy(tx, r, *keep); err != nil {
			return nil, err
		}
	}
	modseq, err := nextModseq(tx, collectionID)
	if err != nil {
		return nil, err
	}
	now := fmtTime(time.Now())
	p := indexParams(Index{})
	p["id"], p["m"], p["now"] = r.ID, modseq, now
	// The index columns go with the text (data rule): a tombstone holds none.
	if _, err := tx.DB().NewQuery("UPDATE dav_objects SET data = '', etag = '', size = 0, modseq = {:m}, deletedAt = {:now}, folder = '', updated = {:now}, " +
		indexSet + " WHERE id = {:id}").Bind(p).Execute(); err != nil {
		return nil, fmt.Errorf("delete %s: %w", href, err)
	}
	if err := writeKeys(tx, r.ID, collectionID, nil); err != nil {
		return nil, err
	}
	return []event{{collection: collectionID, modseq: modseq, removed: []string{r.ID}}}, nil
}

// Move stores the object of (fromID, href) at (toID, toHref) and deletes the original, in one transaction. A live
// object at the destination is replaced when overwrite is set, and ErrPrecondition otherwise.
func (s *Store) Move(ctx context.Context, fromID, href, toID, toHref, ifMatch string, overwrite bool) (*Object, error) {
	var (
		out    *Object
		events []event
	)
	err := s.app.RunInTransaction(func(tx core.App) error {
		src, err := rowByHref(tx, fromID, href)
		if err != nil {
			return err
		}
		if src == nil || src.DeletedAt != "" {
			return ErrNotFound
		}
		if ifMatch != "" && !etagMatch(ifMatch, src.ETag) {
			return ErrPrecondition
		}
		if fromID == toID && href == toHref {
			return ErrPrecondition
		}
		dst, err := rowByHref(tx, toID, toHref)
		if err != nil {
			return err
		}
		if dst != nil && dst.DeletedAt == "" {
			if !overwrite {
				return ErrPrecondition
			}
			ev, err := s.deleteTx(tx, toID, toHref, "", false, nil)
			if err != nil {
				return err
			}
			events = append(events, ev...)
		}
		// The source goes first so its UID is free in the same collection.
		ev, err := s.deleteTx(tx, fromID, href, "", false, nil)
		if err != nil {
			return err
		}
		events = append(events, ev...)
		res, ev, err := s.putTx(context.Background(), tx, toID, toHref, []byte(src.Data), PutOptions{Via: "api"})
		if err != nil {
			return err
		}
		events = append(events, ev...)
		out = res.Object
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.notify(events)
	return out, nil
}

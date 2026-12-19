// @file mailapi.go
// @description The two small things mail needs from the calendar besides Create, Patch and Delete: an object read back for a viewer (to compare ETags before an Undo, and to append to a description), and the service's refusals as API errors.
// Used by: internal/mail (accept.go, accept_ics.go). CreateText and ReplaceText store an event's own iCalendar text (a file that came by mail) without going through the event model, so what the file says survives.
package calendar

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/visibility"
)

// Object reads an object as the viewer may see it; calstore.ErrNotFound when it is missing or hidden.
func (s *Service) Object(ctx context.Context, v visibility.Viewer, id string) (*ObjectJSON, error) {
	ov, ok, err := s.openObject(ctx, v, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, calstore.ErrNotFound
	}
	f, err := s.facts()
	if err != nil {
		return nil, err
	}
	root, err := contentline.Parse(ov.Obj.Data)
	if err != nil {
		return nil, err
	}
	oj, err := s.objectJSON(v, ov, root, f.TZ)
	if err != nil {
		return nil, err
	}
	return &oj, nil
}

// APIError turns the refusals of Create, Patch and Delete into API errors (a 400 with its fields, 403, 404, 409, 412);
// anything else is returned as it is.
func APIError(err error) error {
	var rq *reqError
	var invalid *calstore.InvalidError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &rq):
		return router.NewApiError(rq.Status, rq.Message, rq.Data)
	case errors.Is(err, calstore.ErrNotFound):
		return router.NewNotFoundError("That event does not exist.", nil)
	case errors.Is(err, calstore.ErrReadOnly):
		return router.NewForbiddenError("This calendar is read-only.", nil)
	case errors.Is(err, calstore.ErrPrecondition):
		return router.NewApiError(http.StatusPreconditionFailed, "Someone changed this since you opened it.", nil)
	case errors.As(err, &invalid):
		return router.NewBadRequestError(invalid.Message, map[string]any{"fields": map[string]string{invalid.Precondition: invalid.Message}})
	}
	return err
}

var safeUID = regexp.MustCompile(`^[A-Za-z0-9@._=+-]{1,150}$`)

// hrefOfUID is the resource name of an event whose UID came from outside: the UID itself when it is safe in a path,
// else a hash of it.
func hrefOfUID(uid string) string {
	if safeUID.MatchString(uid) {
		return uid + ".ics"
	}
	sum := sha1.Sum([]byte(uid))
	return hex.EncodeToString(sum[:]) + ".ics"
}

// CreateText stores iCalendar text as it is, in a calendar the viewer may write, under the href of its UID (the same
// href a DAV client or an invitation would use). calstore.ErrPrecondition when that href is taken.
func (s *Service) CreateText(ctx context.Context, v visibility.Viewer, collectionID, uid string, data []byte) (*ObjectJSON, bool, error) {
	f, err := s.facts()
	if err != nil {
		return nil, false, err
	}
	cv, err := s.writableCollection(ctx, v, collectionID)
	if err != nil {
		return nil, false, err
	}
	res, err := s.store.Put(ctx, cv.C.ID, hrefOfUID(uid), data, calstore.PutOptions{Via: "api", Actor: v.User, IfNoneMatch: "*"})
	if err != nil {
		return nil, false, err
	}
	out, _, err := s.answer(ctx, v, res.Object.ID, f)
	return out, true, err
}

// ReplaceText replaces the text of a stored event with a file's text: the UID stays, the ETag changes only when the
// text differs, and the X-HARBOUR-* properties the file lacks are kept (as for a DAV write). The viewer must see the
// event in full and be able to write its calendar. created is false: the object was there.
func (s *Service) ReplaceText(ctx context.Context, v visibility.Viewer, id string, data []byte) (*ObjectJSON, bool, error) {
	f, err := s.facts()
	if err != nil {
		return nil, false, err
	}
	ov, ok, err := s.openObject(ctx, v, id)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, calstore.ErrNotFound
	}
	if ov.Coll.ReadOnly || ov.Level < visibility.Everything {
		return nil, false, calstore.ErrReadOnly
	}
	res, err := s.store.Put(ctx, ov.Obj.Collection, ov.Obj.Href, data, calstore.PutOptions{Via: "dav", Actor: v.User, IfMatch: ov.Obj.ETag})
	if err != nil {
		return nil, false, fmt.Errorf("replace %s: %w", ov.Obj.Href, err)
	}
	out, _, err := s.answer(ctx, v, res.Object.ID, f)
	return out, false, err
}

// RaiseSequence writes SEQUENCE of a stored event's master up to at least n, in the stored text itself (every other
// property and line stays as it was). Mail calls it when it sends an update, so the number a guest was told is the stored
// one and the next update goes out with a higher one. A stored number that is already n or more is left alone.
func (s *Service) RaiseSequence(ctx context.Context, v visibility.Viewer, id string, n int) error {
	ov, ok, err := s.openObject(ctx, v, id)
	if err != nil {
		return err
	}
	if !ok {
		return calstore.ErrNotFound
	}
	if ov.Coll.ReadOnly || ov.Level < visibility.Everything {
		return calstore.ErrReadOnly
	}
	root, err := contentline.Parse(ov.Obj.Data)
	if err != nil {
		return fmt.Errorf("read %s: %w", ov.Obj.Href, err)
	}
	master := masterOf(root)
	if master == nil {
		return nil
	}
	cur := 0
	if l := master.Get("SEQUENCE"); l != nil {
		cur, _ = strconv.Atoi(strings.TrimSpace(l.Value))
	}
	if cur >= n {
		return nil
	}
	master.Set(contentline.NewLine("SEQUENCE", strconv.Itoa(n)))
	if _, err := s.store.Put(ctx, ov.Obj.Collection, ov.Obj.Href, root.Bytes(), calstore.PutOptions{Via: "api", Actor: v.User, IfMatch: ov.Obj.ETag}); err != nil {
		return fmt.Errorf("raise sequence of %s: %w", ov.Obj.Href, err)
	}
	return nil
}

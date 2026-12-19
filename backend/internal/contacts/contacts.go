// @file contacts.go
// @description The contacts service: books, folders and the card JSON of docs/api/contacts.md over calstore and visibility.
// Used by: internal/server (wiring), tests.
//
// Cards are read from their stored text and changed through vcard.Apply, so every line Harbour does not model (Apple's
// itemN groups, PHOTO, other clients' X- properties) survives a JSON write. Access to a book is the viewer's level for
// its collection and CanWrite: adults write the Family book, kids read it, an adult's Only mine is theirs alone.
package contacts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

// ProdID is the PRODID of cards Harbour writes.
const ProdID = "-//Harbour//Contacts 1//EN"

// Service is the contacts API.
type Service struct {
	app   core.App
	store *calstore.Store
	vis   *visibility.Service
	cal   *calendar.Service
}

// New creates the service.
func New(app core.App, store *calstore.Store, vis *visibility.Service, cal *calendar.Service) *Service {
	return &Service{app: app, store: store, vis: vis, cal: cal}
}

// ---- books ----------------------------------------------------------------------------------------------------------------

// book is an address book with the viewer's access.
type book struct {
	C        calstore.Collection
	ReadOnly bool
}

func (s *Service) books(ctx context.Context, v visibility.Viewer) ([]book, error) {
	vs, err := s.vis.Collections(ctx, v, "addressbook")
	if err != nil {
		return nil, err
	}
	out := make([]book, len(vs))
	for i, x := range vs {
		out[i] = book{C: x.Collection, ReadOnly: x.ReadOnly}
	}
	return familyFirst(out), nil
}

// bookOf returns a book the viewer reads; ok is false when it is missing or hidden from them.
func (s *Service) bookOf(ctx context.Context, v visibility.Viewer, id string) (book, bool, error) {
	c, err := s.store.Collection(ctx, id)
	if errors.Is(err, calstore.ErrNotFound) {
		return book{}, false, nil
	}
	if err != nil {
		return book{}, false, err
	}
	if c.Kind != "addressbook" {
		return book{}, false, nil
	}
	lvl, err := s.vis.CollectionLevel(ctx, v, c)
	if err != nil {
		return book{}, false, err
	}
	if lvl < visibility.Busy {
		return book{}, false, nil
	}
	return book{C: *c, ReadOnly: !s.vis.CanWrite(ctx, v, c)}, true, nil
}

// writableBook is bookOf for a write: 404 when hidden, 403 when read-only.
func (s *Service) writableBook(ctx context.Context, v visibility.Viewer, id string) (book, error) {
	b, ok, err := s.bookOf(ctx, v, id)
	if err != nil {
		return b, err
	}
	if !ok {
		return b, notFound("Book")
	}
	if b.ReadOnly {
		return b, forbidden("You may not change this address book.")
	}
	return b, nil
}

// FolderJSON is a folder with its counts.
type FolderJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Icon   string `json:"icon"`
	Order  int    `json:"order"`
	People int    `json:"people"`
	Homes  int    `json:"homes"`
}

// BookJSON is a book as GET /api/contacts/books lists it.
type BookJSON struct {
	ID        string       `json:"id"`
	Slug      string       `json:"slug"`
	Name      string       `json:"name"`
	Family    bool         `json:"family"`
	ReadOnly  bool         `json:"readOnly"`
	Modseq    int64        `json:"modseq"`
	RuleEpoch int64        `json:"ruleEpoch"`
	DavPath   string       `json:"davPath"`
	Counts    BookCounts   `json:"counts"`
	Folders   []FolderJSON `json:"folders"`
}

// BookCounts are the cards of a book.
type BookCounts struct {
	People  int `json:"people"`
	Homes   int `json:"homes"`
	Unfiled int `json:"unfiled"`
}

// Books lists the books the viewer reads, the Family book first.
func (s *Service) Books(ctx context.Context, v visibility.Viewer) ([]BookJSON, error) {
	bs, err := s.books(ctx, v)
	if err != nil {
		return nil, err
	}
	out := []BookJSON{}
	for _, b := range bs {
		j := BookJSON{
			ID: b.C.ID, Slug: b.C.Slug, Name: b.C.Name, Family: b.C.Family(), ReadOnly: b.ReadOnly, Modseq: b.C.Modseq, RuleEpoch: b.C.RuleEpoch,
			DavPath: calendar.DavPath(v.User, &b.C), Folders: []FolderJSON{},
		}
		var rows []struct {
			Folder string `db:"folder"`
			Kind   string `db:"kind"`
			N      int    `db:"n"`
		}
		err := s.app.DB().NewQuery("SELECT COALESCE(folder, '') AS folder, COALESCE(kind, '') AS kind, COUNT(*) AS n FROM dav_objects WHERE collection = {:c} AND deletedAt = '' GROUP BY folder, kind").
			Bind(dbx.Params{"c": b.C.ID}).All(&rows)
		if err != nil {
			return nil, err
		}
		perFolder := map[string]*FolderJSON{}
		var folders []FolderJSON
		if err := s.app.DB().NewQuery("SELECT id, name, icon, `order` FROM contact_folders WHERE book = {:b} ORDER BY `order`, name").Bind(dbx.Params{"b": b.C.ID}).All(&folders); err != nil {
			return nil, err
		}
		for i := range folders {
			perFolder[folders[i].ID] = &folders[i]
		}
		for _, r := range rows {
			homes := r.Kind == "group"
			if homes {
				j.Counts.Homes += r.N
			} else {
				j.Counts.People += r.N
			}
			switch f := perFolder[r.Folder]; {
			case r.Folder == "" || f == nil:
				j.Counts.Unfiled += r.N
			case homes:
				f.Homes += r.N
			default:
				f.People += r.N
			}
		}
		j.Folders = append(j.Folders, folders...)
		out = append(out, j)
	}
	return out, nil
}

// ---- folders --------------------------------------------------------------------------------------------------------------

// FolderInput is the body of POST and PATCH of a folder.
type FolderInput struct {
	Book  string  `json:"book"`
	Name  *string `json:"name"`
	Icon  *string `json:"icon"`
	Order *int    `json:"order"`
}

func (s *Service) folder(id string) (FolderJSON, string, error) {
	var row struct {
		ID    string `db:"id"`
		Book  string `db:"book"`
		Name  string `db:"name"`
		Icon  string `db:"icon"`
		Order int    `db:"order"`
	}
	err := s.app.DB().NewQuery("SELECT id, book, name, COALESCE(icon, '') AS icon, `order` FROM contact_folders WHERE id = {:id}").Bind(dbx.Params{"id": id}).One(&row)
	if err != nil {
		return FolderJSON{}, "", calstore.ErrNotFound
	}
	return FolderJSON{ID: row.ID, Name: row.Name, Icon: row.Icon, Order: row.Order}, row.Book, nil
}

// CreateFolder adds a folder at the end of the book's order.
func (s *Service) CreateFolder(ctx context.Context, v visibility.Viewer, in FolderInput) (*FolderJSON, error) {
	name := ""
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if name == "" || len(name) > 60 {
		return nil, badFields("Name the folder.", map[string]string{"name": "1 to 60 characters"})
	}
	if _, err := s.writableBook(ctx, v, in.Book); err != nil {
		return nil, err
	}
	icon := ""
	if in.Icon != nil {
		icon = *in.Icon
	}
	var next int
	_ = s.app.DB().NewQuery("SELECT COALESCE(MAX(`order`), 0) + 1 FROM contact_folders WHERE book = {:b}").Bind(dbx.Params{"b": in.Book}).Row(&next)
	id := core.GenerateDefaultRandomId()
	now := time.Now().UTC().Format("2006-01-02 15:04:05.000Z")
	_, err := s.app.DB().NewQuery("INSERT INTO contact_folders (id, book, name, icon, `order`, created, updated) VALUES ({:id}, {:b}, {:n}, {:i}, {:o}, {:now}, {:now})").
		Bind(dbx.Params{"id": id, "b": in.Book, "n": name, "i": icon, "o": next, "now": now}).Execute()
	if err != nil {
		return nil, err
	}
	return &FolderJSON{ID: id, Name: name, Icon: icon, Order: next}, nil
}

// PatchFolder renames, re-icons or re-orders a folder.
func (s *Service) PatchFolder(ctx context.Context, v visibility.Viewer, id string, in FolderInput) (*FolderJSON, error) {
	f, bookID, err := s.folder(id)
	if err != nil {
		return nil, notFound("Folder")
	}
	if _, ok, _ := s.bookOf(ctx, v, bookID); !ok {
		return nil, notFound("Folder")
	}
	if _, err := s.writableBook(ctx, v, bookID); err != nil {
		return nil, err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len(n) > 60 {
			return nil, badFields("Name the folder.", map[string]string{"name": "1 to 60 characters"})
		}
		f.Name = n
	}
	if in.Icon != nil {
		f.Icon = *in.Icon
	}
	if in.Order != nil {
		f.Order = *in.Order
	}
	_, err = s.app.DB().NewQuery("UPDATE contact_folders SET name = {:n}, icon = {:i}, `order` = {:o}, updated = {:now} WHERE id = {:id}").
		Bind(dbx.Params{"n": f.Name, "i": f.Icon, "o": f.Order, "now": time.Now().UTC().Format("2006-01-02 15:04:05.000Z"), "id": id}).Execute()
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// DeleteFolder removes a folder; its cards become unfiled (their modseq rises so the apps see it).
func (s *Service) DeleteFolder(ctx context.Context, v visibility.Viewer, id string) error {
	_, bookID, err := s.folder(id)
	if err != nil {
		return notFound("Folder")
	}
	if _, ok, _ := s.bookOf(ctx, v, bookID); !ok {
		return notFound("Folder")
	}
	if _, err := s.writableBook(ctx, v, bookID); err != nil {
		return err
	}
	var ids []string
	_ = s.app.DB().NewQuery("SELECT id FROM dav_objects WHERE folder = {:f} AND folder != '' AND deletedAt = ''").Bind(dbx.Params{"f": id}).Column(&ids)
	for _, oid := range ids {
		if err := s.store.SetFolder(ctx, oid, ""); err != nil {
			return err
		}
	}
	_, err = s.app.DB().NewQuery("DELETE FROM contact_folders WHERE id = {:id}").Bind(dbx.Params{"id": id}).Execute()
	return err
}

// ---- errors ---------------------------------------------------------------------------------------------------------------

type reqError struct {
	Status  int
	Message string
	Data    map[string]any
}

func (r *reqError) Error() string { return r.Message }

func badFields(message string, fields map[string]string) error {
	return &reqError{Status: http.StatusBadRequest, Message: message, Data: map[string]any{"fields": fields}}
}
func forbidden(message string) error {
	return &reqError{Status: http.StatusForbidden, Message: message}
}
func notFound(what string) error {
	return &reqError{Status: http.StatusNotFound, Message: what + " not found."}
}

func apiError(e *core.RequestEvent, status int, message string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	return e.JSON(status, map[string]any{"status": status, "message": message, "data": data})
}

// fail maps the service's and the store's errors to the API's answers.
func fail(e *core.RequestEvent, err error) error {
	var apiErr *router.ApiError
	var rq *reqError
	var invalid *calstore.InvalidError
	var conflict *calstore.UIDConflictError
	switch {
	case errors.As(err, &apiErr):
		return apiErr
	case errors.As(err, &rq):
		return apiError(e, rq.Status, rq.Message, rq.Data)
	case errors.Is(err, calstore.ErrNotFound):
		return e.NotFoundError("Not found.", nil)
	case errors.Is(err, calstore.ErrReadOnly):
		return e.ForbiddenError("This address book is read-only.", nil)
	case errors.Is(err, calstore.ErrRemoteUnavailable):
		return apiError(e, http.StatusServiceUnavailable, "The provider did not answer; nothing was changed.", nil)
	case errors.Is(err, calstore.ErrPrecondition):
		return apiError(e, http.StatusPreconditionFailed, "Someone changed this since you opened it.", nil)
	case errors.As(err, &invalid):
		return apiError(e, http.StatusBadRequest, invalid.Message, map[string]any{"fields": map[string]string{invalid.Precondition: invalid.Message}})
	case errors.As(err, &conflict):
		return apiError(e, http.StatusConflict, "A card with this UID exists.", nil)
	}
	return e.InternalServerError("", err)
}

// ---- household facts ------------------------------------------------------------------------------------------------------

// region is the household's phone region (default NL).
func (s *Service) region() string {
	h, err := household.Get(s.app)
	if err != nil {
		return "NL"
	}
	var st struct {
		PhoneRegion string `json:"phoneRegion"`
	}
	if raw := h.GetString("settings"); raw != "" && json.Unmarshal([]byte(raw), &st) == nil && st.PhoneRegion != "" {
		return st.PhoneRegion
	}
	return "NL"
}

// readCard parses a stored card.
func readCard(o *calstore.Object) (*contentline.Component, vcard.Card, error) {
	root, err := contentline.Parse(o.Data)
	if err != nil {
		return nil, vcard.Card{}, err
	}
	c, err := vcard.Read(root)
	return root, c, err
}

// familyFirst puts the Family book before the person's own books, as the pane lists them.
func familyFirst(bs []book) []book {
	sort.SliceStable(bs, func(i, j int) bool { return bs[i].C.Family() && !bs[j].C.Family() })
	return bs
}

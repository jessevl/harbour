// @file cards.go
// @description Cards: the JSON of a card, reading one and a book's changes, creating cards and homes, per-property changes, moves and deletes, Coming up, With us, the caller's own card and export.
// Used by: routes.go.
//
// A home is a group card whose members are cards of their own. New members and the home are written one after the other
// (calstore has no multi-object write); a failure removes what was made, so a call leaves all of it or none.
package contacts

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
	"harbour/internal/visibility"
)

// CardJSON is a card as the app reads it.
type CardJSON struct {
	ID      string   `json:"id"`
	Book    string   `json:"book"`
	Folder  string   `json:"folder"`
	Href    string   `json:"href"`
	UID     string   `json:"uid"`
	ETag    string   `json:"etag"`
	Version string   `json:"version"`
	Homes   []string `json:"homes"`
	Updated string   `json:"updated"`
	Photo   *string  `json:"photo"`
	vcard.Card
}

// normUID compares UIDs as clients write them: 4.0 cards carry urn:uuid: where 3.0 cards carry the bare UUID.
func normUID(s string) string {
	return strings.ToLower(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "urn:uuid:"))
}

// bookIndex maps the UIDs of a book's live cards to their ids, and each card to the homes that list it.
type bookIndex struct {
	byUID map[string]string
	homes map[string][]string // member UID (normalised) to home ids
}

func (s *Service) indexBook(ctx context.Context, bookID string) (*bookIndex, error) {
	objs, err := s.store.List(ctx, bookID, false)
	if err != nil {
		return nil, err
	}
	ix := &bookIndex{byUID: map[string]string{}, homes: map[string][]string{}}
	for _, o := range objs {
		ix.byUID[normUID(o.UID)] = o.ID
		if o.Index.Kind == "group" {
			for _, m := range o.Index.Members {
				ix.homes[normUID(m)] = append(ix.homes[normUID(m)], o.ID)
			}
		}
	}
	return ix, nil
}

// cardJSON shapes a stored card; ix gives member ids and homes.
func cardJSON(o *calstore.Object, ix *bookIndex) (CardJSON, error) {
	root, card, err := readCard(o)
	if err != nil {
		return CardJSON{}, fmt.Errorf("read card %s: %w", o.Href, err)
	}
	for i := range card.Members {
		if id, ok := ix.byUID[normUID(card.Members[i].Card)]; ok {
			card.Members[i].ID = id
		}
	}
	if card.Members == nil && card.Kind != "group" {
		card.Members = nil
	}
	if card.Name.Full == "" {
		card.Name.Full = strings.TrimSpace(card.Name.Given + " " + card.Name.Family)
	}
	cj := CardJSON{
		ID: o.ID, Book: o.Collection, Folder: o.Folder, Href: o.Href, UID: o.UID, ETag: o.ETag, Version: card.Version,
		Homes: append([]string{}, ix.homes[normUID(o.UID)]...), Updated: o.Updated.UTC().Format("2006-01-02 15:04:05.000Z"), Card: card,
	}
	if root.Get("PHOTO") != nil {
		p := "/api/contacts/cards/" + o.ID + "/photo"
		cj.Photo = &p
	}
	return cj, nil
}

// openCard loads a card of a book the viewer reads.
func (s *Service) openCard(ctx context.Context, v visibility.Viewer, id string) (*calstore.Object, book, error) {
	o, err := s.store.ObjectByID(ctx, id)
	if errors.Is(err, calstore.ErrNotFound) {
		return nil, book{}, notFound("Card")
	}
	if err != nil {
		return nil, book{}, err
	}
	b, ok, err := s.bookOf(ctx, v, o.Collection)
	if err != nil {
		return nil, b, err
	}
	if !ok {
		return nil, b, notFound("Card")
	}
	return o, b, nil
}

// Card returns one card.
func (s *Service) Card(ctx context.Context, v visibility.Viewer, id string) (*CardJSON, error) {
	o, _, err := s.openCard(ctx, v, id)
	if err != nil {
		return nil, err
	}
	return s.cardOf(ctx, o)
}

func (s *Service) cardOf(ctx context.Context, o *calstore.Object) (*CardJSON, error) {
	ix, err := s.indexBook(ctx, o.Collection)
	if err != nil {
		return nil, err
	}
	cj, err := cardJSON(o, ix)
	return &cj, err
}

// ---- changes --------------------------------------------------------------------------------------------------------------

// ChangesJSON is the answer of GET /api/contacts/changes.
type ChangesJSON struct {
	Book      string     `json:"book"`
	Modseq    int64      `json:"modseq"`
	RuleEpoch int64      `json:"ruleEpoch"`
	Reset     bool       `json:"reset"`
	Upserts   []CardJSON `json:"upserts"`
	Removed   []string   `json:"removed"`
}

const changesPage = 1000

// Changes answers what changed in a book since the device's "modseq.ruleEpoch".
func (s *Service) Changes(ctx context.Context, v visibility.Viewer, bookID, since string) (*ChangesJSON, error) {
	b, ok, err := s.bookOf(ctx, v, bookID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, notFound("Book")
	}
	var sinceSeq, sinceEpoch int64 = 0, -1
	if since != "" {
		parts := strings.SplitN(since, ".", 2)
		a, err1 := strconv.ParseInt(parts[0], 10, 64)
		e := int64(0)
		var err2 error
		if len(parts) == 2 {
			e, err2 = strconv.ParseInt(parts[1], 10, 64)
		}
		if err1 == nil && err2 == nil && a >= 0 {
			sinceSeq, sinceEpoch = a, e
		}
	}
	reset := sinceEpoch != b.C.RuleEpoch || sinceSeq < b.C.PurgedModseq
	if reset {
		sinceSeq = 0
	}
	objs, last, more, err := s.store.Changes(ctx, b.C.ID, sinceSeq, changesPage)
	if err != nil {
		return nil, err
	}
	ix, err := s.indexBook(ctx, b.C.ID)
	if err != nil {
		return nil, err
	}
	out := &ChangesJSON{Book: b.C.ID, Modseq: b.C.Modseq, RuleEpoch: b.C.RuleEpoch, Reset: reset, Upserts: []CardJSON{}, Removed: []string{}}
	for i := range objs {
		o := objs[i]
		if o.Deleted {
			if !reset {
				out.Removed = append(out.Removed, o.ID)
			}
			continue
		}
		cj, err := cardJSON(&o, ix)
		if err != nil {
			continue
		}
		out.Upserts = append(out.Upserts, cj)
	}
	if more {
		out.Modseq = last // the device asks again from here
	}
	return out, nil
}

// ---- create ---------------------------------------------------------------------------------------------------------------

// CreateCardInput is the body of POST /api/contacts/cards.
type CreateCardInput struct {
	Book   string      `json:"book"`
	Folder string      `json:"folder"`
	Card   *vcard.Card `json:"card"`
}

func checkCard(c *vcard.Card, field string) error {
	if strings.TrimSpace(c.Name.Full) == "" {
		c.Name.Full = strings.TrimSpace(c.Name.Given + " " + c.Name.Family)
	}
	if c.Name.Full == "" {
		return badFields("A card needs a name.", map[string]string{field + "name": "required"})
	}
	if c.Kind != "" && c.Kind != "individual" && c.Kind != "group" && c.Kind != "org" {
		return badFields("Unknown kind.", map[string]string{field + "kind": "individual, group or org"})
	}
	return nil
}

// newCard writes a card as vCard 4.0 with a new urn:uuid UID.
func (s *Service) newCard(ctx context.Context, v visibility.Viewer, bookID, folder string, c vcard.Card) (*calstore.Object, error) {
	uuid := vcard.NewUUID()
	c.UID = "urn:uuid:" + uuid
	root, err := vcard.New(c, ProdID)
	if err != nil {
		return nil, badFields(err.Error(), map[string]string{"card": err.Error()})
	}
	opts := calstore.PutOptions{Via: "api", Actor: v.User}
	if folder != "" {
		opts.Folder = &folder
	}
	res, err := s.store.Put(ctx, bookID, uuid+".vcf", root.Bytes(), opts)
	if err != nil {
		return nil, err
	}
	return res.Object, nil
}

// CreateCard adds a card.
func (s *Service) CreateCard(ctx context.Context, v visibility.Viewer, in CreateCardInput) (*CardJSON, error) {
	if in.Card == nil {
		return nil, badFields("Send a card.", map[string]string{"card": "required"})
	}
	if err := checkCard(in.Card, ""); err != nil {
		return nil, err
	}
	if _, err := s.writableBook(ctx, v, in.Book); err != nil {
		return nil, err
	}
	o, err := s.newCard(ctx, v, in.Book, in.Folder, *in.Card)
	if err != nil {
		return nil, err
	}
	return s.cardOf(ctx, o)
}

// HomeMember is a member of a new home: a new card, or an existing one by id, with a role.
type HomeMember struct {
	Card *vcard.Card `json:"card"`
	ID   string      `json:"id"`
	Role string      `json:"role"`
}

// CreateHomeInput is the body of POST /api/contacts/homes.
type CreateHomeInput struct {
	Book    string       `json:"book"`
	Folder  string       `json:"folder"`
	Home    *vcard.Card  `json:"home"`
	Members []HomeMember `json:"members"`
}

// HomeResult is the answer of a home create.
type HomeResult struct {
	Home    CardJSON   `json:"home"`
	Members []CardJSON `json:"members"`
}

var roles = map[string]bool{"parent": true, "child": true, "sitter": true, "teacher": true, "other": true}

// CreateHome makes the new member cards and the home that lists them.
func (s *Service) CreateHome(ctx context.Context, v visibility.Viewer, in CreateHomeInput) (*HomeResult, error) {
	if in.Home == nil {
		return nil, badFields("Send a home.", map[string]string{"home": "required"})
	}
	if err := checkCard(in.Home, "home."); err != nil {
		return nil, err
	}
	fields := map[string]string{}
	for i, m := range in.Members {
		key := fmt.Sprintf("members.%d", i)
		switch {
		case m.Card == nil && m.ID == "":
			fields[key] = "a member is a card or an id"
		case m.Card != nil:
			if err := checkCard(m.Card, key+".card."); err != nil {
				return nil, err
			}
		}
		if m.Role != "" && !roles[m.Role] {
			fields[key+".role"] = "parent, child, sitter, teacher or other"
		}
	}
	if len(fields) > 0 {
		return nil, badFields("Some members are wrong.", fields)
	}
	if _, err := s.writableBook(ctx, v, in.Book); err != nil {
		return nil, err
	}
	var created []*calstore.Object
	undo := func() {
		for _, o := range created {
			_ = s.store.Delete(ctx, o.Collection, o.Href, "")
		}
	}
	var members []vcard.Member
	var memberObjs []*calstore.Object
	for i, m := range in.Members {
		role := m.Role
		if role == "" {
			role = "other"
		}
		var o *calstore.Object
		if m.ID != "" {
			existing, err := s.store.ObjectByID(ctx, m.ID)
			if err != nil || existing.Collection != in.Book {
				undo()
				return nil, badFields("Unknown member.", map[string]string{fmt.Sprintf("members.%d.id", i): "not a card of this book"})
			}
			o = existing
		} else {
			made, err := s.newCard(ctx, v, in.Book, in.Folder, *m.Card)
			if err != nil {
				undo()
				return nil, err
			}
			created = append(created, made)
			o = made
		}
		members = append(members, vcard.Member{Card: o.UID, Role: role})
		memberObjs = append(memberObjs, o)
	}
	home := *in.Home
	home.Kind = "group"
	home.Members = members
	ho, err := s.newCard(ctx, v, in.Book, in.Folder, home)
	if err != nil {
		undo()
		return nil, err
	}
	ix, err := s.indexBook(ctx, in.Book)
	if err != nil {
		return nil, err
	}
	res := &HomeResult{Members: []CardJSON{}}
	hj, err := cardJSON(ho, ix)
	if err != nil {
		return nil, err
	}
	res.Home = hj
	for _, mo := range memberObjs {
		cur, err := s.store.ObjectByID(ctx, mo.ID)
		if err != nil {
			continue
		}
		mj, err := cardJSON(cur, ix)
		if err != nil {
			continue
		}
		res.Members = append(res.Members, mj)
	}
	return res, nil
}

// ---- change ---------------------------------------------------------------------------------------------------------------

// PatchCardInput is the body of PATCH /api/contacts/cards/{id}.
type PatchCardInput struct {
	Changes map[string]vcard.Change `json:"changes"`
	Folder  *string                 `json:"folder"`
}

// PatchResult is the answer of a card PATCH.
type PatchResult struct {
	Card      CardJSON `json:"card"`
	Conflicts []string `json:"conflicts"`
}

// precondition is 412 with the current card in data.card.
func (s *Service) precondition(ctx context.Context, v visibility.Viewer, id string) error {
	data := map[string]any{}
	if c, err := s.Card(ctx, v, id); err == nil {
		data["card"] = c
	}
	return &reqError{Status: 412, Message: "Someone changed this since you opened it.", Data: data}
}

// PatchCard changes the fields named, per property; a folder change alone is a column write.
func (s *Service) PatchCard(ctx context.Context, v visibility.Viewer, id string, in PatchCardInput) (*PatchResult, error) {
	o, _, err := s.openCard(ctx, v, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.writableBook(ctx, v, o.Collection); err != nil {
		return nil, err
	}
	conflicts := []string{}
	switch {
	case len(in.Changes) > 0:
		opts := calstore.PutOptions{Via: "api", Actor: v.User, Folder: in.Folder}
		var cs []string
		var applyErr error
		_, err := s.store.Edit(ctx, id, "", func(root *contentline.Component) error {
			cs, applyErr = vcard.Apply(root, in.Changes)
			return applyErr
		}, opts)
		if err != nil {
			// Only a change that cannot be applied is the caller's mistake; the store's own failures (a read-only
			// book, a provider that did not answer, the database) go to fail as they are.
			if applyErr != nil && errors.Is(err, applyErr) {
				var inv *calstore.InvalidError
				if !errors.As(err, &inv) {
					return nil, badFields(err.Error(), map[string]string{"changes": err.Error()})
				}
			}
			return nil, err
		}
		if cs != nil {
			conflicts = cs
		}
	case in.Folder != nil:
		if err := s.store.SetFolder(ctx, id, *in.Folder); err != nil {
			return nil, err
		}
	}
	cur, err := s.store.ObjectByID(ctx, id)
	if err != nil {
		return nil, err
	}
	cj, err := s.cardOf(ctx, cur)
	if err != nil {
		return nil, err
	}
	return &PatchResult{Card: *cj, Conflicts: conflicts}, nil
}

// MoveInput is the body of POST /api/contacts/cards/{id}/move.
type MoveInput struct {
	Book   string `json:"book"`
	Folder string `json:"folder"`
}

// MoveCard moves a card to the other book: a tombstone in one, a new object with the same UID in the other.
func (s *Service) MoveCard(ctx context.Context, v visibility.Viewer, id string, in MoveInput, ifMatch string) (*CardJSON, error) {
	o, _, err := s.openCard(ctx, v, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.writableBook(ctx, v, o.Collection); err != nil {
		return nil, err
	}
	if in.Book == "" {
		return nil, badFields("Choose a book.", map[string]string{"book": "required"})
	}
	if _, err := s.writableBook(ctx, v, in.Book); err != nil {
		return nil, err
	}
	if ifMatch == "" {
		return nil, &reqError{Status: 428, Message: "This change needs If-Match with the card's ETag."}
	}
	if in.Book == o.Collection {
		return nil, badFields("The card is in this book already.", map[string]string{"book": "same book"})
	}
	moved, err := s.store.Move(ctx, o.Collection, o.Href, in.Book, o.Href, ifMatch, false)
	if errors.Is(err, calstore.ErrPrecondition) {
		return nil, s.precondition(ctx, v, id)
	}
	if err != nil {
		return nil, err
	}
	if in.Folder != "" {
		if err := s.store.SetFolder(ctx, moved.ID, in.Folder); err != nil {
			return nil, err
		}
		moved, _ = s.store.ObjectByID(ctx, moved.ID)
	}
	return s.cardOf(ctx, moved)
}

// homesOf lists the ids of the homes of a book that list the card.
func (s *Service) homesOf(ctx context.Context, bookID, uid string) ([]string, error) {
	var ids []string
	err := s.app.DB().NewQuery("SELECT id FROM dav_objects WHERE collection = {:c} AND deletedAt = '' AND kind = 'group' AND members LIKE {:m}").
		Bind(dbx.Params{"c": bookID, "m": "%" + uid + "%"}).Column(&ids)
	return ids, err
}

// removeFromHomes takes a card out of the homes that list it.
func (s *Service) removeFromHomes(ctx context.Context, v visibility.Viewer, bookID, uid string) error {
	homes, err := s.homesOf(ctx, bookID, normUID(uid))
	if err != nil {
		return err
	}
	for _, hid := range homes {
		_, err := s.store.Edit(ctx, hid, "", func(root *contentline.Component) error {
			card, err := vcard.Read(root)
			if err != nil {
				return err
			}
			var keep []vcard.Member
			for _, m := range card.Members {
				if normUID(m.Card) != normUID(uid) {
					keep = append(keep, m)
				}
			}
			_, err = vcard.Apply(root, map[string]vcard.Change{"members": {To: mustJSON(keep)}})
			return err
		}, calstore.PutOptions{Via: "api", Actor: v.User})
		if err != nil && !errors.Is(err, calstore.ErrNotFound) {
			return err
		}
	}
	return nil
}

// DeleteCard turns a card into a tombstone. withMembers also deletes the members of a home that are in no other home.
func (s *Service) DeleteCard(ctx context.Context, v visibility.Viewer, id string, withMembers bool, ifMatch string) error {
	o, _, err := s.openCard(ctx, v, id)
	if err != nil {
		return err
	}
	if _, err := s.writableBook(ctx, v, o.Collection); err != nil {
		return err
	}
	if ifMatch == "" {
		return &reqError{Status: 428, Message: "This change needs If-Match with the card's ETag."}
	}
	if !etagIn(ifMatch, o.ETag) {
		return s.precondition(ctx, v, id)
	}
	var memberIDs []string
	if withMembers && o.Index.Kind == "group" {
		ix, err := s.indexBook(ctx, o.Collection)
		if err != nil {
			return err
		}
		for _, m := range o.Index.Members {
			mid, ok := ix.byUID[normUID(m)]
			if !ok {
				continue
			}
			others := 0
			for _, h := range ix.homes[normUID(m)] {
				if h != o.ID {
					others++
				}
			}
			if others == 0 {
				memberIDs = append(memberIDs, mid)
			}
		}
	}
	if err := s.store.Delete(ctx, o.Collection, o.Href, ifMatch); err != nil {
		if errors.Is(err, calstore.ErrPrecondition) {
			return s.precondition(ctx, v, id)
		}
		return err
	}
	if err := s.removeFromHomes(ctx, v, o.Collection, o.UID); err != nil {
		return err
	}
	for _, mid := range memberIDs {
		m, err := s.store.ObjectByID(ctx, mid)
		if err != nil {
			continue
		}
		if err := s.store.Delete(ctx, m.Collection, m.Href, ""); err != nil && !errors.Is(err, calstore.ErrNotFound) {
			return err
		}
	}
	return nil
}

func etagIn(header, etag string) bool {
	for _, p := range strings.Split(header, ",") {
		p = strings.TrimPrefix(strings.TrimSpace(p), "W/")
		if p == "*" || p == etag {
			return true
		}
	}
	return false
}

// ---- Coming up, With us, my card, export, photo -----------------------------------------------------------------------------

// ComingUp lists the birthdays of the next weeks.
func (s *Service) ComingUp(ctx context.Context, v visibility.Viewer, weeks int) ([]calendar.BirthdayJSON, error) {
	if weeks < 1 || weeks > 52 {
		weeks = 6
	}
	now := calendar.Now()
	tz := time.UTC
	if h, err := s.cal.Zone(); err == nil {
		tz = h
	}
	now = now.In(tz)
	from := dateOf(now)
	to := dateOf(now.AddDate(0, 0, weeks*7))
	return s.cal.Birthdays(ctx, v, from, to)
}

// WithUsJSON is the answer of GET /api/contacts/cards/{id}/with-us.
type WithUsJSON struct {
	Instances []calendar.InstanceJSON `json:"instances"`
	Mail      []any                   `json:"mail"`
}

// WithUs lists up to five of the next 60 days' instances linked to the card.
func (s *Service) WithUs(ctx context.Context, v visibility.Viewer, id string) (*WithUsJSON, error) {
	o, _, err := s.openCard(ctx, v, id)
	if err != nil {
		return nil, err
	}
	root, card, err := readCard(o)
	_ = root
	if err != nil {
		return nil, err
	}
	uids := []string{o.UID}
	var emails []string
	for _, e := range card.Emails {
		emails = append(emails, e.Value)
	}
	homes, _ := s.homesOf(ctx, o.Collection, normUID(o.UID))
	for _, hid := range homes {
		if h, err := s.store.ObjectByID(ctx, hid); err == nil {
			uids = append(uids, h.UID)
		}
	}
	if card.Kind == "group" {
		ix, _ := s.indexBook(ctx, o.Collection)
		for _, m := range card.Members {
			if mid, ok := ix.byUID[normUID(m.Card)]; ok {
				if mo, err := s.store.ObjectByID(ctx, mid); err == nil {
					if _, mc, err := readCard(mo); err == nil {
						for _, e := range mc.Emails {
							emails = append(emails, e.Value)
						}
					}
				}
			}
		}
	}
	now := calendar.Now()
	insts, err := s.cal.InstancesForPlace(ctx, v, uids, emails, now, now.AddDate(0, 0, 60), 5)
	if err != nil {
		return nil, err
	}
	return &WithUsJSON{Instances: insts, Mail: []any{}}, nil
}

// MyCard returns the caller's own card (their X-HARBOUR-USER card) as vCard 3.0, for the QR swap.
func (s *Service) MyCard(ctx context.Context, v visibility.Viewer) ([]byte, error) {
	book, err := s.store.CollectionBySlug(ctx, "", "addressbook", "family-book")
	if err != nil {
		return nil, notFound("Your card")
	}
	if _, ok, _ := s.bookOf(ctx, v, book.ID); !ok {
		return nil, notFound("Your card")
	}
	objs, err := s.store.List(ctx, book.ID, true)
	if err != nil {
		return nil, err
	}
	for _, o := range objs {
		if o.Index.UserRef == v.User {
			root, err := contentline.Parse(o.Data)
			if err != nil {
				continue
			}
			out := vcard.Convert(root, "3.0")
			out.Remove(func(l *contentline.Line) bool { return strings.HasPrefix(l.Name, "X-HARBOUR-") || l.Name == "PHOTO" })
			return out.Bytes(), nil
		}
	}
	return nil, notFound("Your card")
}

// Export returns the cards of a book (or one folder) as stored.
func (s *Service) Export(ctx context.Context, v visibility.Viewer, bookID, folder string) ([]byte, error) {
	b, ok, err := s.bookOf(ctx, v, bookID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, notFound("Book")
	}
	objs, err := s.store.List(ctx, b.C.ID, true)
	if err != nil {
		return nil, err
	}
	var out []byte
	for _, o := range objs {
		if folder != "" && o.Folder != folder {
			continue
		}
		out = append(out, o.Data...)
	}
	return out, nil
}

// Photo returns the picture of a card with its content type. The type comes from sniffing the bytes, never from the card:
// only JPEG, PNG, GIF and WebP are served, anything else (SVG, HTML, script) is not found.
func (s *Service) Photo(ctx context.Context, v visibility.Viewer, id string) ([]byte, string, error) {
	b, _, err := s.photoBytes(ctx, v, id)
	if err != nil {
		return nil, "", err
	}
	switch ct := http.DetectContentType(b); ct {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return b, ct, nil
	}
	return nil, "", notFound("Photo")
}

// photoBytes returns the picture as the card states it, with the content type the card claims.
func (s *Service) photoBytes(ctx context.Context, v visibility.Viewer, id string) ([]byte, string, error) {
	o, _, err := s.openCard(ctx, v, id)
	if err != nil {
		return nil, "", err
	}
	root, _, err := readCard(o)
	if err != nil {
		return nil, "", err
	}
	l := root.Get("PHOTO")
	if l == nil {
		return nil, "", notFound("Photo")
	}
	val := strings.TrimSpace(l.Value)
	if strings.HasPrefix(val, "data:") {
		meta, data, _ := strings.Cut(val[5:], ",")
		ct, _, _ := strings.Cut(meta, ";")
		if b, err := base64.StdEncoding.DecodeString(data); err == nil {
			return b, ct, nil
		}
		return nil, "", notFound("Photo")
	}
	if strings.HasPrefix(val, "http") {
		return nil, "", notFound("Photo") // remote pictures are not fetched (netguard)
	}
	b, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(val, " ", ""))
	if err != nil {
		return nil, "", notFound("Photo")
	}
	ct := "image/jpeg"
	for _, p := range []string{"TYPE", "MEDIATYPE"} {
		if t, ok := l.Param(p); ok {
			ct = "image/" + strings.ToLower(strings.TrimPrefix(t, "image/"))
		}
	}
	return b, ct, nil
}

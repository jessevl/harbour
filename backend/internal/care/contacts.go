// @file contacts.go
// @description Contacts as carers: a person who holds a drop-off, a pick-up or a day of care and has no account is a card of the Family book, named by the card's UID. This file finds those cards, gives the engine a Person for each, and gives the address Harbour mails them at.
// Used by: load.go (the engine's people), handoffs.go and rules.go (who may hold a handoff), notify.go and pushnotifier.go (the address of a notice).
//
// A contact never signs in and has no page: they are mailed the asks, with links to answer
// and a contact with no address is simply not mailed. The card is looked up live, so a card deleted or edited
// since is not used with a stale address.
package care

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore/vcard"
	"harbour/internal/care/engine"
	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/household"
)

// cardRow is the part of a Family-book card care reads.
type cardRow struct {
	UID  string `db:"uid"`
	Data string `db:"data"`
}

// NormCardUID compares card UIDs as contacts does: 4.0 cards carry urn:uuid: where 3.0 cards carry the bare UUID.
func NormCardUID(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "urn:uuid:")
}

// contactPeople reads the person cards of the Family book with these UIDs (in either form) as engine people.
func (s *Service) contactPeople(ctx context.Context, ids []string) map[string]model.Person {
	out := map[string]model.Person{}
	if len(ids) == 0 {
		return out
	}
	book, err := s.store.CollectionBySlug(ctx, "", "addressbook", "family-book")
	if err != nil {
		return out
	}
	forms := make([]any, 0, len(ids)*2)
	for _, id := range ids {
		n := NormCardUID(id)
		forms = append(forms, n, "urn:uuid:"+n)
	}
	var rows []cardRow
	err = s.app.DB().Select("uid", "data").From("dav_objects").
		Where(dbx.HashExp{"collection": book.ID, "deletedAt": ""}).
		AndWhere(dbx.NewExp("kind != 'group'")).AndWhere(dbx.In("uid", forms...)).All(&rows)
	if err != nil {
		return out
	}
	for _, r := range rows {
		root, err := contentline.Parse([]byte(r.Data))
		if err != nil {
			continue
		}
		card, err := vcard.Read(root)
		if err != nil || card.Kind == "group" {
			continue
		}
		id := NormCardUID(r.UID)
		name := strings.TrimSpace(card.Name.Full)
		out[id] = model.Person{ID: id, Name: name, Short: shortName(name), Role: model.RoleContact, Email: cardAddress(card)}
	}
	return out
}

// cardAddress is the address Harbour mails a card at: the preferred one, else the first.
func cardAddress(card vcard.Card) string {
	best := ""
	for _, e := range card.Emails {
		v := strings.TrimSpace(e.Value)
		if v == "" {
			continue
		}
		if e.Pref {
			return v
		}
		if best == "" {
			best = v
		}
	}
	return best
}

// referencedIDs lists, once each, the ids the loaded rows name that are not household people: the contacts to look up.
func referencedIDs(in *engine.Inputs, known func(string) bool) []string {
	seen := map[string]bool{}
	var out []string
	add := func(ids ...string) {
		for _, id := range ids {
			if id != "" && !seen[id] && !known(id) {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	ref := func(r *model.HandoffRef) {
		if r != nil {
			add(string(r.By))
		}
	}
	spec := func(b *model.BlockSpec) {
		if b != nil {
			add(b.People...)
			ref(b.Drop)
			ref(b.Pick)
		}
	}
	for _, r := range in.Rules {
		add(r.People...)
		ref(r.Drop)
		ref(r.Pick)
	}
	for _, o := range in.Overrides {
		spec(o.Block)
	}
	for _, h := range in.Handoffs {
		add(string(h.By))
	}
	for _, m := range in.Marks {
		add(m.By)
	}
	for _, a := range in.HelperAway {
		add(a.Helpers...)
	}
	for _, a := range in.Asks {
		add(a.To...)
		add(a.AnsweredBy)
		if a.Proposal != nil {
			add(a.Proposal.People...)
		}
	}
	return out
}

// roleOf says what an id is: an adult or kid of the household, a contact of the Family book (model.RoleContact), or "".
func (s *Service) roleOf(ctx context.Context, id string) string {
	if r, err := s.app.FindRecordById("users", id); err == nil {
		return r.GetString("role")
	}
	if id == NormCardUID(id) && len(s.contactPeople(ctx, []string{id})) > 0 { // stored as the bare lowercase UUID
		return model.RoleContact
	}
	return ""
}

// withContacts makes sure the contacts named by ids are known to the world, for a request that names one no row names yet.
func (s *Service) withContacts(ctx context.Context, w *World, ids ...string) {
	var want []string
	for _, id := range ids {
		if _, ok := w.Person[id]; !ok {
			if _, ok := w.Contacts[id]; !ok {
				want = append(want, id)
			}
		}
	}
	for id, p := range s.contactPeople(ctx, want) {
		if w.Contacts == nil {
			w.Contacts = map[string]model.Person{}
		}
		w.Contacts[id] = p
		w.In.People = append(w.In.People, p)
	}
}

// contactJSON is a contact that holds care, as GET /api/care/contacts lists them: the card's UID, name and the address
// Harbour mails (empty when the card has none, so the person is not mailed).
type contactJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// listContacts answers GET /api/care/contacts: the cards of the Family book that the care names anywhere (a rule, a
// handoff, an override, an ask, away days), so every screen can write their names. Adults and kids, like the Family book.
func (s *Service) listContacts(e *core.RequestEvent) error {
	if _, err := household.Require(e, household.RoleAdult, household.RoleKid); err != nil {
		return err
	}
	today, err := s.today()
	if err != nil {
		return fail(e, err)
	}
	w, err := s.load(e.Request.Context(), nil, today.AddDays(-30), today.AddDays(400))
	if err != nil {
		return fail(e, err)
	}
	out := make([]contactJSON, 0, len(w.Contacts))
	for _, p := range w.Contacts {
		out = append(out, contactJSON{ID: p.ID, Name: p.Name, Email: p.Email})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return e.JSON(http.StatusOK, out)
}

// @file duplicates.go
// @description Duplicates: cards that share an e-mail address or phone number across the Family book and the caller's Only mine, dismissing a pair, and merging two cards (the homes' members follow).
// Used by: routes.go, import.go (onDuplicate=merge).
package contacts

import (
	"context"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/calstore"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
	"harbour/internal/visibility"
)

// DuplicateKey is the shared e-mail address or number.
type DuplicateKey struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// DuplicateGroup is a set of cards that share keys.
type DuplicateGroup struct {
	Keys  []DuplicateKey `json:"keys"`
	Cards []string       `json:"cards"`
}

// Duplicates finds the groups, without the pairs someone dismissed.
func (s *Service) Duplicates(ctx context.Context, v visibility.Viewer) ([]DuplicateGroup, error) {
	bs, err := s.books(ctx, v)
	if err != nil {
		return nil, err
	}
	out := []DuplicateGroup{}
	if len(bs) == 0 {
		return out, nil
	}
	params := dbx.Params{}
	ph := make([]string, len(bs))
	for i, b := range bs {
		k := "b" + string(rune('a'+i))
		params[k] = b.C.ID
		ph[i] = "{:" + k + "}"
	}
	var rows []struct {
		Object string `db:"object"`
		UID    string `db:"uid"`
		Kind   string `db:"kind"`
		Value  string `db:"value"`
	}
	err = s.app.DB().NewQuery("SELECT k.object AS object, o.uid AS uid, k.kind AS kind, k.value AS value FROM dav_contact_keys k JOIN dav_objects o ON o.id = k.object " +
		"WHERE k.collection IN (" + strings.Join(ph, ", ") + ") AND o.deletedAt = ''").Bind(params).All(&rows)
	if err != nil {
		return nil, err
	}
	type cardRef struct{ id, uid string }
	byKey := map[DuplicateKey]map[string]cardRef{}
	for _, r := range rows {
		k := DuplicateKey{r.Kind, r.Value}
		if byKey[k] == nil {
			byKey[k] = map[string]cardRef{}
		}
		byKey[k][r.Object] = cardRef{r.Object, r.UID}
	}
	dismissed := map[string]bool{}
	var ds []struct {
		A string `db:"a"`
		B string `db:"b"`
	}
	if err := s.app.DB().NewQuery("SELECT a, b FROM dav_contact_dismissals").All(&ds); err != nil {
		return nil, err
	}
	for _, d := range ds {
		dismissed[d.A+"|"+d.B] = true
	}
	groups := map[string]*DuplicateGroup{}
	for k, cards := range byKey {
		if len(cards) < 2 {
			continue
		}
		refs := make([]cardRef, 0, len(cards))
		for _, c := range cards {
			refs = append(refs, c)
		}
		sort.Slice(refs, func(i, j int) bool { return normUID(refs[i].uid) < normUID(refs[j].uid) })
		live := false
		for i := range refs {
			for j := i + 1; j < len(refs); j++ {
				if !dismissed[normUID(refs[i].uid)+"|"+normUID(refs[j].uid)] {
					live = true
				}
			}
		}
		if !live {
			continue
		}
		ids := make([]string, len(refs))
		for i, r := range refs {
			ids[i] = r.id
		}
		sort.Strings(ids)
		sig := strings.Join(ids, ",")
		if groups[sig] == nil {
			groups[sig] = &DuplicateGroup{Cards: ids}
		}
		groups[sig].Keys = append(groups[sig].Keys, k)
	}
	for _, g := range groups {
		sort.Slice(g.Keys, func(i, j int) bool { return g.Keys[i].Kind+g.Keys[i].Value < g.Keys[j].Kind+g.Keys[j].Value })
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Cards[0] < out[j].Cards[0] })
	return out, nil
}

// Dismiss remembers that a pair of cards is not a duplicate.
func (s *Service) Dismiss(ctx context.Context, v visibility.Viewer, ids []string) error {
	if len(ids) != 2 || ids[0] == ids[1] {
		return badFields("Send two cards.", map[string]string{"cards": "two different cards"})
	}
	var uids []string
	for _, id := range ids {
		o, _, err := s.openCard(ctx, v, id)
		if err != nil {
			return err
		}
		uids = append(uids, normUID(o.UID))
	}
	sort.Strings(uids)
	_, err := s.app.DB().NewQuery("INSERT OR REPLACE INTO dav_contact_dismissals (a, b, `by`, at) VALUES ({:a}, {:b}, {:by}, {:at})").
		Bind(dbx.Params{"a": uids[0], "b": uids[1], "by": v.User, "at": time.Now().Unix()}).Execute()
	return err
}

// MergeInput is the body of POST /api/contacts/merge.
type MergeInput struct {
	Keep  string            `json:"keep"`
	Drop  string            `json:"drop"`
	ETags map[string]string `json:"etags"`
}

// MergeCards merges the dropped card into the kept one.
func (s *Service) MergeCards(ctx context.Context, v visibility.Viewer, in MergeInput) (*CardJSON, error) {
	if in.Keep == "" || in.Drop == "" || in.Keep == in.Drop {
		return nil, badFields("Choose two cards.", map[string]string{"keep": "two different cards", "drop": "two different cards"})
	}
	keep, _, err := s.openCard(ctx, v, in.Keep)
	if err != nil {
		return nil, err
	}
	drop, _, err := s.openCard(ctx, v, in.Drop)
	if err != nil {
		return nil, err
	}
	for _, o := range []*calstore.Object{keep, drop} {
		if _, err := s.writableBook(ctx, v, o.Collection); err != nil {
			return nil, err
		}
	}
	if in.ETags["keep"] != keep.ETag || in.ETags["drop"] != drop.ETag {
		return nil, s.precondition(ctx, v, in.Keep)
	}
	dropRoot, err := contentline.Parse(drop.Data)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.Edit(ctx, keep.ID, keep.ETag, func(root *contentline.Component) error {
		Merge(root, dropRoot)
		return nil
	}, calstore.PutOptions{Via: "api", Actor: v.User}); err != nil {
		return nil, s.mapMerge(ctx, v, in.Keep, err)
	}
	// Homes that listed the dropped card list the kept one instead.
	for _, b := range []string{drop.Collection} {
		homes, err := s.homesOf(ctx, b, normUID(drop.UID))
		if err != nil {
			return nil, err
		}
		for _, hid := range homes {
			if _, err := s.store.Edit(ctx, hid, "", func(root *contentline.Component) error {
				card, err := vcard.Read(root)
				if err != nil {
					return err
				}
				var next []vcard.Member
				have := map[string]bool{}
				for _, m := range card.Members {
					c := m.Card
					if normUID(c) == normUID(drop.UID) {
						c = keep.UID
					}
					if have[normUID(c)] {
						continue
					}
					have[normUID(c)] = true
					next = append(next, vcard.Member{Card: c, Role: m.Role})
				}
				_, err = vcard.Apply(root, map[string]vcard.Change{"members": {To: mustJSON(next)}})
				return err
			}, calstore.PutOptions{Via: "api", Actor: v.User}); err != nil {
				return nil, err
			}
		}
	}
	if err := s.store.Delete(ctx, drop.Collection, drop.Href, drop.ETag); err != nil {
		return nil, s.mapMerge(ctx, v, in.Keep, err)
	}
	cur, err := s.store.ObjectByID(ctx, keep.ID)
	if err != nil {
		return nil, err
	}
	return s.cardOf(ctx, cur)
}

func (s *Service) mapMerge(ctx context.Context, v visibility.Viewer, keepID string, err error) error {
	if err == calstore.ErrPrecondition {
		return s.precondition(ctx, v, keepID)
	}
	return err
}

// Merge adds to keep what drop has and keep lacks: phones, e-mail addresses and addresses compared by key, URLs and
// knowsVia lines, and nickname, organisation, title and birthday where keep has none. Notes are joined. It changes keep
// in place and returns it.
func Merge(keep, drop *contentline.Component) *contentline.Component {
	k, err1 := vcard.Read(keep)
	d, err2 := vcard.Read(drop)
	if err1 != nil || err2 != nil {
		return keep
	}
	changes := map[string]vcard.Change{}
	set := func(field string, from, to any) {
		changes[field] = vcard.Change{From: mustJSON(from), To: mustJSON(to)}
	}

	phones := append([]vcard.Typed{}, k.Phones...)
	seen := map[string]bool{}
	for _, p := range k.Phones {
		seen[phoneKey(p.Value)] = true
	}
	for _, p := range d.Phones {
		if !seen[phoneKey(p.Value)] {
			seen[phoneKey(p.Value)] = true
			p.Pref = false
			phones = append(phones, p)
		}
	}
	if len(phones) != len(k.Phones) {
		set("phones", k.Phones, phones)
	}
	emails := append([]vcard.Typed{}, k.Emails...)
	seen = map[string]bool{}
	for _, e := range k.Emails {
		seen[strings.ToLower(strings.TrimSpace(e.Value))] = true
	}
	for _, e := range d.Emails {
		key := strings.ToLower(strings.TrimSpace(e.Value))
		if !seen[key] {
			seen[key] = true
			e.Pref = false
			emails = append(emails, e)
		}
	}
	if len(emails) != len(k.Emails) {
		set("emails", k.Emails, emails)
	}
	addrs := append([]vcard.Address{}, k.Addresses...)
	seen = map[string]bool{}
	for _, a := range k.Addresses {
		seen[addrKey(a)] = true
	}
	for _, a := range d.Addresses {
		if !seen[addrKey(a)] {
			seen[addrKey(a)] = true
			addrs = append(addrs, a)
		}
	}
	if len(addrs) != len(k.Addresses) {
		set("addresses", k.Addresses, addrs)
	}
	urls := append([]string{}, k.URLs...)
	seen = map[string]bool{}
	for _, u := range k.URLs {
		seen[strings.ToLower(u)] = true
	}
	for _, u := range d.URLs {
		if !seen[strings.ToLower(u)] {
			seen[strings.ToLower(u)] = true
			urls = append(urls, u)
		}
	}
	if len(urls) != len(k.URLs) {
		set("urls", k.URLs, urls)
	}
	via := append([]vcard.KnowsVia{}, k.KnowsVia...)
	haveVia := map[vcard.KnowsVia]bool{}
	for _, x := range k.KnowsVia {
		haveVia[x] = true
	}
	for _, x := range d.KnowsVia {
		if !haveVia[x] {
			haveVia[x] = true
			via = append(via, x)
		}
	}
	if len(via) != len(k.KnowsVia) {
		set("knowsVia", k.KnowsVia, via)
	}
	if k.Nickname == "" && d.Nickname != "" {
		set("nickname", k.Nickname, d.Nickname)
	}
	if (k.Org == "" && d.Org != "") || (k.Title == "" && d.Title != "") {
		// org and title are separate fields
		if k.Org == "" && d.Org != "" {
			set("org", k.Org, d.Org)
		}
		if k.Title == "" && d.Title != "" {
			set("title", k.Title, d.Title)
		}
	}
	if k.Birthday == "" && d.Birthday != "" {
		set("birthday", k.Birthday, d.Birthday)
	}
	switch {
	case d.Notes == "" || strings.Contains(k.Notes, d.Notes):
	case k.Notes == "":
		set("notes", k.Notes, d.Notes)
	default:
		set("notes", k.Notes, k.Notes+"\n"+d.Notes)
	}
	_, _ = vcard.Apply(keep, changes)
	return keep
}

func phoneKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' || r == '+' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func addrKey(a vcard.Address) string {
	return strings.ToLower(strings.TrimSpace(a.Street)) + "|" + strings.ToLower(strings.ReplaceAll(a.Postcode, " ", ""))
}

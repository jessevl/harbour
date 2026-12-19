// @file recipients_suggest.go
// @description Recipient suggestions (compose.md "Recipients"): GET /api/mail/recipients searches the cards
// of every address book the caller can see (through visibility: the Family book and their own Only mine) and the
// people they correspond with (written to or heard from in the last year, from the index of the mail accounts they
// can read; automated mail, lists, junk and trash are left out). Homes list their adult members with an address.
// Answers are ranked by how well they match, then by how much the caller writes with them, then homes before cards
// before correspondents, then by name.
// Used by: routes_compose.go.
package mail

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/props"
	"harbour/internal/visibility"
)

// RecipientHit is one answer of the recipient search.
type RecipientHit struct {
	Kind    string   `json:"kind"`
	Home    string   `json:"home,omitempty"`
	Name    string   `json:"name"`
	Address string   `json:"address,omitempty"`
	Card    string   `json:"card,omitempty"`
	Members []Member `json:"members,omitempty"`
	Homes   []string `json:"homes,omitempty"`
}

type bookCard struct {
	uid, name, kind string
	emails          []string
	members         []string
	roles           map[string]string // member uid -> role
}

const correspondentWindow = 365 * 24 * time.Hour

func trimURN(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "urn:uuid:")
}

// loadCards reads the cards of the address books the person can see. Address books are not rule-driven, but which
// ones a person sees is visibility's to say.
func (s *Service) loadCards(ctx context.Context, p *household.Person) ([]bookCard, error) {
	vis := visibility.New(s.app, calstore.New(s.app))
	books, err := vis.Collections(ctx, viewerOfPerson(p), "addressbook")
	if err != nil {
		return nil, fmt.Errorf("address books: %w", err)
	}
	if len(books) == 0 {
		return nil, nil
	}
	params := dbx.Params{}
	var keys []string
	for i, b := range books {
		k := fmt.Sprintf("b%d", i)
		params[k] = b.Collection.ID
		keys = append(keys, "{:"+k+"}")
	}
	var rows []cardRow
	err = s.app.DB().NewQuery(`SELECT o.uid, o.data, o.kind, COALESCE(o.members, '[]') AS members, '' AS folder
		FROM dav_objects o WHERE o.collection IN (` + strings.Join(keys, ", ") + `) AND o.component = 'VCARD' AND o.deletedAt = ''
		ORDER BY o.uid`).Bind(params).All(&rows)
	if err != nil {
		return nil, fmt.Errorf("read cards: %w", err)
	}
	out := make([]bookCard, 0, len(rows))
	for _, r := range rows {
		c := bookCard{uid: r.UID, kind: r.Kind, members: jsonStrings(r.Members), roles: map[string]string{}}
		if m := fnRe.FindStringSubmatch(r.Data); m != nil {
			c.name = strings.TrimSpace(m[1])
		}
		for _, m := range emailLineRe.FindAllStringSubmatch(r.Data, -1) {
			c.emails = append(c.emails, m[1])
		}
		if r.Kind == "group" {
			if root, err := contentline.Parse([]byte(r.Data)); err == nil {
				for _, l := range root.All(props.PropRole) {
					if m, ok := l.Param(props.ParamMember); ok {
						c.roles[trimURN(m)] = strings.ToLower(strings.TrimSpace(l.Value))
					}
				}
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// adultRole says whether a member of a home is a parent or a sitter.
func adultRole(role string) bool { return role == "parent" || role == "sitter" }

// correspondent is someone the person wrote to or heard from.
type correspondent struct {
	name           string
	sent, received int
	last           string
}

func (c correspondent) score() int { return 3*c.sent + c.received }

// correspondents reads the index of the accounts the person can read: who they wrote to (To and Cc of their own
// mail) and who wrote to them, in the last year. Their own addresses are left out.
func (s *Service) correspondents(p *household.Person) map[string]*correspondent {
	out := map[string]*correspondent{}
	accs, err := s.accountsOf(p)
	if err != nil || len(accs) == 0 {
		return out
	}
	own := map[string]bool{}
	params := dbx.Params{"f": ledgerTime(s.now().Add(-correspondentWindow))}
	var keys []string
	for i, a := range accs {
		own[strings.ToLower(a.GetString("address"))] = true
		k := fmt.Sprintf("a%d", i)
		params[k] = a.Id
		keys = append(keys, "{:"+k+"}")
	}
	in := strings.Join(keys, ", ")
	type row struct {
		Address string `db:"address"`
		Name    string `db:"name"`
		N       int    `db:"n"`
		Last    string `db:"last"`
	}
	add := func(rows []row, sent bool) {
		for _, r := range rows {
			addr := strings.ToLower(strings.TrimSpace(r.Address))
			if addr == "" || own[addr] || !strings.Contains(addr, "@") {
				continue
			}
			c := out[addr]
			if c == nil {
				c = &correspondent{}
				out[addr] = c
			}
			if c.name == "" || sent {
				c.name = strings.TrimSpace(r.Name)
			}
			if sent {
				c.sent += r.N
			} else {
				c.received += r.N
			}
			if r.Last > c.last {
				c.last = r.Last
			}
		}
	}
	for _, field := range []string{`"to"`, "cc"} {
		var rows []row
		err := s.app.DB().NewQuery(`SELECT LOWER(json_extract(j.value, '$.address')) AS address,
				MAX(COALESCE(json_extract(j.value, '$.name'), '')) AS name, COUNT(DISTINCT m.messageId) AS n, MAX(m.date) AS last
			FROM mail_messages m, json_each(CASE WHEN json_type(m.` + field + `) = 'array' THEN m.` + field + ` ELSE '[]' END) j
			WHERE m.account IN (` + in + `) AND m.own = TRUE AND m.date >= {:f} AND json_type(j.value) = 'object'
			GROUP BY 1`).Bind(params).All(&rows)
		if err != nil {
			s.app.Logger().Warn("mail: correspondents not read", "error", err)
			continue
		}
		add(rows, true)
	}
	var rows []row
	err = s.app.DB().NewQuery(`SELECT LOWER(m.fromAddr) AS address, MAX(m.fromName) AS name, COUNT(DISTINCT m.messageId) AS n, MAX(m.date) AS last
		FROM mail_messages m JOIN mail_folders f ON f.id = m.folder
		WHERE m.account IN (` + in + `) AND m.own = FALSE AND m.automated = FALSE AND m.listId = '' AND m.fromAddr != ''
			AND f.role NOT IN ('junk', 'trash') AND m.date >= {:f}
		GROUP BY 1`).Bind(params).All(&rows)
	if err != nil {
		s.app.Logger().Warn("mail: correspondents not read", "error", err)
	} else {
		add(rows, false)
	}
	return out
}

// matchRank is 0 when a word of a field starts with q (or q is empty), 1 when a field contains q, -1 otherwise.
func matchRank(q string, fields ...string) int {
	if q == "" {
		return 0
	}
	best := -1
	for _, f := range fields {
		f = strings.ToLower(f)
		if !strings.Contains(f, q) {
			continue
		}
		best = 1
		for _, w := range strings.FieldsFunc(f, func(r rune) bool { return strings.ContainsRune(" .@-_<>\"'", r) }) {
			if strings.HasPrefix(w, q) {
				return 0
			}
		}
		if strings.HasPrefix(f, q) {
			return 0
		}
	}
	return best
}

type ranked struct {
	hit          RecipientHit
	match, score int
	tier         int
}

// Recipients answers the recipient search for the person.
func (s *Service) Recipients(ctx context.Context, p *household.Person, q string, limit int) ([]RecipientHit, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	q = strings.ToLower(strings.TrimSpace(q))
	cards, err := s.loadCards(ctx, p)
	if err != nil {
		return nil, err
	}
	corr := s.correspondents(p)
	scoreOf := func(addr string) int {
		if c := corr[strings.ToLower(addr)]; c != nil {
			return c.score()
		}
		return 0
	}
	byUID := map[string]bookCard{}
	homesOf := map[string][]string{}
	for _, c := range cards {
		byUID[trimURN(c.uid)] = c
	}
	for _, c := range cards {
		if c.kind == "group" {
			for _, m := range c.members {
				homesOf[trimURN(m)] = append(homesOf[trimURN(m)], c.name)
			}
		}
	}
	var all []ranked
	seen := map[string]bool{}
	seenHome := map[string]bool{}
	for _, c := range cards {
		if c.kind == "group" {
			if seenHome[trimURN(c.uid)] {
				continue
			}
			var members []Member
			fields := []string{c.name}
			score := 0
			for _, m := range c.members {
				mc := byUID[trimURN(m)]
				role := c.roles[trimURN(m)]
				fields = append(fields, mc.name)
				if adultRole(role) && len(mc.emails) > 0 {
					members = append(members, Member{Name: mc.name, Address: mc.emails[0], Role: role})
					score += scoreOf(mc.emails[0])
				}
			}
			if r := matchRank(q, fields...); len(members) > 0 && r >= 0 {
				seenHome[trimURN(c.uid)] = true
				all = append(all, ranked{RecipientHit{Kind: "home", Home: c.uid, Name: c.name, Members: members}, r, score, 0})
			}
			continue
		}
		for _, e := range c.emails {
			k := strings.ToLower(e)
			if r := matchRank(q, c.name, e); r >= 0 && !seen[k] {
				seen[k] = true
				all = append(all, ranked{RecipientHit{Kind: "person", Name: c.name, Address: e, Card: c.uid, Homes: homesOf[trimURN(c.uid)]}, r, scoreOf(e), 1})
			}
		}
	}
	for addr, c := range corr {
		if seen[addr] {
			continue
		}
		if r := matchRank(q, c.name, addr); r >= 0 {
			seen[addr] = true
			all = append(all, ranked{RecipientHit{Kind: "person", Name: firstNonEmpty(c.name, addr), Address: addr}, r, c.score(), 2})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		switch {
		case a.match != b.match:
			return a.match < b.match
		case a.score != b.score:
			return a.score > b.score
		case a.tier != b.tier:
			return a.tier < b.tier
		case !strings.EqualFold(a.hit.Name, b.hit.Name):
			return strings.ToLower(a.hit.Name) < strings.ToLower(b.hit.Name)
		}
		return a.hit.Address < b.hit.Address
	})
	if len(all) > limit {
		all = all[:limit]
	}
	out := make([]RecipientHit, 0, len(all))
	for _, r := range all {
		out = append(out, r.hit)
	}
	return out, nil
}

// @file vcard.go
// @description The JSON model of a card (contacts.md, The card), Validate, Read and ReadIndex for vCard 3.0 and 4.0.
// Used by: internal/calstore (Put), internal/contacts, internal/visibility.
//
// A card is read from its lines and never rebuilt from the model: the model names the fields Harbour edits, and every
// other line (Apple's itemN groups, X-ABLabel, PHOTO, X- properties of any client) stays as stored.
package vcard

import (
	"fmt"
	"regexp"
	"strings"

	"harbour/internal/calstore/idx"
	"harbour/internal/calstore/patch"
	"harbour/internal/contentline"
	"harbour/internal/props"
)

// InvalidError is a failed precondition of an address object resource (RFC 6352 §6.3.2.1); Precondition is the element
// name without its prefix, for example "valid-address-data".
type InvalidError struct{ Precondition, Message string }

func (e *InvalidError) Error() string { return fmt.Sprintf("%s: %s", e.Precondition, e.Message) }

func invalid(pre, format string, args ...any) error {
	return &InvalidError{Precondition: pre, Message: fmt.Sprintf(format, args...)}
}

// Change is one field of a PATCH: the value the writer started from and the value it wants.
type Change = patch.Change

// Name is FN and N.
type Name struct {
	Full   string `json:"full,omitempty"`
	Given  string `json:"given,omitempty"`
	Family string `json:"family,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	Suffix string `json:"suffix,omitempty"`
}

// Typed is a phone number or an email address.
type Typed struct {
	Value string   `json:"value"`
	Types []string `json:"types,omitempty"`
	Pref  bool     `json:"pref,omitempty"`
}

// Address is an ADR.
type Address struct {
	Street   string   `json:"street,omitempty"`
	Locality string   `json:"locality,omitempty"`
	Region   string   `json:"region,omitempty"`
	Postcode string   `json:"postcode,omitempty"`
	Country  string   `json:"country,omitempty"`
	Types    []string `json:"types,omitempty"`
	Label    string   `json:"label,omitempty"`
}

// KnowsVia is one X-HARBOUR-KNOWS-VIA line.
type KnowsVia struct {
	Person string `json:"person"`
	How    string `json:"how,omitempty"`
}

// Member is one member of a home with the role its X-HARBOUR-ROLE line gives. ID is filled in by the contacts package.
type Member struct {
	Card string `json:"card"`
	ID   string `json:"id,omitempty"`
	Role string `json:"role,omitempty"` // parent | child | sitter | teacher | other
}

// Card holds the modelled fields of one vCard.
type Card struct {
	UID       string     `json:"-"`
	Version   string     `json:"-"`
	HasPhoto  bool       `json:"-"`
	Kind      string     `json:"kind,omitempty"` // individual | group | org
	Name      Name       `json:"name"`
	Nickname  string     `json:"nickname,omitempty"`
	Org       string     `json:"org,omitempty"`
	Title     string     `json:"title,omitempty"`
	Phones    []Typed    `json:"phones,omitempty"`
	Emails    []Typed    `json:"emails,omitempty"`
	Addresses []Address  `json:"addresses,omitempty"`
	Birthday  string     `json:"birthday,omitempty"` // 2018-12-02, or --12-02 without a year
	Notes     string     `json:"notes,omitempty"`
	URLs      []string   `json:"urls,omitempty"`
	User      string     `json:"user,omitempty"`
	KnowsVia  []KnowsVia `json:"knowsVia,omitempty"`
	Members   []Member   `json:"members,omitempty"`
}

// Validate checks a parsed object: one VCARD, version 3.0 or 4.0, with a UID.
func Validate(root *contentline.Component) error {
	if root.Name != "VCARD" {
		return invalid("valid-address-data", "the object is a %s, not a VCARD", root.Name)
	}
	v := root.Get("VERSION")
	if v == nil || (strings.TrimSpace(v.Value) != "3.0" && strings.TrimSpace(v.Value) != "4.0") {
		return invalid("supported-address-data", "only vCard 3.0 and 4.0 are stored")
	}
	if len(root.Children) > 0 {
		return invalid("valid-address-data", "a vCard has no nested components")
	}
	if u := root.Get("UID"); u == nil || strings.TrimSpace(u.Value) == "" {
		return invalid("valid-address-data", "a card needs a UID")
	}
	if root.Get("FN") == nil && root.Get("N") == nil {
		return invalid("valid-address-data", "a card needs a name (FN)")
	}
	if err := root.Check(); err != nil {
		return invalid("valid-address-data", "%v", err)
	}
	return nil
}

// UID returns the card's UID ("" when there is none).
func UID(root *contentline.Component) string {
	if u := root.Get("UID"); u != nil {
		return strings.TrimSpace(u.Value)
	}
	return ""
}

func version(root *contentline.Component) string {
	if v := root.Get("VERSION"); v != nil {
		return strings.TrimSpace(v.Value)
	}
	return "4.0"
}

// memberName and kindName are the 3.0 (Apple) and 4.0 spellings of the group properties.
func memberName(v string) string {
	if v == "3.0" {
		return "X-ADDRESSBOOKSERVER-MEMBER"
	}
	return "MEMBER"
}

// memberLines reads either spelling, whatever the version says, because clients mix them.
func memberLines(root *contentline.Component) []*contentline.Line {
	return append(root.All("MEMBER"), root.All("X-ADDRESSBOOKSERVER-MEMBER")...)
}

// Read returns the modelled fields of a card.
func Read(root *contentline.Component) (Card, error) {
	if root.Name != "VCARD" {
		return Card{}, invalid("valid-address-data", "the object is a %s, not a VCARD", root.Name)
	}
	ver := version(root)
	c := Card{UID: UID(root), Version: ver, Kind: "individual", HasPhoto: root.Get("PHOTO") != nil}
	text := func(name string) string {
		if l := root.Get(name); l != nil {
			return l.Text()
		}
		return ""
	}
	for _, name := range []string{"KIND", "X-ADDRESSBOOKSERVER-KIND"} {
		if l := root.Get(name); l != nil {
			if k := strings.ToLower(strings.TrimSpace(l.Value)); k == "group" || k == "org" || k == "individual" {
				c.Kind = k
			}
		}
	}
	c.Name = readName(root)
	if l := root.Get("NICKNAME"); l != nil {
		if tl := l.TextList(); len(tl) > 0 {
			c.Nickname = tl[0]
		}
	}
	if l := root.Get("ORG"); l != nil {
		c.Org = contentline.Unescape(contentline.SplitEscaped(l.Value, ';')[0])
	}
	c.Title = text("TITLE")
	c.Notes = text("NOTE")
	for _, l := range root.All("TEL") {
		c.Phones = append(c.Phones, readTyped(l, true))
	}
	for _, l := range root.All("EMAIL") {
		c.Emails = append(c.Emails, readTyped(l, false))
	}
	for _, l := range root.All("ADR") {
		c.Addresses = append(c.Addresses, readAddress(root, l))
	}
	for _, l := range root.All("URL") {
		if v := strings.TrimSpace(l.Value); v != "" {
			c.URLs = append(c.URLs, v)
		}
	}
	if l := root.Get("BDAY"); l != nil {
		c.Birthday, _ = parseBirthday(l)
	}
	c.User = strings.TrimSpace(text(props.PropUser))
	for _, l := range root.All(props.PropKnowsVia) {
		p, _ := l.Param(props.ParamPerson)
		c.KnowsVia = append(c.KnowsVia, KnowsVia{Person: p, How: l.Text()})
	}
	roles := map[string]string{}
	for _, l := range root.All(props.PropRole) {
		if m, ok := l.Param(props.ParamMember); ok {
			roles[m] = strings.ToLower(strings.TrimSpace(l.Value))
		}
	}
	for _, l := range memberLines(root) {
		m := strings.TrimSpace(l.Value)
		role := roles[m]
		if role == "" {
			role = "other"
		}
		c.Members = append(c.Members, Member{Card: m, Role: role})
	}
	return c, nil
}

func readName(root *contentline.Component) Name {
	var n Name
	if l := root.Get("FN"); l != nil {
		n.Full = l.Text()
	}
	if l := root.Get("N"); l != nil {
		p := contentline.SplitEscaped(l.Value, ';')
		get := func(i int) string {
			if i < len(p) {
				return contentline.Unescape(p[i])
			}
			return ""
		}
		n.Family, n.Given, n.Prefix, n.Suffix = get(0), get(1), get(3), get(4)
	}
	return n
}

// typeParams returns the lower-cased TYPE values of a line (comma lists and repeated parameters), and whether it is preferred.
func typeParams(l *contentline.Line) (types []string, pref bool) {
	for _, p := range l.Params {
		switch p.Name {
		case "TYPE":
			for _, v := range p.Values {
				for _, t := range strings.Split(v, ",") {
					t = strings.ToLower(strings.TrimSpace(t))
					switch t {
					case "":
					case "pref":
						pref = true
					default:
						types = append(types, t)
					}
				}
			}
		case "PREF":
			if len(p.Values) > 0 && p.Values[0] != "" {
				pref = true
			}
		}
	}
	return types, pref
}

func readTyped(l *contentline.Line, phone bool) Typed {
	v := strings.TrimSpace(contentline.Unescape(l.Value))
	if phone && len(v) > 4 && strings.EqualFold(v[:4], "tel:") {
		v = v[4:]
	}
	if !phone && len(v) > 7 && strings.EqualFold(v[:7], "mailto:") {
		v = v[7:]
	}
	t := Typed{Value: v}
	t.Types, t.Pref = typeParams(l)
	return t
}

func readAddress(root *contentline.Component, l *contentline.Line) Address {
	p := contentline.SplitEscaped(l.Value, ';')
	get := func(i int) string {
		if i < len(p) {
			return contentline.Unescape(p[i])
		}
		return ""
	}
	a := Address{Street: get(2), Locality: get(3), Region: get(4), Postcode: get(5), Country: get(6)}
	a.Types, _ = typeParams(l)
	if lab, ok := l.Param("LABEL"); ok {
		a.Label = lab
	} else if l.Group != "" {
		for _, x := range root.All("X-ABLabel") {
			if x.Group == l.Group {
				a.Label = x.Text()
			}
		}
	}
	return a
}

var (
	reFull    = regexp.MustCompile(`^(\d{4})-?(\d{2})-?(\d{2})(?:T.*)?$`)
	reNoYear  = regexp.MustCompile(`^--(\d{2})-?(\d{2})$`)
	omitYears = map[string]bool{"1604": true, "1900": true}
)

// parseBirthday normalises a BDAY to 2018-12-02, or --12-02 when the year is unknown (a missing year, or Apple's 1604
// with X-APPLE-OMIT-YEAR). The second result is the month and day as "MM-DD".
func parseBirthday(l *contentline.Line) (day, md string) {
	v := strings.TrimSpace(l.Value)
	if m := reNoYear.FindStringSubmatch(v); m != nil {
		return "--" + m[1] + "-" + m[2], m[1] + "-" + m[2]
	}
	if m := reFull.FindStringSubmatch(v); m != nil {
		if omit, ok := l.Param("X-APPLE-OMIT-YEAR"); ok && (omit == m[1] || omitYears[m[1]]) {
			return "--" + m[2] + "-" + m[3], m[2] + "-" + m[3]
		}
		return m[1] + "-" + m[2] + "-" + m[3], m[2] + "-" + m[3]
	}
	return "", ""
}

// ReadIndex reads the index columns of a card; phone keys are normalised with the household's region.
func ReadIndex(root *contentline.Component, region string) (idx.Index, error) {
	card, err := Read(root)
	if err != nil {
		return idx.Index{}, err
	}
	ix := idx.Index{
		FN: card.Name.Full, Kind: card.Kind, BDay: card.Birthday, UserRef: card.User, Version: card.Version,
	}
	if ix.FN == "" {
		ix.FN = strings.TrimSpace(card.Name.Given + " " + card.Name.Family)
	}
	switch {
	case card.Name.Family != "":
		ix.SortName = strings.ToLower(strings.TrimSpace(card.Name.Family + " " + card.Name.Given))
	default:
		ix.SortName = strings.ToLower(ix.FN)
	}
	if l := root.Get("BDAY"); l != nil {
		_, ix.BDayMD = parseBirthday(l)
	}
	for _, m := range card.Members {
		ix.Members = append(ix.Members, m.Card)
	}
	seen := map[idx.ContactKey]bool{}
	addKey := func(k idx.ContactKey) {
		if k.Value != "" && !seen[k] {
			seen[k] = true
			ix.Keys = append(ix.Keys, k)
		}
	}
	var words []string
	for _, e := range card.Emails {
		if v := strings.ToLower(strings.TrimSpace(e.Value)); v != "" {
			addKey(idx.ContactKey{Kind: "email", Value: v})
			words = append(words, v)
		}
	}
	for _, p := range card.Phones {
		if v, ok := NormalizePhone(p.Value, region); ok {
			addKey(idx.ContactKey{Kind: "phone", Value: v})
		}
		words = append(words, p.Value)
	}
	// Searchable text beside the name: nickname, organisation, title, notes, addresses.
	words = append([]string{card.Nickname, card.Org, card.Title, card.Notes}, words...)
	for _, a := range card.Addresses {
		words = append(words, a.Street, a.Locality, a.Postcode)
	}
	var kept []string
	for _, w := range words {
		if w = strings.TrimSpace(w); w != "" {
			kept = append(kept, w)
		}
	}
	ix.Notes = capBytes(strings.Join(kept, " "), 10_000)
	return ix, nil
}

func capBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && (s[n]&0xC0) == 0x80 {
		n--
	}
	return s[:n]
}

// @file apply.go
// @description Applies a JSON change (per-property merge) to a parsed vCard, and builds a new vCard 4.0 from a card.
// Used by: internal/contacts (PATCH, import, merge, home creation).
//
// Lists are matched to the existing lines by value: a number, address or member that stays keeps its raw bytes, its
// Apple itemN group and its X-ABLabel. Removed values lose their lines (and a label whose group went empty); new
// values are added after the last line of their kind, in the card's own version.
package vcard

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"harbour/internal/calstore/patch"
	"harbour/internal/contentline"
	"harbour/internal/props"
)

// Now is the clock for REV; tests replace it.
var Now = time.Now

type fieldDef struct {
	get func(c *Card) any
	set func(root *contentline.Component, to json.RawMessage) error
}

var fields map[string]fieldDef

func decode(raw json.RawMessage, v any) error { return patch.Decode(raw, v) }

func init() {
	text := func(prop string, get func(c *Card) *string) fieldDef {
		return fieldDef{
			get: func(c *Card) any { return *get(c) },
			set: func(root *contentline.Component, to json.RawMessage) error {
				var s string
				if err := decode(to, &s); err != nil {
					return err
				}
				setText(root, prop, s)
				return nil
			},
		}
	}
	fields = map[string]fieldDef{
		"nickname": text("NICKNAME", func(c *Card) *string { return &c.Nickname }),
		"title":    text("TITLE", func(c *Card) *string { return &c.Title }),
		"notes":    text("NOTE", func(c *Card) *string { return &c.Notes }),
		"user": {
			get: func(c *Card) any { return c.User },
			set: func(root *contentline.Component, to json.RawMessage) error {
				var s string
				if err := decode(to, &s); err != nil {
					return err
				}
				setRaw(root, props.PropUser, strings.TrimSpace(s))
				return nil
			},
		},
		"name":      {get: func(c *Card) any { return c.Name }, set: setName},
		"org":       {get: func(c *Card) any { return c.Org }, set: setOrg},
		"birthday":  {get: func(c *Card) any { return c.Birthday }, set: setBirthday},
		"phones":    {get: func(c *Card) any { return c.Phones }, set: func(r *contentline.Component, to json.RawMessage) error { return setTyped(r, "TEL", to) }},
		"emails":    {get: func(c *Card) any { return c.Emails }, set: func(r *contentline.Component, to json.RawMessage) error { return setTyped(r, "EMAIL", to) }},
		"addresses": {get: func(c *Card) any { return c.Addresses }, set: setAddresses},
		"urls":      {get: func(c *Card) any { return c.URLs }, set: setURLs},
		"knowsVia":  {get: func(c *Card) any { return c.KnowsVia }, set: setKnowsVia},
		"members":   {get: func(c *Card) any { return c.Members }, set: setMembers},
	}
}

// applyOrder keeps the order of the lines Apply adds stable.
var applyOrder = []string{"name", "nickname", "org", "title", "phones", "emails", "addresses", "birthday", "notes", "urls", "user", "knowsVia", "members"}

// Apply writes the changes into root. Each names the value the writer started from; where the stored value differs
// the change is still written (last writer wins) and the field is returned in conflicts. Nothing is written when no
// change alters the text; otherwise REV is set.
func Apply(root *contentline.Component, changes map[string]Change) (conflicts []string, err error) {
	for name := range changes {
		if _, ok := fields[name]; !ok {
			switch name {
			case "kind", "photo":
				return nil, fmt.Errorf("%s cannot be changed", name)
			}
			return nil, fmt.Errorf("unknown field %q", name)
		}
	}
	if len(changes) == 0 {
		return nil, nil
	}
	cur, err := Read(root)
	if err != nil {
		return nil, err
	}
	before := root.Bytes()
	for _, name := range applyOrder {
		ch, ok := changes[name]
		if !ok {
			continue
		}
		def := fields[name]
		if len(ch.From) > 0 && !patch.Same(def.get(&cur), ch.From) {
			conflicts = append(conflicts, name)
		}
		if patch.Same(def.get(&cur), ch.To) {
			continue
		}
		if err := def.set(root, ch.To); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if string(root.Bytes()) == string(before) {
		return conflicts, nil
	}
	if err := root.Check(); err != nil {
		return nil, err
	}
	setRaw(root, "REV", revNow(root, Now()))
	sort.Strings(conflicts)
	return conflicts, nil
}

// ---- lines --------------------------------------------------------------------------------------------------------

func setText(root *contentline.Component, name, s string) {
	if s == "" {
		root.Remove(func(l *contentline.Line) bool { return strings.EqualFold(l.Name, name) })
		return
	}
	if l := root.Get(name); l != nil {
		l.SetText(s)
		return
	}
	root.Add(contentline.NewTextLine(name, s))
}

func setRaw(root *contentline.Component, name, v string) {
	if v == "" {
		root.Remove(func(l *contentline.Line) bool { return strings.EqualFold(l.Name, name) })
		return
	}
	if l := root.Get(name); l != nil {
		l.Value = v
		return
	}
	root.Add(contentline.NewLine(name, v))
}

func setName(root *contentline.Component, to json.RawMessage) error {
	var n Name
	if err := decode(to, &n); err != nil {
		return err
	}
	full := n.Full
	if full == "" {
		full = strings.TrimSpace(strings.Join(nonEmpty(n.Prefix, n.Given, n.Family, n.Suffix), " "))
	}
	if full == "" {
		return fmt.Errorf("a card needs a name")
	}
	setText(root, "FN", full)
	esc := contentline.Escape
	if l := root.Get("N"); l != nil {
		p := contentline.SplitEscaped(l.Value, ';')
		for len(p) < 5 {
			p = append(p, "")
		}
		p[0], p[1], p[3], p[4] = esc(n.Family), esc(n.Given), esc(n.Prefix), esc(n.Suffix)
		l.Value = strings.Join(p[:5], ";")
	} else if n.Family != "" || n.Given != "" || n.Prefix != "" || n.Suffix != "" {
		root.Add(contentline.NewLine("N", strings.Join([]string{esc(n.Family), esc(n.Given), "", esc(n.Prefix), esc(n.Suffix)}, ";")))
	}
	return nil
}

func nonEmpty(s ...string) []string {
	var out []string
	for _, v := range s {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func setOrg(root *contentline.Component, to json.RawMessage) error {
	var s string
	if err := decode(to, &s); err != nil {
		return err
	}
	if s == "" {
		setRaw(root, "ORG", "")
		return nil
	}
	if l := root.Get("ORG"); l != nil {
		p := contentline.SplitEscaped(l.Value, ';')
		p[0] = contentline.Escape(s)
		l.Value = strings.Join(p, ";")
		return nil
	}
	root.Add(contentline.NewLine("ORG", contentline.Escape(s)+";"))
	return nil
}

func setBirthday(root *contentline.Component, to json.RawMessage) error {
	var s string
	if err := decode(to, &s); err != nil {
		return err
	}
	if s == "" {
		setRaw(root, "BDAY", "")
		return nil
	}
	var year, md string
	switch {
	case reNoYear.MatchString(s):
		m := reNoYear.FindStringSubmatch(s)
		md = m[1] + "-" + m[2]
	case reFull.MatchString(s):
		m := reFull.FindStringSubmatch(s)
		year, md = m[1], m[2]+"-"+m[3]
	default:
		return fmt.Errorf("birthday %q is not YYYY-MM-DD or --MM-DD", s)
	}
	l := root.Get("BDAY")
	if l == nil {
		l = contentline.NewLine("BDAY", "")
		root.Add(l)
	}
	l.SetParam("X-APPLE-OMIT-YEAR")
	switch {
	case year != "":
		l.Value = year + "-" + md
	case version(root) == "3.0":
		l.Value = "1604-" + md
		l.SetParam("X-APPLE-OMIT-YEAR", "1604")
	default:
		l.Value = "--" + strings.ReplaceAll(md, "-", "")
	}
	return nil
}

// typeParam writes the TYPE and preference parameters in the card's version: TYPE=pref in 3.0, PREF=1 in 4.0.
func typeParam(root *contentline.Component, l *contentline.Line, types []string, pref bool) {
	types = append([]string(nil), types...)
	l.SetParam("PREF")
	if pref {
		if version(root) == "3.0" {
			types = append(types, "pref")
		} else {
			l.SetParam("PREF", "1")
		}
	}
	if len(types) == 0 {
		l.SetParam("TYPE")
	} else {
		l.SetParam("TYPE", types...)
	}
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x := append([]string(nil), a...)
	y := append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// dropOrphanLabels removes Apple X-ABLabel lines whose itemN group no longer holds another line.
func dropOrphanLabels(root *contentline.Component) {
	used := map[string]bool{}
	for _, l := range root.Lines {
		if l.Group != "" && !strings.EqualFold(l.Name, "X-ABLabel") {
			used[l.Group] = true
		}
	}
	root.Remove(func(l *contentline.Line) bool {
		return l.Group != "" && strings.EqualFold(l.Name, "X-ABLabel") && !used[l.Group]
	})
}

func lower(ts []string) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = strings.ToLower(t)
	}
	return out
}

func setTyped(root *contentline.Component, name string, to json.RawMessage) error {
	var want []Typed
	if err := decode(to, &want); err != nil {
		return err
	}
	phone := name == "TEL"
	key := func(v string) string {
		v = strings.TrimSpace(v)
		if !phone {
			return strings.ToLower(v)
		}
		return v
	}
	used := make([]bool, len(want))
	root.Remove(func(l *contentline.Line) bool {
		if l.Name != name {
			return false
		}
		cur := readTyped(l, phone)
		for i, w := range want {
			if used[i] || key(w.Value) != key(cur.Value) {
				continue
			}
			used[i] = true
			if !sameSet(cur.Types, lower(w.Types)) || cur.Pref != w.Pref {
				typeParam(root, l, lower(w.Types), w.Pref)
			}
			return false
		}
		return true
	})
	for i, w := range want {
		if used[i] {
			continue
		}
		if strings.TrimSpace(w.Value) == "" {
			return fmt.Errorf("%s needs a value", strings.ToLower(name))
		}
		l := contentline.NewLine(name, contentline.Escape(strings.TrimSpace(w.Value)))
		typeParam(root, l, lower(w.Types), w.Pref)
		root.Add(l)
	}
	dropOrphanLabels(root)
	return nil
}

func adrValue(a Address) string {
	e := contentline.Escape
	return strings.Join([]string{"", "", e(a.Street), e(a.Locality), e(a.Region), e(a.Postcode), e(a.Country)}, ";")
}

func setAddresses(root *contentline.Component, to json.RawMessage) error {
	var want []Address
	if err := decode(to, &want); err != nil {
		return err
	}
	used := make([]bool, len(want))
	root.Remove(func(l *contentline.Line) bool {
		if l.Name != "ADR" {
			return false
		}
		cur := readAddress(root, l)
		for i, w := range want {
			if used[i] || w.Street != cur.Street || w.Locality != cur.Locality || w.Region != cur.Region || w.Postcode != cur.Postcode || w.Country != cur.Country {
				continue
			}
			used[i] = true
			if !sameSet(cur.Types, lower(w.Types)) {
				typeParam(root, l, lower(w.Types), false)
			}
			return false
		}
		return true
	})
	for i, w := range want {
		if used[i] {
			continue
		}
		l := contentline.NewLine("ADR", adrValue(w))
		typeParam(root, l, lower(w.Types), false)
		if w.Label != "" {
			l.SetParam("LABEL", w.Label)
		}
		root.Add(l)
	}
	dropOrphanLabels(root)
	return nil
}

func setURLs(root *contentline.Component, to json.RawMessage) error {
	var want []string
	if err := decode(to, &want); err != nil {
		return err
	}
	used := make([]bool, len(want))
	root.Remove(func(l *contentline.Line) bool {
		if l.Name != "URL" {
			return false
		}
		for i, w := range want {
			if !used[i] && strings.TrimSpace(w) == strings.TrimSpace(l.Value) {
				used[i] = true
				return false
			}
		}
		return true
	})
	for i, w := range want {
		if !used[i] && strings.TrimSpace(w) != "" {
			root.Add(contentline.NewLine("URL", strings.TrimSpace(w)))
		}
	}
	dropOrphanLabels(root)
	return nil
}

func setKnowsVia(root *contentline.Component, to json.RawMessage) error {
	var want []KnowsVia
	if err := decode(to, &want); err != nil {
		return err
	}
	byPerson := map[string]KnowsVia{}
	for _, k := range want {
		if k.Person == "" {
			return fmt.Errorf("knowsVia needs a person")
		}
		byPerson[k.Person] = k
	}
	seen := map[string]bool{}
	root.Remove(func(l *contentline.Line) bool {
		if l.Name != props.PropKnowsVia {
			return false
		}
		p, _ := l.Param(props.ParamPerson)
		k, ok := byPerson[p]
		if !ok || seen[p] {
			return true
		}
		seen[p] = true
		if l.Text() != k.How {
			l.SetText(k.How)
		}
		return false
	})
	for _, k := range want {
		if seen[k.Person] {
			continue
		}
		seen[k.Person] = true
		l := contentline.NewTextLine(props.PropKnowsVia, k.How)
		l.SetParam(props.ParamPerson, k.Person)
		root.Add(l)
	}
	return nil
}

func setMembers(root *contentline.Component, to json.RawMessage) error {
	var want []Member
	if err := decode(to, &want); err != nil {
		return err
	}
	roleOf := map[string]string{}
	wantSet := map[string]bool{}
	for _, m := range want {
		if strings.TrimSpace(m.Card) == "" {
			return fmt.Errorf("a member needs a card")
		}
		wantSet[strings.TrimSpace(m.Card)] = true
		roleOf[strings.TrimSpace(m.Card)] = strings.ToUpper(m.Role)
	}
	seen := map[string]bool{}
	root.Remove(func(l *contentline.Line) bool {
		switch l.Name {
		case "MEMBER", "X-ADDRESSBOOKSERVER-MEMBER":
			v := strings.TrimSpace(l.Value)
			if !wantSet[v] || seen[v] {
				return true
			}
			seen[v] = true
		case props.PropRole:
			m, _ := l.Param(props.ParamMember)
			return !wantSet[m]
		}
		return false
	})
	for _, m := range want {
		c := strings.TrimSpace(m.Card)
		if !seen[c] {
			seen[c] = true
			root.Add(contentline.NewLine(memberName(version(root)), c))
		}
	}
	// One role line per member whose role is not "other"; an existing line keeps its bytes while the role stays.
	haveRole := map[string]bool{}
	root.Remove(func(l *contentline.Line) bool {
		if l.Name != props.PropRole {
			return false
		}
		m, _ := l.Param(props.ParamMember)
		r := roleOf[m]
		if r == "" || r == "OTHER" || haveRole[m] {
			return true
		}
		haveRole[m] = true
		if !strings.EqualFold(strings.TrimSpace(l.Value), r) {
			l.Value = r
		}
		return false
	})
	for _, m := range want {
		c := strings.TrimSpace(m.Card)
		if r := roleOf[c]; r != "" && r != "OTHER" && !haveRole[c] {
			haveRole[c] = true
			l := contentline.NewLine(props.PropRole, r)
			l.SetParam(props.ParamMember, c)
			root.Add(l)
		}
	}
	return nil
}

// NewUUID makes a random version 4 UUID.
func NewUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// New builds a vCard 4.0 from a card: a new urn:uuid UID unless the card has one, and every modelled field.
func New(c Card, prodID string) (*contentline.Component, error) {
	root := contentline.NewComponent("VCARD")
	root.Add(contentline.NewLine("VERSION", "4.0"))
	if prodID != "" {
		root.Add(contentline.NewLine("PRODID", prodID))
	}
	uid := c.UID
	if uid == "" {
		uid = "urn:uuid:" + NewUUID()
	}
	root.Add(contentline.NewLine("UID", uid))
	if c.Kind == "group" || c.Kind == "org" {
		root.Add(contentline.NewLine("KIND", c.Kind))
	}
	for _, name := range applyOrder {
		def := fields[name]
		v := def.get(&c)
		if patch.Same(v, nil) {
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		if err := def.set(root, raw); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if root.Get("FN") == nil {
		return nil, fmt.Errorf("name: a card needs a name")
	}
	setRaw(root, "REV", Now().UTC().Format("20060102T150405Z"))
	if err := root.Check(); err != nil {
		return nil, err
	}
	return root, nil
}

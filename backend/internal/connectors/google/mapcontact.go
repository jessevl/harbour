// @file mapcontact.go
// @description Google People to vCard 4.0 and back: names, nicknames, e-mail, phones by kind, addresses, birthday, organisation, title and notes; the rest of what Google keeps goes to X-HARBOUR-GOOGLE lines and is sent back unchanged.
// Used by: people.go; golden tests in testdata.
//
// A person's card has the UID `urn:google:<resourceName>`; a card made in Harbour keeps its own UID (a UID never changes) and the
// framework keeps it when the contact comes back with this one.
package google

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"harbour/internal/contentline"
)

// personExtras are the People fields kept as X-HARBOUR-GOOGLE lines and written back as they were.
var personExtras = []string{"urls", "relations", "events", "imClients", "userDefined", "occupations", "interests", "locations", "externalIds", "sipAddresses", "fileAses", "miscKeywords"}

// mappedFields are the person fields the mapping owns: an update writes them all, empty when the card lacks them.
var mappedFields = []string{"names", "nicknames", "emailAddresses", "phoneNumbers", "addresses", "birthdays", "organizations", "biographies"}

func joinStructured(parts ...string) string {
	esc := make([]string, len(parts))
	for i, p := range parts {
		esc[i] = contentline.Escape(p)
	}
	return strings.Join(esc, ";")
}

func splitStructured(s string) []string {
	parts := contentline.SplitEscaped(s, ';')
	for i, p := range parts {
		parts[i] = contentline.Unescape(p)
	}
	return parts
}

func typed(name, value string, types ...string) *contentline.Line {
	l := contentline.NewLine(name, value)
	if len(types) > 0 && types[0] != "" {
		l.SetParam("TYPE", types...)
	}
	return l
}

func first(p obj, key string) obj {
	if l := asList(p[key]); len(l) > 0 {
		m, _ := l[0].(map[string]any)
		return m
	}
	return nil
}

// personToVCard maps a People contact.
func personToVCard(p obj) ([]byte, error) {
	rn := str(p["resourceName"])
	if rn == "" {
		return nil, fmt.Errorf("a contact without a resource name")
	}
	root := contentline.NewComponent("VCARD")
	root.Add(contentline.NewLine("VERSION", "4.0"))
	root.Add(contentline.NewLine("UID", "urn:google:"+rn))
	name := first(p, "names")
	fn := str(name["displayName"])
	if fn == "" {
		fn = strings.TrimSpace(str(name["givenName"]) + " " + str(name["familyName"]))
	}
	if fn == "" {
		fn = str(first(p, "emailAddresses")["value"])
	}
	if fn == "" {
		fn = "(no name)"
	}
	root.Add(contentline.NewTextLine("FN", fn))
	if n := joinStructured(str(name["familyName"]), str(name["givenName"]), str(name["middleName"]), str(name["honorificPrefix"]), str(name["honorificSuffix"])); strings.Trim(n, ";") != "" {
		root.Add(contentline.NewLine("N", n))
	}
	for _, n := range asList(p["nicknames"]) {
		if m, ok := n.(map[string]any); ok && str(m["value"]) != "" {
			root.Add(contentline.NewTextLine("NICKNAME", str(m["value"])))
		}
	}
	for _, e := range asList(p["emailAddresses"]) {
		if m, ok := e.(map[string]any); ok && str(m["value"]) != "" {
			root.Add(typed("EMAIL", contentline.Escape(str(m["value"])), kindOf(str(m["type"]), "home", "work")))
		}
	}
	for _, t := range asList(p["phoneNumbers"]) {
		if m, ok := t.(map[string]any); ok && str(m["value"]) != "" {
			root.Add(typed("TEL", contentline.Escape(str(m["value"])), map[string]string{"mobile": "cell", "home": "home", "work": "work"}[str(m["type"])]))
		}
	}
	for _, a := range asList(p["addresses"]) {
		m, ok := a.(map[string]any)
		if !ok {
			continue
		}
		v := joinStructured("", "", str(m["streetAddress"]), str(m["city"]), str(m["region"]), str(m["postalCode"]), str(m["country"]))
		if strings.Trim(v, ";") != "" {
			root.Add(typed("ADR", v, kindOf(str(m["type"]), "home", "work")))
		}
	}
	if d := sub(first(p, "birthdays"), "date"); d != nil && intOf(d["month"]) > 0 {
		if y := intOf(d["year"]); y > 0 {
			root.Add(contentline.NewLine("BDAY", fmt.Sprintf("%04d%02d%02d", y, intOf(d["month"]), intOf(d["day"]))))
		} else {
			root.Add(contentline.NewLine("BDAY", fmt.Sprintf("--%02d%02d", intOf(d["month"]), intOf(d["day"]))))
		}
	}
	if o := first(p, "organizations"); o != nil {
		if str(o["name"]) != "" || str(o["department"]) != "" {
			root.Add(contentline.NewLine("ORG", joinStructured(str(o["name"]), str(o["department"]))))
		}
		if t := str(o["title"]); t != "" {
			root.Add(contentline.NewTextLine("TITLE", t))
		}
	}
	if n := str(first(p, "biographies")["value"]); n != "" {
		root.Add(contentline.NewTextLine("NOTE", n))
	}
	for _, f := range personExtras {
		if v, ok := p[f]; ok && v != nil && !emptyField(f, v) {
			l := contentline.NewTextLine("X-HARBOUR-GOOGLE", jsonText(v))
			l.SetParam("X-FIELD", f)
			root.Add(l)
		}
	}
	return root.Bytes(), nil
}

// kindOf keeps home and work and drops the rest.
func kindOf(t string, keep ...string) string {
	for _, k := range keep {
		if t == k {
			return t
		}
	}
	return ""
}

// vcardToPerson maps a stored card to a People payload. Every mapped field is sent, empty when the card lacks it, so removing a
// number in Harbour removes it at Google; the fields Harbour keeps as they were are sent back unchanged.
func vcardToPerson(data []byte) (obj, error) {
	root, err := contentline.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("unreadable card: %w", err)
	}
	p := obj{}
	for _, f := range mappedFields {
		p[f] = []any{}
	}
	text := func(n string) string {
		if l := root.Get(n); l != nil {
			return l.Text()
		}
		return ""
	}
	name := obj{}
	if l := root.Get("N"); l != nil {
		f := append(splitStructured(l.Value), "", "", "", "", "")
		name = obj{"familyName": f[0], "givenName": f[1], "middleName": f[2], "honorificPrefix": f[3], "honorificSuffix": f[4]}
	} else if fn := text("FN"); fn != "" {
		name = obj{"givenName": fn}
	}
	if len(name) > 0 {
		p["names"] = []any{name}
	}
	for _, l := range root.All("NICKNAME") {
		p["nicknames"] = append(p["nicknames"].([]any), obj{"value": l.Text()})
	}
	for _, l := range root.All("EMAIL") {
		e := obj{"value": l.Text()}
		if t := firstType(l, map[string]string{"home": "home", "work": "work"}); t != "" {
			e["type"] = t
		}
		p["emailAddresses"] = append(p["emailAddresses"].([]any), e)
	}
	for _, l := range root.All("TEL") {
		ph := obj{"value": l.Text()}
		if t := firstType(l, map[string]string{"cell": "mobile", "mobile": "mobile", "home": "home", "work": "work"}); t != "" {
			ph["type"] = t
		}
		p["phoneNumbers"] = append(p["phoneNumbers"].([]any), ph)
	}
	for _, l := range root.All("ADR") {
		f := append(splitStructured(l.Value), "", "", "", "", "", "", "")
		a := obj{"streetAddress": f[2], "city": f[3], "region": f[4], "postalCode": f[5], "country": f[6]}
		if t := firstType(l, map[string]string{"home": "home", "work": "work"}); t != "" {
			a["type"] = t
		}
		p["addresses"] = append(p["addresses"].([]any), a)
	}
	if b := text("BDAY"); b != "" {
		if d := bday(b); d != nil {
			p["birthdays"] = []any{obj{"date": d}}
		}
	}
	if l := root.Get("ORG"); l != nil || root.Get("TITLE") != nil {
		o := obj{"title": text("TITLE")}
		if l != nil {
			f := append(splitStructured(l.Value), "", "")
			o["name"], o["department"] = f[0], f[1]
		}
		p["organizations"] = []any{o}
	}
	if n := text("NOTE"); n != "" {
		p["biographies"] = []any{obj{"value": n, "contentType": "TEXT_PLAIN"}}
	}
	for _, l := range root.All("X-HARBOUR-GOOGLE") {
		if f, ok := l.Param("X-FIELD"); ok && f != "" {
			var v any
			if json.Unmarshal([]byte(l.Text()), &v) == nil {
				p[f] = v
			}
		}
	}
	return p, nil
}

func firstType(l *contentline.Line, kinds map[string]string) string {
	for _, t := range l.ParamValues("TYPE") {
		if k, ok := kinds[strings.ToLower(t)]; ok {
			return k
		}
	}
	return ""
}

// bday reads a vCard BDAY (1990-05-17, 19900517 or --0517) as a People date.
func bday(s string) obj {
	s = strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(s, "--"):
		d := strings.ReplaceAll(s[2:], "-", "")
		if len(d) != 4 {
			return nil
		}
		m, _ := strconv.Atoi(d[:2])
		day, _ := strconv.Atoi(d[2:])
		return obj{"month": m, "day": day}
	}
	d := strings.ReplaceAll(s, "-", "")
	if len(d) < 8 {
		return nil
	}
	y, e1 := strconv.Atoi(d[:4])
	m, e2 := strconv.Atoi(d[4:6])
	day, e3 := strconv.Atoi(d[6:8])
	if e1 != nil || e2 != nil || e3 != nil {
		return nil
	}
	return obj{"year": y, "month": m, "day": day}
}

// @file mapcontact.go
// @description Graph contacts to vCard 4.0 and back: names, e-mail, phones by kind, addresses, birthday, organisation, title and notes; the rest of what Outlook keeps goes to X-HARBOUR-GRAPH lines and is sent back unchanged.
// Used by: pull.go, push.go; golden tests in testdata/graph.
//
// A contact has no UID at Outlook, so the card's UID is `urn:graph:<id>`; a card made in Harbour keeps its own UID (a UID
// never changes) and the framework keeps it when the contact comes back with this one.
package msgraph

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"harbour/internal/contentline"
)

// contactExtras are the Graph contact fields kept as X-HARBOUR-GRAPH lines.
var contactExtras = []string{"otherAddress", "imAddresses", "children", "spouseName", "businessHomePage", "officeLocation", "profession", "manager", "assistantName", "initials", "fileAs"}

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
	if len(types) > 0 {
		l.SetParam("TYPE", types...)
	}
	return l
}

func addressLine(kind string, a obj) *contentline.Line {
	if len(a) == 0 {
		return nil
	}
	v := joinStructured("", "", str(a["street"]), str(a["city"]), str(a["state"]), str(a["postalCode"]), str(a["countryOrRegion"]))
	if strings.Trim(v, ";") == "" {
		return nil
	}
	return typed("ADR", v, kind)
}

// contactToVCard maps a Graph contact.
func contactToVCard(c obj) ([]byte, error) {
	id := str(c["id"])
	if id == "" {
		return nil, fmt.Errorf("a contact without an id")
	}
	root := contentline.NewComponent("VCARD")
	root.Add(contentline.NewLine("VERSION", "4.0"))
	root.Add(contentline.NewLine("UID", "urn:graph:"+id))
	fn := str(c["displayName"])
	if fn == "" {
		fn = strings.TrimSpace(str(c["givenName"]) + " " + str(c["surname"]))
	}
	if fn == "" {
		if em := asList(c["emailAddresses"]); len(em) > 0 {
			if m, ok := em[0].(map[string]any); ok {
				fn = str(m["address"])
			}
		}
	}
	if fn == "" {
		fn = "(no name)"
	}
	root.Add(contentline.NewTextLine("FN", fn))
	if n := joinStructured(str(c["surname"]), str(c["givenName"]), str(c["middleName"]), str(c["title"]), str(c["generation"])); strings.Trim(n, ";") != "" {
		root.Add(contentline.NewLine("N", n))
	}
	if n := str(c["nickName"]); n != "" {
		root.Add(contentline.NewTextLine("NICKNAME", n))
	}
	for _, e := range asList(c["emailAddresses"]) {
		if m, ok := e.(map[string]any); ok && str(m["address"]) != "" {
			root.Add(contentline.NewTextLine("EMAIL", str(m["address"])))
		}
	}
	if p := str(c["mobilePhone"]); p != "" {
		root.Add(typed("TEL", p, "cell"))
	}
	for _, p := range asList(c["homePhones"]) {
		root.Add(typed("TEL", str(p), "home"))
	}
	for _, p := range asList(c["businessPhones"]) {
		root.Add(typed("TEL", str(p), "work"))
	}
	if l := addressLine("home", sub(c, "homeAddress")); l != nil {
		root.Add(l)
	}
	if l := addressLine("work", sub(c, "businessAddress")); l != nil {
		root.Add(l)
	}
	if b := str(c["birthday"]); len(b) >= 10 {
		if d, err := time.Parse("2006-01-02", b[:10]); err == nil {
			if d.Year() < 1700 { // Outlook writes a placeholder year when the year is unknown
				root.Add(contentline.NewLine("BDAY", "--"+d.Format("0102")))
			} else {
				root.Add(contentline.NewLine("BDAY", d.Format("20060102")))
			}
		}
	}
	if org := str(c["companyName"]); org != "" || str(c["department"]) != "" {
		root.Add(contentline.NewLine("ORG", joinStructured(org, str(c["department"]))))
	}
	if t := str(c["jobTitle"]); t != "" {
		root.Add(contentline.NewTextLine("TITLE", t))
	}
	if n := str(c["personalNotes"]); n != "" {
		root.Add(contentline.NewTextLine("NOTE", n))
	}
	if cats := asList(c["categories"]); len(cats) > 0 {
		parts := make([]string, 0, len(cats))
		for _, x := range cats {
			parts = append(parts, contentline.Escape(str(x)))
		}
		root.Add(contentline.NewLine("CATEGORIES", strings.Join(parts, ",")))
	}
	for _, f := range contactExtras {
		if v, ok := c[f]; ok && v != nil && !isEmptyJSON(v) {
			l := contentline.NewTextLine("X-HARBOUR-GRAPH", jsonText(v))
			l.SetParam("X-FIELD", f)
			root.Add(l)
		}
	}
	return root.Bytes(), nil
}

func isEmptyJSON(v any) bool {
	switch x := v.(type) {
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// vcardToGraph maps a stored card to a Graph contact payload. Every mapped field is sent, empty when the card lacks it, so
// removing a number in Harbour removes it at Outlook.
func vcardToGraph(data []byte) (obj, error) {
	root, err := contentline.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("unreadable card: %w", err)
	}
	p := obj{"givenName": "", "surname": "", "middleName": "", "title": "", "generation": "", "nickName": "", "companyName": "", "department": "", "jobTitle": "", "personalNotes": ""}
	text := func(n string) string {
		if l := root.Get(n); l != nil {
			return l.Text()
		}
		return ""
	}
	p["displayName"] = text("FN")
	if l := root.Get("N"); l != nil {
		f := append(splitStructured(l.Value), "", "", "", "", "")
		p["surname"], p["givenName"], p["middleName"], p["title"], p["generation"] = f[0], f[1], f[2], f[3], f[4]
	}
	p["nickName"] = text("NICKNAME")
	emails := []any{}
	for _, l := range root.All("EMAIL") {
		emails = append(emails, obj{"name": text("FN"), "address": l.Text()})
	}
	p["emailAddresses"] = emails
	mobile, home, work := "", []any{}, []any{}
	for _, l := range root.All("TEL") {
		kind := "home"
		for _, t := range l.ParamValues("TYPE") {
			switch strings.ToLower(t) {
			case "cell", "mobile":
				kind = "cell"
			case "work":
				if kind != "cell" {
					kind = "work"
				}
			}
		}
		switch {
		case kind == "cell" && mobile == "":
			mobile = l.Text()
		case kind == "work":
			work = append(work, l.Text())
		default:
			home = append(home, l.Text())
		}
	}
	p["mobilePhone"], p["homePhones"], p["businessPhones"] = mobile, home, work
	p["homeAddress"], p["businessAddress"] = obj{}, obj{}
	for _, l := range root.All("ADR") {
		f := append(splitStructured(l.Value), "", "", "", "", "", "", "")
		a := obj{"street": f[2], "city": f[3], "state": f[4], "postalCode": f[5], "countryOrRegion": f[6]}
		key := "homeAddress"
		for _, t := range l.ParamValues("TYPE") {
			if strings.EqualFold(t, "work") {
				key = "businessAddress"
			}
		}
		p[key] = a
	}
	p["birthday"] = nil
	if b := strings.TrimSpace(text("BDAY")); len(b) == 8 {
		if d, err := time.Parse("20060102", b); err == nil {
			p["birthday"] = d.Format("2006-01-02") + "T00:00:00Z"
		}
	} else if strings.HasPrefix(b, "--") && len(b) == 6 {
		p["birthday"] = "1604-" + b[2:4] + "-" + b[4:6] + "T00:00:00Z"
	}
	if l := root.Get("ORG"); l != nil {
		f := append(splitStructured(l.Value), "", "")
		p["companyName"], p["department"] = f[0], f[1]
	}
	p["jobTitle"], p["personalNotes"] = text("TITLE"), text("NOTE")
	cats := []any{}
	for _, l := range root.All("CATEGORIES") {
		for _, c := range l.TextList() {
			cats = append(cats, c)
		}
	}
	p["categories"] = cats
	for name, raw := range graphFieldsOf(root) {
		var v any
		if json.Unmarshal(raw, &v) == nil {
			p[name] = v
		}
	}
	return p, nil
}

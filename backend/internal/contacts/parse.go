// @file parse.go
// @description Paste to parse: reads a pasted signature, vCard or message, or a typed name, into a card or a home with its members, a knows-us-via suggestion and the spans to highlight.
// Used by: routes.go (POST /api/contacts/parse). Pure: the service adds the matches.
//
// What it finds: e-mail addresses; phone numbers (Dutch and international forms, normalised as for duplicates); Dutch and
// English postal addresses; the name (the first run of two to four capitalised words); relations ("Yara's mum", "moeder
// van Yara"), which make the result a home with the named child; and household children or school groups named in the
// text. Spans use UTF-16 offsets, end exclusive, as in shared/when-vectors.json. The rules move into the shared
// extraction vectors when mail extraction arrives.
package contacts

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
)

// ParsePerson is a household person the text can name.
type ParsePerson struct{ ID, Name, Role, Group string }

// ParseContext is what a parse needs besides the text.
type ParseContext struct {
	Region string
	People []ParsePerson
}

// Span is a highlight: field is name, phone, email, address, relation or knows.
type Span struct {
	Field string `json:"field"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

// ParsedMember is a member of a parsed home.
type ParsedMember struct {
	Card vcard.Card `json:"card"`
	Role string     `json:"role"`
}

// ParseResult is the answer of POST /api/contacts/parse. Kind is card, home, import or empty.
type ParseResult struct {
	Kind     string           `json:"kind"`
	Card     *vcard.Card      `json:"card,omitempty"`
	Home     *vcard.Card      `json:"home,omitempty"`
	Members  []ParsedMember   `json:"members,omitempty"`
	Count    int              `json:"count,omitempty"` // cards in a pasted file (kind import)
	KnowsVia []vcard.KnowsVia `json:"knowsVia"`
	Spans    []Span           `json:"spans"`
	Matches  []string         `json:"matches"`
}

var (
	reEmail   = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)+`)
	rePhone   = regexp.MustCompile(`(?:\+|00)?\d[\d \t\-()]{6,}\d`)
	rePostNL  = regexp.MustCompile(`\b\d{4}[ \t]?[A-Z]{2}\b`)
	reStreetN = regexp.MustCompile(`\b(\p{Lu}[\p{L}'’.\-]+(?:[ \t]\p{Lu}[\p{L}'’.\-]+)?)[ \t](\d{1,4}[ \t]?[a-zA-Z]?)\b(?:,?[ \t]*(\d{4}[ \t]?[A-Z]{2})\b)?(?:,?[ \t]*(\p{Lu}[\p{L}\-]+(?:[ \t]\p{Lu}[\p{L}\-]+)?))?`)
	reStreetE = regexp.MustCompile(`\b(\d{1,4})[ \t](\p{Lu}[\p{L}']+(?:[ \t]\p{Lu}[\p{L}']+)*[ \t](?:Street|Road|Lane|Avenue|Drive|Close|Way|Square|Place))\b(?:,[ \t]*(\p{Lu}[\p{L}\-]+(?:[ \t]\p{Lu}[\p{L}\-]+)?))?`)
	reRelEN   = regexp.MustCompile(`(\p{Lu}[\p{L}\-]+)[’']s[ \t]+(mum|mom|mother|dad|father|parent)\b`)
	reRelNL   = regexp.MustCompile(`(?i)\b(moeder|vader|mama|papa|ouder)[ \t]+van[ \t]+(\p{Lu}[\p{L}\-]+)`)
	reWord    = regexp.MustCompile(`[\p{L}][\p{L}'’\-]*`)
	particles = map[string]bool{"de": true, "van": true, "der": true, "den": true, "ten": true, "ter": true, "el": true, "al": true, "von": true, "het": true}
	stopNames = map[string]bool{"Mum": true, "Mom": true, "Dad": true, "Kind": true, "Regards": true, "Thanks": true, "Groet": true, "Hi": true, "Hallo": true}
)

type span struct {
	field      string
	start, end int // byte offsets
}

func overlaps(spans []span, a, b int) bool {
	for _, s := range spans {
		if a < s.end && b > s.start {
			return true
		}
	}
	return false
}

// Parse reads a pasted text.
func Parse(text string, c ParseContext) ParseResult {
	res := ParseResult{Kind: "", KnowsVia: []vcard.KnowsVia{}, Spans: []Span{}, Matches: []string{}}
	if strings.TrimSpace(text) == "" {
		return res
	}
	if strings.Contains(strings.ToUpper(text), "BEGIN:VCARD") {
		return parseVCards(text, res)
	}
	region := c.Region
	if region == "" {
		region = "NL"
	}
	var spans []span

	var emails []vcard.Typed
	for _, m := range reEmail.FindAllStringIndex(text, -1) {
		emails = append(emails, vcard.Typed{Value: strings.ToLower(text[m[0]:m[1]])})
		spans = append(spans, span{"email", m[0], m[1]})
	}
	var phones []vcard.Typed
	for _, m := range rePhone.FindAllStringIndex(text, -1) {
		raw := strings.TrimSpace(text[m[0]:m[1]])
		if overlaps(spans, m[0], m[1]) {
			continue
		}
		n, ok := vcard.NormalizePhone(raw, region)
		if !ok {
			continue
		}
		t := vcard.Typed{Value: n}
		if strings.HasPrefix(strings.TrimPrefix(raw, "+31"), "6") || strings.HasPrefix(raw, "06") || strings.HasPrefix(raw, "+316") {
			t.Types = []string{"cell"}
		}
		phones = append(phones, t)
		spans = append(spans, span{"phone", m[0], m[1]})
	}
	var addrs []vcard.Address
	if m := reStreetE.FindStringSubmatchIndex(text); m != nil && !overlaps(spans, m[0], m[1]) {
		a := vcard.Address{Street: text[m[2]:m[3]] + " " + text[m[4]:m[5]]}
		a.Street = text[m[2]:m[3]] + " " + text[m[4]:m[5]]
		if m[6] >= 0 {
			a.Locality = text[m[6]:m[7]]
		}
		addrs = append(addrs, a)
		spans = append(spans, span{"address", m[0], m[1]})
	} else if m := reStreetN.FindStringSubmatchIndex(text); m != nil && !overlaps(spans, m[0], m[1]) && looksLikeStreet(text[m[2]:m[3]]) {
		a := vcard.Address{Street: strings.TrimSpace(text[m[2]:m[3]]) + " " + strings.TrimSpace(text[m[4]:m[5]])}
		end := m[1]
		if m[6] >= 0 {
			a.Postcode = text[m[6]:m[7]]
		}
		if m[8] >= 0 {
			a.Locality = text[m[8]:m[9]]
		}
		addrs = append(addrs, a)
		spans = append(spans, span{"address", m[0], end})
	}
	if len(addrs) == 0 {
		if m := rePostNL.FindStringIndex(text); m != nil && !overlaps(spans, m[0], m[1]) {
			addrs = append(addrs, vcard.Address{Postcode: text[m[0]:m[1]]})
			spans = append(spans, span{"address", m[0], m[1]})
		}
	}

	// Relations make the result a home.
	childName, relStart, relEnd := "", -1, -1
	if m := reRelEN.FindStringSubmatchIndex(text); m != nil {
		childName, relStart, relEnd = text[m[2]:m[3]], m[0], m[1]
	} else if m := reRelNL.FindStringSubmatchIndex(text); m != nil {
		childName, relStart, relEnd = text[m[4]:m[5]], m[0], m[1]
	}
	if relStart >= 0 {
		spans = append(spans, span{"relation", relStart, relEnd})
	}

	// The name: the first run of two to four capitalised words, outside the other spans.
	name, nStart, nEnd := findName(text, spans)
	if name != "" {
		spans = append(spans, span{"name", nStart, nEnd})
	}

	// Who knows us: household children named in the text, else the children of a named school group.
	lower := strings.ToLower(text)
	for _, p := range c.People {
		if p.Role != "kid" || p.Name == "" {
			continue
		}
		first := strings.Fields(p.Name)[0]
		if i := indexWord(lower, strings.ToLower(first)); i >= 0 && !overlaps(spans, i, i+len(first)) {
			res.KnowsVia = append(res.KnowsVia, vcard.KnowsVia{Person: p.ID})
			spans = append(spans, span{"knows", i, i + len(first)})
		}
	}
	if len(res.KnowsVia) == 0 {
		for _, p := range c.People {
			if p.Role == "kid" && p.Group != "" {
				if i := indexWord(lower, strings.ToLower(p.Group)); i >= 0 && !overlaps(spans, i, i+len(p.Group)) {
					res.KnowsVia = append(res.KnowsVia, vcard.KnowsVia{Person: p.ID, How: "same " + p.Group})
					spans = append(spans, span{"knows", i, i + len(p.Group)})
				}
			}
		}
	}

	person := vcard.Card{Kind: "individual", Phones: phones, Emails: emails}
	if name != "" {
		person.Name = splitName(name)
	}
	switch {
	case childName != "" && name != "":
		family := person.Name.Family
		home := vcard.Card{Kind: "group", Name: vcard.Name{Full: "The " + family + " home"}, Addresses: addrs}
		if family == "" {
			home.Name.Full = "The " + person.Name.Given + " home"
		}
		child := vcard.Card{Kind: "individual", Name: vcard.Name{Full: strings.TrimSpace(childName + " " + family), Given: childName, Family: family}}
		res.Kind, res.Home = "home", &home
		res.Members = []ParsedMember{{Card: person, Role: "parent"}, {Card: child, Role: "child"}}
	case name != "" || len(phones) > 0 || len(emails) > 0:
		person.Addresses = addrs
		res.Kind, res.Card = "card", &person
	default:
		res.Kind = ""
	}
	res.Spans = toSpans(text, spans)
	return res
}

func looksLikeStreet(s string) bool {
	l := strings.ToLower(s)
	for _, suf := range []string{"straat", "laan", "weg", "plein", "singel", "gracht", "kade", "dijk", "pad", "hof", "steeg", "park", "dreef", "plantsoen", "markt", "street", "road", "lane", "avenue"} {
		if strings.HasSuffix(l, suf) || strings.Contains(l, " "+suf) {
			return true
		}
	}
	return false
}

func indexWord(lower, word string) int {
	from := 0
	for {
		i := strings.Index(lower[from:], word)
		if i < 0 {
			return -1
		}
		i += from
		before, after := rune(' '), rune(' ')
		if i > 0 {
			before, _ = utf8.DecodeLastRuneInString(lower[:i])
		}
		if i+len(word) < len(lower) {
			after, _ = utf8.DecodeRuneInString(lower[i+len(word):])
		}
		if !unicode.IsLetter(before) && !unicode.IsLetter(after) {
			return i
		}
		from = i + len(word)
	}
}

// findName returns the first run of two to four capitalised words (particles allowed between) outside the spans.
func findName(text string, spans []span) (string, int, int) {
	words := reWord.FindAllStringIndex(text, -1)
	for i := 0; i < len(words); i++ {
		w := text[words[i][0]:words[i][1]]
		if !isCap(w) || stopNames[w] || overlaps(spans, words[i][0], words[i][1]) {
			continue
		}
		j, caps := i, 0
		for j < len(words) && j-i < 6 {
			x := text[words[j][0]:words[j][1]]
			if overlaps(spans, words[j][0], words[j][1]) {
				break
			}
			if isCap(x) && !stopNames[x] {
				caps++
			} else if !particles[strings.ToLower(x)] {
				break
			}
			// Only whitespace may separate the words of a name.
			if j+1 < len(words) && strings.Trim(text[words[j][1]:words[j+1][0]], " 	") != "" {
				j++
				break
			}
			j++
		}
		end := j
		for end > i && !isCap(text[words[end-1][0]:words[end-1][1]]) {
			end--
		}
		if caps >= 2 && end-i >= 2 {
			if caps > 4 {
				continue
			}
			// a possessive ("Yara's") ends the name before it
			last := text[words[end-1][0]:words[end-1][1]]
			if strings.HasSuffix(last, "’s") || strings.HasSuffix(last, "'s") {
				continue
			}
			return text[words[i][0]:words[end-1][1]], words[i][0], words[end-1][1]
		}
	}
	return "", 0, 0
}

func isCap(w string) bool {
	r, _ := utf8.DecodeRuneInString(w)
	return unicode.IsUpper(r)
}

// splitName turns "Fatima Benali" into given and family: the first word is the given name, the rest the family name.
func splitName(full string) vcard.Name {
	parts := strings.Fields(full)
	n := vcard.Name{Full: full}
	if len(parts) >= 2 {
		n.Given, n.Family = parts[0], strings.Join(parts[1:], " ")
	} else if len(parts) == 1 {
		n.Given = parts[0]
	}
	return n
}

// toSpans converts byte offsets to UTF-16 offsets, in text order.
func toSpans(text string, in []span) []Span {
	sort.Slice(in, func(i, j int) bool { return in[i].start < in[j].start })
	out := make([]Span, 0, len(in))
	for _, s := range in {
		out = append(out, Span{Field: s.field, Start: utf16Len(text[:s.start]), End: utf16Len(text[:s.end]), Text: text[s.start:s.end]})
	}
	return out
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// parseVCards reads pasted vCards: one fills the card (or home), several go to the import flow.
func parseVCards(text string, res ParseResult) ParseResult {
	cards := splitVCards(text)
	res.Count = len(cards)
	if len(cards) > 1 {
		res.Kind = "import"
		return res
	}
	if len(cards) == 0 {
		return res
	}
	root, err := contentline.Parse(contentline.Normalize([]byte(cards[0])))
	if err != nil {
		return res
	}
	card, err := vcard.Read(root)
	if err != nil {
		return res
	}
	if card.Kind == "group" {
		res.Kind, res.Home = "home", &card
	} else {
		res.Kind, res.Card = "card", &card
	}
	return res
}

var reBegin = regexp.MustCompile(`(?is)BEGIN:VCARD.*?END:VCARD`)

func splitVCards(text string) []string { return reBegin.FindAllString(text, -1) }

// resultKeys are the e-mail addresses and normalised numbers of a result, to find the cards that already have them.
func resultKeys(r ParseResult, region string) []string {
	var cards []vcard.Card
	if r.Card != nil {
		cards = append(cards, *r.Card)
	}
	for _, m := range r.Members {
		cards = append(cards, m.Card)
	}
	var keys []string
	for _, c := range cards {
		for _, e := range c.Emails {
			keys = append(keys, strings.ToLower(strings.TrimSpace(e.Value)))
		}
		for _, p := range c.Phones {
			if n, ok := vcard.NormalizePhone(p.Value, region); ok {
				keys = append(keys, n)
			}
		}
	}
	return keys
}

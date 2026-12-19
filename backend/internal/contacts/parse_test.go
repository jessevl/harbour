// @file parse_test.go
// @description Table tests of paste to parse: the seed's example and its Dutch twin, an English signature, relations, knows-us-via, vCards, and the UTF-16 spans.
package contacts_test

import (
	"strings"
	"testing"

	"harbour/internal/contacts"
)

var people = []contacts.ParsePerson{
	{ID: "nina", Name: "Nina", Role: "kid", Group: "group 5"},
	{ID: "tim", Name: "Tim", Role: "kid", Group: "group 3"},
	{ID: "mila", Name: "Mila", Role: "adult"},
}

func TestParseH20(t *testing.T) {
	cases := map[string]string{
		"english": "Fatima Benali (Yara’s mum, Egeltjes) · 06 12345678 · fatima@example.org · Kerkstraat 12, Breda",
		"dutch":   "Fatima Benali (moeder van Yara, Egeltjes) · 06 12345678 · fatima@example.org · Kerkstraat 12, Breda",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			r := contacts.Parse(text, contacts.ParseContext{Region: "NL", People: people})
			if r.Kind != "home" || r.Home == nil || r.Home.Name.Full != "The Benali home" {
				t.Fatalf("result = %+v", r)
			}
			if len(r.Members) != 2 {
				t.Fatalf("%d members", len(r.Members))
			}
			f, y := r.Members[0], r.Members[1]
			if f.Role != "parent" || f.Card.Name.Full != "Fatima Benali" || f.Card.Phones[0].Value != "+31612345678" || f.Card.Emails[0].Value != "fatima@example.org" {
				t.Errorf("parent = %+v", f)
			}
			if y.Role != "child" || y.Card.Name.Full != "Yara Benali" || y.Card.Name.Given != "Yara" {
				t.Errorf("child = %+v", y)
			}
			if len(r.Home.Addresses) != 1 || r.Home.Addresses[0].Street != "Kerkstraat 12" || r.Home.Addresses[0].Locality != "Breda" {
				t.Errorf("address = %+v", r.Home.Addresses)
			}
			got := map[string]string{}
			for _, s := range r.Spans {
				got[s.Field] = s.Text
				if text[s.Start:s.End] != s.Text { // the text is BMP only, so UTF-16 offsets are rune offsets
					if string([]rune(text)[s.Start:s.End]) != s.Text {
						t.Errorf("span %+v does not match the text", s)
					}
				}
			}
			for field, want := range map[string]string{"name": "Fatima Benali", "email": "fatima@example.org", "phone": "06 12345678"} {
				if got[field] != want {
					t.Errorf("span %s = %q, want %q", field, got[field], want)
				}
			}
			if !strings.Contains(got["relation"], "Yara") || !strings.Contains(got["address"], "Kerkstraat 12") {
				t.Errorf("spans = %v", got)
			}
		})
	}
}

func TestParseOtherInputs(t *testing.T) {
	r := contacts.Parse("Mark Jansen\nSwimming coach\nm.jansen@club.example\n+44 20 7946 0958\n12 High Street, Leeds", contacts.ParseContext{Region: "NL", People: people})
	if r.Kind != "card" || r.Card.Name.Full != "Mark Jansen" || r.Card.Emails[0].Value != "m.jansen@club.example" || r.Card.Phones[0].Value != "+442079460958" {
		t.Errorf("signature = %+v", r)
	}
	if len(r.Card.Addresses) != 1 || r.Card.Addresses[0].Street != "12 High Street" || r.Card.Addresses[0].Locality != "Leeds" {
		t.Errorf("address = %+v", r.Card.Addresses)
	}
	// A typed name is a card.
	if r := contacts.Parse("Eva Smit", contacts.ParseContext{}); r.Kind != "card" || r.Card.Name.Family != "Smit" {
		t.Errorf("typed name = %+v", r)
	}
	// A child of the household named in the text is a knows-us-via suggestion; so is a school group.
	r = contacts.Parse("Linde de Vries, same class as Nina, 06 12345611", contacts.ParseContext{People: people})
	if len(r.KnowsVia) != 1 || r.KnowsVia[0].Person != "nina" {
		t.Errorf("knowsVia = %+v", r.KnowsVia)
	}
	r = contacts.Parse("Jan Peters from group 3 on the football team", contacts.ParseContext{People: people})
	if len(r.KnowsVia) != 1 || r.KnowsVia[0].Person != "tim" {
		t.Errorf("school group = %+v", r.KnowsVia)
	}
	// UTF-16 spans: an emoji counts as two units.
	r = contacts.Parse("😀 Fatima Benali fatima@example.org", contacts.ParseContext{})
	for _, s := range r.Spans {
		if s.Field == "name" && s.Start != 3 {
			t.Errorf("name starts at %d, want 3", s.Start)
		}
	}
	// vCards: one fills the card, several are an import.
	one := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Tara Jansen\r\nN:Jansen;Tara;;;\r\nTEL:0612345642\r\nEND:VCARD\r\n"
	if r := contacts.Parse(one, contacts.ParseContext{}); r.Kind != "card" || r.Card.Name.Full != "Tara Jansen" {
		t.Errorf("vcard = %+v", r)
	}
	if r := contacts.Parse(one+one, contacts.ParseContext{}); r.Kind != "import" || r.Count != 2 {
		t.Errorf("two vcards = %+v", r)
	}
	if r := contacts.Parse("   ", contacts.ParseContext{}); r.Kind != "" || len(r.Spans) != 0 {
		t.Errorf("blank = %+v", r)
	}
}

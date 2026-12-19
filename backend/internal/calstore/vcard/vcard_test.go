// @file vcard_test.go
// @description Unit tests for the card model: phone normalisation, birthdays, editing lists with Apple labels, homes and roles, validation and keys.
package vcard

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"harbour/internal/contentline"
)

func parse(t *testing.T, s string) *contentline.Component {
	t.Helper()
	c, err := contentline.Parse([]byte(strings.ReplaceAll(s, "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

func TestNormalizePhone(t *testing.T) {
	for _, c := range []struct{ in, region, want string }{
		{"06 12345678", "NL", "+31612345678"},
		{"+31 (0)6-1234 5678", "NL", "+31612345678"},
		{"0031 6 12345678", "NL", "+31612345678"},
		{"tel:+31612345678;ext=12", "NL", "+31612345678"},
		{"070 123 45 67 x22", "NL", "+31701234567"},
		{"(555) 123-4567", "US", "+15551234567"},
		{"0471 123456", "BE", "+32471123456"},
		{"612 345 678", "ES", "+34612345678"},
		{"020 7946 0958", "GB", "+442079460958"},
		{"612345678", "ZZ", "612345678"},
	} {
		if got, ok := NormalizePhone(c.in, c.region); !ok || got != c.want {
			t.Errorf("%q (%s) = %q %v, want %q", c.in, c.region, got, ok, c.want)
		}
	}
	for _, short := range []string{"112", "1234567", "", "abc"} {
		if _, ok := NormalizePhone(short, "NL"); ok {
			t.Errorf("%q must not be a key", short)
		}
	}
}

func TestBirthdayForms(t *testing.T) {
	for in, want := range map[string]string{
		"BDAY:1980-03-05":                        "1980-03-05",
		"BDAY:19800305":                          "1980-03-05",
		"BDAY:--0305":                            "--03-05",
		"BDAY:--03-05":                           "--03-05",
		"BDAY;X-APPLE-OMIT-YEAR=1604:1604-03-05": "--03-05",
		"BDAY:1980-03-05T00:00:00Z":              "1980-03-05",
		"BDAY;VALUE=text:third of March":         "",
	} {
		c := parse(t, "BEGIN:VCARD\nVERSION:3.0\nUID:u\nFN:A\n"+in+"\nEND:VCARD\n")
		card, _ := Read(c)
		if card.Birthday != want {
			t.Errorf("%s = %q, want %q", in, card.Birthday, want)
		}
	}
}

func TestEditingListsKeepsLabelsOfLinesThatStay(t *testing.T) {
	now := Now
	Now = func() time.Time { return time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC) }
	defer func() { Now = now }()
	root := parse(t, `BEGIN:VCARD
VERSION:3.0
UID:u
FN:A B
N:B;A;;;
item1.TEL;type=CELL;type=pref:06 11111111
item1.X-ABLabel:mobile
item2.TEL:06 22222222
item2.X-ABLabel:school
REV:2026-10-01T10:00:00Z
END:VCARD
`)
	before := string(root.Bytes())
	card, _ := Read(root)
	if len(card.Phones) != 2 || !card.Phones[0].Pref || card.Phones[0].Types[0] != "cell" {
		t.Fatalf("phones = %+v", card.Phones)
	}
	// Drop the school number: its label goes with it; the other number's lines stay byte for byte.
	conflicts, err := Apply(root, map[string]Change{"phones": {From: raw(card.Phones), To: raw([]Typed{card.Phones[0]})}})
	if err != nil || len(conflicts) != 0 {
		t.Fatal(conflicts, err)
	}
	out := string(root.Bytes())
	if strings.Contains(out, "school") || strings.Contains(out, "22222222") {
		t.Errorf("label or number left:\n%s", out)
	}
	if !strings.Contains(out, "item1.TEL;type=CELL;type=pref:06 11111111\r\nitem1.X-ABLabel:mobile\r\n") {
		t.Errorf("a line that stays was rewritten:\n%s", out)
	}
	if !strings.Contains(out, "REV:2026-11-14T09:00:00Z") || before == out {
		t.Errorf("REV not set in the card's style:\n%s", out)
	}
	// A new number goes after the last TEL, in the card's version.
	_, err = Apply(root, map[string]Change{"phones": {To: raw([]Typed{card.Phones[0], {Value: "06 33333333", Types: []string{"work"}, Pref: true}})}})
	if err != nil || !strings.Contains(string(root.Bytes()), "TEL;TYPE=work,pref:06 33333333") {
		t.Errorf("new phone: %v\n%s", err, root.Bytes())
	}
}

func TestBirthdayWritingFollowsTheVersion(t *testing.T) {
	v3 := parse(t, "BEGIN:VCARD\nVERSION:3.0\nUID:u\nFN:A\nEND:VCARD\n")
	v4 := parse(t, "BEGIN:VCARD\nVERSION:4.0\nUID:u\nFN:A\nEND:VCARD\n")
	for _, root := range []*contentline.Component{v3, v4} {
		if _, err := Apply(root, map[string]Change{"birthday": {To: raw("--12-02")}}); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(string(v3.Bytes()), "BDAY;X-APPLE-OMIT-YEAR=1604:1604-12-02") {
		t.Errorf("3.0:\n%s", v3.Bytes())
	}
	if !strings.Contains(string(v4.Bytes()), "BDAY:--1202") {
		t.Errorf("4.0:\n%s", v4.Bytes())
	}
	c3, _ := Read(v3)
	c4, _ := Read(v4)
	if c3.Birthday != "--12-02" || c4.Birthday != "--12-02" {
		t.Errorf("read back: %q %q", c3.Birthday, c4.Birthday)
	}
}

func TestHomesMembersAndRoles(t *testing.T) {
	home := Card{
		Kind: "group", Name: Name{Full: "Benali home"},
		Addresses: []Address{{Street: "Lindelaan 12", Locality: "Parkland", Postcode: "4871 AB", Country: "Netherlands", Types: []string{"home"}}},
		Members:   []Member{{Card: "urn:uuid:a", Role: "parent"}, {Card: "urn:uuid:b", Role: "child"}, {Card: "urn:uuid:c", Role: "other"}},
	}
	root, err := New(home, "-//Harbour//EN")
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(root); err != nil {
		t.Fatal(err)
	}
	out := string(root.Bytes())
	for _, want := range []string{"VERSION:4.0", "KIND:group", "MEMBER:urn:uuid:a", `X-HARBOUR-ROLE;X-MEMBER="urn:uuid:a":PARENT`, `X-HARBOUR-ROLE;X-MEMBER="urn:uuid:b":CHILD`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, `"urn:uuid:c":`) {
		t.Error("a member without a role gets no role line")
	}
	got, _ := Read(root)
	if !reflect.DeepEqual(got.Members, home.Members) || got.Kind != "group" {
		t.Errorf("members = %+v", got.Members)
	}
	// A member leaves: its role goes with it; a role changes in place.
	_, err = Apply(root, map[string]Change{"members": {To: raw([]Member{{Card: "urn:uuid:a", Role: "sitter"}, {Card: "urn:uuid:c", Role: "child"}})}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ = Read(root)
	want := []Member{{Card: "urn:uuid:a", Role: "sitter"}, {Card: "urn:uuid:c", Role: "child"}}
	if !reflect.DeepEqual(got.Members, want) {
		t.Errorf("members after = %+v\n%s", got.Members, root.Bytes())
	}
	// A phone that drops one member keeps the other roles only while their member is listed.
	prev := root.Clone()
	next := parse(t, "BEGIN:VCARD\nVERSION:4.0\nUID:x\nFN:Benali home\nKIND:group\nMEMBER:urn:uuid:a\nEND:VCARD\n")
	if !CarryOver(prev, next) {
		t.Fatal("nothing carried")
	}
	if s := string(next.Bytes()); !strings.Contains(s, `"urn:uuid:a":SITTER`) || strings.Contains(s, `"urn:uuid:c"`) {
		t.Errorf("carry-over of roles:\n%s", s)
	}
}

func TestValidate(t *testing.T) {
	for name, s := range map[string]string{
		"v2.1":    "BEGIN:VCARD\nVERSION:2.1\nUID:u\nFN:A\nEND:VCARD\n",
		"no uid":  "BEGIN:VCARD\nVERSION:3.0\nFN:A\nEND:VCARD\n",
		"no name": "BEGIN:VCARD\nVERSION:3.0\nUID:u\nEND:VCARD\n",
		"ical":    "BEGIN:VCALENDAR\nEND:VCALENDAR\n",
	} {
		if err := Validate(parse(t, s)); err == nil {
			t.Errorf("%s accepted", name)
		} else if _, ok := err.(*InvalidError); !ok {
			t.Errorf("%s: %T", name, err)
		}
	}
}

func TestIndexKeysAndSortName(t *testing.T) {
	root := parse(t, "BEGIN:VCARD\nVERSION:3.0\nUID:u\nFN:Wil de Vries\nN:de Vries;Wil;;;\nEMAIL:Wil@X.ORG\nEMAIL:wil@x.org\nTEL:06 1234 5678\nTEL:112\nEND:VCARD\n")
	ix, _ := ReadIndex(root, "NL")
	if ix.SortName != "de vries wil" || len(ix.Keys) != 2 || ix.Keys[0].Value != "wil@x.org" || ix.Keys[1].Value != "+31612345678" {
		t.Errorf("index = %+v", ix)
	}
}

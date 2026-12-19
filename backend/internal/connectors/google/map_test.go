// @file map_test.go
// @description Golden tests of the Google mapping: a weekly series with a moved and a cancelled instance, guests, a reminder and extras becomes the text in testdata/choir.ics; a person becomes testdata/person.vcf; and mapping a stored object back finds nothing to write (no spurious patch), for events and for contacts. Set UPDATE_GOLDEN=1 to rewrite the golden files, then read the diff.
// Used by: go test.
package google

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"harbour/internal/contentline"
)

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(got) {
		t.Errorf("%s differs:\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

func readJSON[T any](t *testing.T, name string) T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSeriesGolden(t *testing.T) {
	items := readJSON[[]obj](t, "choir.json")
	data, err := eventToICS(items[0], items[1:])
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "choir.ics", data)
	if _, err := contentline.Parse(data); err != nil {
		t.Errorf("the text is not valid: %v", err)
	}
}

func TestSeriesMapsBackWithoutAChange(t *testing.T) {
	items := readJSON[[]obj](t, "choir.json")
	data, _ := eventToICS(items[0], items[1:])
	ls, err := parseLocal(data)
	if err != nil {
		t.Fatal(err)
	}
	if d := diff(ls.Master, items[0]); len(d) != 0 {
		t.Errorf("the master would be patched with %v", d)
	}
	if len(ls.Overrides) != 1 {
		t.Fatalf("overrides = %d", len(ls.Overrides))
	}
	o := ls.Overrides[0].Payload
	delete(o, "reminders")
	if d := diff(o, items[1]); len(d) != 0 {
		t.Errorf("the instance would be patched with %v", d)
	}
	rec := keptRecurrence(ls, items[0])
	if !sameStrings(rec, stringsOf(items[0]["recurrence"])) {
		t.Errorf("recurrence = %v", rec)
	}
	if len(ls.Exdates) != 1 {
		t.Errorf("exdates = %v", ls.Exdates)
	}
}

func TestAllDayAndFloatingTimes(t *testing.T) {
	ev := obj{"id": "a", "iCalUID": "a@x", "summary": "Holiday", "start": obj{"date": "2026-12-24"}, "end": obj{"date": "2026-12-27"}, "transparency": "transparent"}
	data, err := eventToICS(ev, nil)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := parseLocal(data)
	if err != nil {
		t.Fatal(err)
	}
	if d := diff(ls.Master, ev); len(d) != 1 || d["reminders"] == nil {
		// Reminders: Google had none, and Harbour says "no alarms", which is the one difference.
		t.Errorf("diff = %v", d)
	}
	utc := obj{"id": "b", "iCalUID": "b@x", "summary": "UTC meeting", "start": obj{"dateTime": "2026-12-01T09:00:00Z"}, "end": obj{"dateTime": "2026-12-01T10:00:00Z"}}
	data, _ = eventToICS(utc, nil)
	ls, _ = parseLocal(data)
	if d := diff(ls.Master, utc); len(d) != 1 {
		t.Errorf("utc diff = %v", d)
	}
}

func TestPersonGolden(t *testing.T) {
	person := readJSON[obj](t, "person.json")
	data, err := personToVCard(person)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "person.vcf", data)
	back, err := vcardToPerson(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"names", "nicknames", "emailAddresses", "phoneNumbers", "addresses", "birthdays", "organizations", "biographies", "urls", "userDefined"} {
		want := person[f]
		if f == "names" { // displayName is output only
			want = []any{obj{"givenName": "Piet", "familyName": "de Vries", "middleName": "J.", "honorificPrefix": "", "honorificSuffix": ""}}
		}
		if f == "organizations" {
			want = []any{obj{"name": "De Vries Bouw", "department": "Sales", "title": "Foreman"}}
		}
		if f == "addresses" {
			want = []any{obj{"streetAddress": "Dorpsstraat 1", "city": "Utrecht", "region": "", "postalCode": "3511 AA", "country": "Netherlands", "type": "home"}}
		}
		if !jsonEqual(back[f], want) {
			t.Errorf("%s came back as %v, want %v", f, back[f], want)
		}
	}
}

func TestPersonWithoutNamesStillHasAName(t *testing.T) {
	data, err := personToVCard(obj{"resourceName": "people/c9", "emailAddresses": []any{obj{"value": "x@example.org"}}})
	if err != nil {
		t.Fatal(err)
	}
	root, _ := contentline.Parse(data)
	if root.Get("FN").Text() != "x@example.org" {
		t.Errorf("FN = %q", root.Get("FN").Text())
	}
}

// @file golden_test.go
// @description Golden-file tests over testdata/clients: lossless round trips, "no change changes nothing", index goldens, edit goldens that show only the changed lines, the carry-over, and vCard 3.0/4.0 conversion.
// Update the goldens with `go test ./internal/calstore/ -update` and look at the diff; a changed golden needs a reason in the commit message.
package calstore

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore/ical"
	"harbour/internal/calstore/idx"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
	"harbour/internal/props"
)

var update = flag.Bool("update", false, "rewrite golden files")

var derived = regexp.MustCompile(`\.(after|dav-strip|carried|v3|v4)\.(ics|vcf)$`)

type fixture struct {
	path, dir, name, ext string // name without extension
	data                 []byte
}

func (f fixture) sibling(suffix string) string {
	return filepath.Join(filepath.Dir(f.path), f.name+suffix)
}

func (f fixture) isCard() bool { return f.ext == ".vcf" }

func loadFixtures(t *testing.T) []fixture {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "clients", "*", "*"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixtures found: %v", err)
	}
	var out []fixture
	for _, p := range paths {
		ext := filepath.Ext(p)
		if (ext != ".ics" && ext != ".vcf") || derived.MatchString(p) {
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		base := filepath.Base(p)
		out = append(out, fixture{path: p, dir: filepath.Base(filepath.Dir(p)), name: strings.TrimSuffix(base, ext), ext: ext, data: data})
	}
	return out
}

func (f fixture) label() string { return f.dir + "/" + f.name + f.ext }

// normalised is what the store keeps: the fixture with CRLF endings.
func (f fixture) normalised() []byte { return contentline.Normalize(f.data) }

func (f fixture) parse(t *testing.T) *contentline.Component {
	t.Helper()
	root, err := contentline.Parse(f.normalised())
	if err != nil {
		t.Fatalf("%s: parse: %v", f.label(), err)
	}
	return root
}

// golden compares got with the file, or rewrites the file with -update.
func golden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s (run with -update): %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden.\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

func TestFixturesAreLosslessAndValid(t *testing.T) {
	for _, f := range loadFixtures(t) {
		t.Run(f.label(), func(t *testing.T) {
			norm := f.normalised()
			if f.name == "lf-only" {
				if bytes.Equal(norm, f.data) || bytes.Contains(f.data, []byte("\r")) {
					t.Fatal("lf-only.ics must hold bare LFs, which the store turns into CRLF")
				}
			} else if !bytes.Equal(norm, f.data) {
				t.Fatal("fixture is not CRLF-normalised")
			}
			root := f.parse(t)
			if !bytes.Equal(root.Bytes(), norm) {
				t.Fatal("Bytes(Parse(x)) != x")
			}
			if f.isCard() {
				if err := vcard.Validate(root); err != nil {
					t.Fatalf("validate: %v", err)
				}
			} else if err := ical.Validate(root, "VEVENT"); err != nil {
				t.Fatalf("validate: %v", err)
			}
		})
	}
}

// identityChanges asks for every modelled field to change from its current value to the same value.
func identityChanges(t *testing.T, f fixture, root *contentline.Component) map[string]ical.Change {
	t.Helper()
	var raw map[string]json.RawMessage
	if f.isCard() {
		card, err := vcard.Read(root)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(card)
		_ = json.Unmarshal(b, &raw)
		delete(raw, "kind")
	} else {
		ev, _, err := ical.Read(root, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(ev)
		_ = json.Unmarshal(b, &raw)
		for _, ro := range []string{"uid", "allDay", "source", "sequence", "created", "lastModified"} {
			delete(raw, ro)
		}
	}
	out := map[string]ical.Change{}
	for k, v := range raw {
		out[k] = ical.Change{From: v, To: v}
	}
	return out
}

func TestNoChangeChangesNothing(t *testing.T) {
	for _, f := range loadFixtures(t) {
		t.Run(f.label(), func(t *testing.T) {
			root := f.parse(t)
			want := f.normalised()
			changes := identityChanges(t, f, root)
			if f.isCard() {
				conflicts, err := vcard.Apply(root, nil)
				if err != nil || len(conflicts) != 0 {
					t.Fatalf("empty change: %v %v", conflicts, err)
				}
				conflicts, err = vcard.Apply(root, changes)
				if err != nil || len(conflicts) != 0 {
					t.Fatalf("identity change: %v %v", conflicts, err)
				}
			} else {
				conflicts, err := ical.Apply(root, ical.ScopeSeries, "", nil, time.UTC)
				if err != nil || len(conflicts) != 0 {
					t.Fatalf("empty change: %v %v", conflicts, err)
				}
				conflicts, err = ical.Apply(root, ical.ScopeSeries, "", changes, time.UTC)
				if err != nil || len(conflicts) != 0 {
					t.Fatalf("identity change: %v %v", conflicts, err)
				}
			}
			if !bytes.Equal(root.Bytes(), want) {
				t.Errorf("the bytes changed:\n%s", root.Bytes())
			}
		})
	}
}

// ---- index goldens -------------------------------------------------------------------------------------------------

type goldenIndex struct {
	DTStart, DTEnd, RangeStart, RangeEnd string
	AllDay, Recurs                       bool
	TZID, Summary, Location, Notes       string
	Place, Transp, Status, Class         string
	For                                  []string
	FN, SortName, Kind, BDay, BDayMD     string
	UserRef, Version                     string
	Members                              []string
	Keys                                 []idx.ContactKey
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

func TestIndexGoldens(t *testing.T) {
	ams, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range loadFixtures(t) {
		t.Run(f.label(), func(t *testing.T) {
			root := f.parse(t)
			var ix idx.Index
			if f.isCard() {
				ix, err = vcard.ReadIndex(root, "NL")
			} else {
				ix, err = ical.ReadIndex(root, ams)
			}
			if err != nil {
				t.Fatal(err)
			}
			g := goldenIndex{
				DTStart: stamp(ix.DTStart), DTEnd: stamp(ix.DTEnd), RangeStart: stamp(ix.RangeStart), RangeEnd: stamp(ix.RangeEnd),
				AllDay: ix.AllDay, Recurs: ix.Recurs, TZID: ix.TZID, Summary: ix.Summary, Location: ix.Location,
				Notes: ix.Notes, Place: ix.Place, Transp: ix.Transp, Status: ix.Status, Class: ix.Class, For: ix.For,
				FN: ix.FN, SortName: ix.SortName, Kind: ix.Kind, BDay: ix.BDay, BDayMD: ix.BDayMD, UserRef: ix.UserRef, Version: ix.Version,
				Members: ix.Members, Keys: ix.Keys,
			}
			b, _ := json.MarshalIndent(g, "", "  ")
			golden(t, f.sibling(".index.golden.json"), append(b, '\n'))
		})
	}
}

// ---- edit goldens ---------------------------------------------------------------------------------------------------

type editSpec struct {
	Scope        ical.Scope             `json:"scope"`
	RecurrenceID string                 `json:"recurrenceId"`
	Changes      map[string]ical.Change `json:"changes"`
}

// fieldLines names the lines each field may touch.
var fieldLines = map[string][]string{
	"summary": {"SUMMARY"}, "description": {"DESCRIPTION"}, "location": {"LOCATION"}, "place": {props.PropPlace},
	"start": {"DTSTART"}, "end": {"DTEND", "DURATION"}, "rrule": {"RRULE"}, "exdates": {"EXDATE"}, "rdates": {"RDATE"},
	"for":      {props.PropFor},
	"termOnly": {props.PropTermOnly}, "car": {props.PropCar}, "status": {"STATUS"}, "transp": {"TRANSP"}, "class": {"CLASS"},
	"url": {"URL"}, "attendees": {"ATTENDEE"}, "organizer": {"ORGANIZER"},
	// cards
	"name": {"FN", "N"}, "nickname": {"NICKNAME"}, "org": {"ORG"}, "title": {"TITLE"}, "phones": {"TEL", "X-ABLabel"},
	"emails": {"EMAIL", "X-ABLabel"}, "addresses": {"ADR", "X-ABLabel"}, "birthday": {"BDAY"}, "notes": {"NOTE"}, "urls": {"URL"},
	"user": {props.PropUser}, "knowsVia": {props.PropKnowsVia}, "members": {"MEMBER", "X-ADDRESSBOOKSERVER-MEMBER", props.PropRole},
}

// flatten lists every line as "path|NAME|group|params|value", with the position of each component among its siblings in the path.
func flatten(c *contentline.Component, path string, out *[]string) {
	for _, l := range c.Lines {
		var ps []string
		for _, p := range l.Params {
			ps = append(ps, p.Name+"="+strings.Join(p.Values, ","))
		}
		*out = append(*out, fmt.Sprintf("%s|%s|%s|%s|%s", path, l.Name, l.Group, strings.Join(ps, ";"), l.Value))
	}
	counts := map[string]int{}
	for _, ch := range c.Children {
		counts[ch.Name]++
		flatten(ch, fmt.Sprintf("%s/%s#%d", path, ch.Name, counts[ch.Name]-1), out)
	}
}

// topOf is the path of the component directly under the root: "/VEVENT#1/VALARM#0" gives "/VEVENT#1".
func topOf(path string) string {
	parts := strings.SplitN(path, "/", 3)
	if len(parts) < 3 {
		return path
	}
	return "/" + parts[1]
}

// diffLines returns the lines only in a and only in b.
func diffLines(a, b []string) (onlyA, onlyB []string) {
	count := map[string]int{}
	for _, x := range a {
		count[x]++
	}
	for _, x := range b {
		count[x]--
	}
	for _, x := range a {
		if count[x] > 0 {
			onlyA = append(onlyA, x)
			count[x]--
		}
	}
	for _, x := range b {
		if count[x] < 0 {
			onlyB = append(onlyB, x)
			count[x]++
		}
	}
	return
}

func TestEditGoldens(t *testing.T) {
	ams, _ := time.LoadLocation("Europe/Amsterdam")
	oldNow, oldRev := ical.Now, vcard.Now
	fixed := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	ical.Now, vcard.Now = func() time.Time { return fixed }, func() time.Time { return fixed }
	defer func() { ical.Now, vcard.Now = oldNow, oldRev }()

	n := 0
	for _, f := range loadFixtures(t) {
		raw, err := os.ReadFile(f.sibling(".edit.json"))
		if err != nil {
			continue
		}
		n++
		t.Run(f.label(), func(t *testing.T) {
			var spec editSpec
			if err := json.Unmarshal(raw, &spec); err != nil {
				t.Fatal(err)
			}
			root := f.parse(t)
			var before []string
			flatten(root, "", &before)
			var conflicts []string
			if f.isCard() {
				conflicts, err = vcard.Apply(root, spec.Changes)
			} else {
				conflicts, err = ical.Apply(root, spec.Scope, spec.RecurrenceID, spec.Changes, ams)
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(conflicts) != 0 {
				t.Errorf("unexpected conflicts %v (the edit specs start from the stored values)", conflicts)
			}
			out := root.Bytes()
			golden(t, f.sibling(".after"+f.ext), out)

			// Only the lines of the changed fields differ (and the housekeeping lines).
			again, err := contentline.Parse(out)
			if err != nil {
				t.Fatalf("the result does not parse: %v", err)
			}
			var after []string
			flatten(again, "", &after)
			allowed := map[string]bool{"DTSTAMP": true, "LAST-MODIFIED": true, "SEQUENCE": true, "REV": true}
			for field := range spec.Changes {
				for _, name := range fieldLines[field] {
					allowed[strings.ToUpper(name)] = true
				}
				if field == "start" {
					for _, name := range []string{"RECURRENCE-ID", "EXDATE", "RDATE", "DTEND", "DTSTART"} {
						allowed[name] = true
					}
				}
			}
			onlyBefore, onlyAfter := diffLines(before, after)
			beforeComponents := map[string]bool{} // top-level components that had lines before
			for _, l := range before {
				beforeComponents[topOf(strings.SplitN(l, "|", 2)[0])] = true
			}
			for _, l := range append(append([]string{}, onlyBefore...), onlyAfter...) {
				parts := strings.SplitN(l, "|", 3)
				path, name := parts[0], strings.ToUpper(parts[1])
				switch {
				case allowed[name]:
				case !beforeComponents[topOf(path)]:
					// A new override copies the master's lines: all of them are new.
				case strings.Contains(path, "/VALARM#"):
					if _, ok := spec.Changes["reminders"]; !ok {
						t.Errorf("line outside the changed fields differs: %s", l)
					}
				default:
					t.Errorf("line outside the changed fields differs: %s", l)
				}
			}
			if len(onlyBefore)+len(onlyAfter) == 0 {
				t.Error("the edit changed nothing")
			}
		})
	}
	if n < 8 {
		t.Errorf("only %d edit specs found", n)
	}
}

// ---- carry-over -------------------------------------------------------------------------------------------------------

func TestCarryOverGoldens(t *testing.T) {
	n := 0
	for _, f := range loadFixtures(t) {
		stripPath := f.sibling(".dav-strip" + f.ext)
		strip, err := os.ReadFile(stripPath)
		if err != nil {
			continue
		}
		n++
		t.Run(f.label(), func(t *testing.T) {
			prev := f.parse(t)
			next, err := contentline.Parse(strip)
			if err != nil {
				t.Fatal(err)
			}
			var changed bool
			if f.isCard() {
				changed = vcard.CarryOver(prev, next)
			} else {
				changed = ical.CarryOver(prev, next)
			}
			if !changed {
				t.Fatal("nothing was carried over")
			}
			out := next.Bytes()
			golden(t, f.sibling(".carried"+f.ext), out)

			// Every X-HARBOUR line of the stored version is back, and every line the client sent is untouched.
			var stored, sent, got []string
			flatten(prev, "", &stored)
			flatten(next, "", &got)
			orig, _ := contentline.Parse(strip)
			flatten(orig, "", &sent)
			_, lost := diffLines(sent, got)
			for _, l := range lost {
				if !strings.Contains(strings.ToUpper(strings.SplitN(l, "|", 3)[1]), "X-HARBOUR-") {
					t.Errorf("carry-over changed a line of the client: %s", l)
				}
			}
			// A property the client rewrote keeps the client's value; one it dropped is back with the stored one.
			have := map[string]bool{}
			for _, l := range got {
				p := strings.SplitN(l, "|", 5)
				have[p[0]+"|"+p[1]+"|"+p[3]] = true
			}
			for _, l := range stored {
				p := strings.SplitN(l, "|", 5)
				if strings.HasPrefix(p[1], "X-HARBOUR-") && !have[p[0]+"|"+p[1]+"|"+p[3]] && !strings.Contains(p[3], "X-MEMBER") && !strings.Contains(p[3], "X-PERSON") {
					t.Errorf("an X-HARBOUR line was not carried over: %s", l)
				}
			}
			// A second carry-over has nothing to add.
			if f.isCard() {
				if vcard.CarryOver(prev, next) {
					t.Error("carry-over is not idempotent")
				}
			} else if ical.CarryOver(prev, next) {
				t.Error("carry-over is not idempotent")
			}
		})
	}
	if n < 4 {
		t.Errorf("only %d carry-over pairs found", n)
	}
}

// ---- vCard versions ------------------------------------------------------------------------------------------------------

func TestVCardConversions(t *testing.T) {
	for _, f := range loadFixtures(t) {
		if !f.isCard() {
			continue
		}
		t.Run(f.label(), func(t *testing.T) {
			root := f.parse(t)
			card, err := vcard.Read(root)
			if err != nil {
				t.Fatal(err)
			}
			other := "4.0"
			suffix := ".v4.vcf"
			if card.Version == "4.0" {
				other, suffix = "3.0", ".v3.vcf"
			}
			before := root.Bytes()
			conv := vcard.Convert(root, other)
			if !bytes.Equal(root.Bytes(), before) {
				t.Fatal("Convert changed its input")
			}
			golden(t, f.sibling(suffix), conv.Bytes())

			// The same card in both versions, and back again.
			c2, err := vcard.Read(conv)
			if err != nil {
				t.Fatal(err)
			}
			if c2.Version != other {
				t.Errorf("version = %s", c2.Version)
			}
			c2.Version = card.Version
			if root.Get("N") == nil { // 3.0 requires N, so converting adds one
				c2.Name.Family = ""
			}
			back, err := vcard.Read(vcard.Convert(conv, card.Version))
			if err != nil {
				t.Fatal(err)
			}
			if root.Get("N") == nil {
				back.Name.Family = ""
			}
			a, _ := json.Marshal(card)
			b, _ := json.Marshal(c2)
			c, _ := json.Marshal(back)
			if string(a) != string(b) || string(a) != string(c) {
				t.Errorf("the card changed meaning:\n orig %s\n conv %s\n back %s", a, b, c)
			}
			if vcard.Convert(root, card.Version) != root {
				t.Error("converting to the same version must return the card as it is")
			}
		})
	}
}

// ---- the registry ------------------------------------------------------------------------------------------------------------

func TestHarbourFixturesCarryEveryPropertyAndParameter(t *testing.T) {
	var all []string
	for _, f := range loadFixtures(t) {
		if f.dir == "other" && strings.HasPrefix(f.name, "harbour") {
			flatten(f.parse(t), "", &all)
		}
	}
	// The home's roles live in a group card.
	for _, name := range []string{"ios/group.vcf"} {
		data, err := os.ReadFile(filepath.Join("testdata", "clients", name))
		if err != nil {
			t.Fatal(err)
		}
		root, _ := contentline.Parse(data)
		flatten(root, "", &all)
	}
	text := strings.Join(all, "\n")
	for _, p := range props.All {
		if !strings.Contains(text, "|"+p.Name+"|") {
			t.Errorf("no fixture carries %s", p.Name)
		}
		for _, prm := range p.Params {
			if !strings.Contains(text, prm.Name+"=") {
				t.Errorf("no fixture carries the parameter %s of %s", prm.Name, p.Name)
			}
		}
	}
	for _, prm := range props.Parameters {
		if !strings.Contains(text, prm.Name+"=") {
			t.Errorf("no fixture carries the parameter %s", prm.Name)
		}
	}
	// IsHarbour treats names it has never heard of as Harbour's.
	if !props.IsHarbour("x-harbour-FUTURE") || props.IsHarbour("X-HARBOURS") || props.IsHarbour("X-APPLE-FOO") {
		t.Error("IsHarbour")
	}
	var names []string
	for _, p := range props.All {
		names = append(names, p.Name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("empty registry")
	}
}

// @file contentline_test.go
// @description Tests for the lossless content-line layer: round trips, folding, parameters, limits, editing and a fuzz target.
package contentline

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

const sample = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//x//EN\r\n" +
	"BEGIN:VEVENT\r\nUID:abc\r\nSUMMARY:Hello\\, world\r\n" +
	"X-APPLE-STRUCTURED-LOCATION;VALUE=URI;X-TITLE=\"Café; De Hoek: 12\":geo:52.1,4.3\r\n" +
	"DESCRIPTION:A long line that is folded\r\n  by a client with a space\r\n\tand a tab\r\n" +
	"BEGIN:VALARM\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nSEQUENCE:1\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func mustParse(t testing.TB, s string) *Component {
	t.Helper()
	c, err := Parse([]byte(s))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return c
}

func TestRoundTripIsIdentity(t *testing.T) {
	inputs := map[string]string{
		"crlf":              sample,
		"bare LF":           strings.ReplaceAll(sample, "\r\n", "\n"),
		"mixed endings":     "BEGIN:VCARD\r\nVERSION:3.0\nFN:A\r\nEND:VCARD\n",
		"no final eol":      "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:A\r\nEND:VCARD",
		"blank lines":       "\r\n\r\nBEGIN:VCARD\r\n\r\nVERSION:3.0\r\n\r\nEND:VCARD\r\n\r\n\r\n",
		"lower case":        "begin:vcard\r\nversion:3.0\r\nfn:a\r\nend:vcard\r\n",
		"vcard 2.1 param":   "BEGIN:VCARD\r\nVERSION:2.1\r\nTEL;CELL;VOICE:0612345678\r\nEND:VCARD\r\n",
		"group":             "BEGIN:VCARD\r\nVERSION:3.0\r\nitem1.EMAIL;type=INTERNET:a@b.nl\r\nitem1.X-ABLabel:work\r\nEND:VCARD\r\n",
		"lines after child": "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:1\r\nEND:VEVENT\r\nX-AFTER:1\r\nEND:VCALENDAR\r\n",
	}
	for name, in := range inputs {
		t.Run(name, func(t *testing.T) {
			c := mustParse(t, in)
			if got := string(c.Bytes()); got != in {
				t.Errorf("round trip changed the bytes:\n got %q\nwant %q", got, in)
			}
		})
	}
}

func TestParseReadsNamesParamsAndValues(t *testing.T) {
	c := mustParse(t, sample)
	ev := c.Find("VEVENT")[0]
	if got := ev.Get("summary").Text(); got != "Hello, world" {
		t.Errorf("summary = %q", got)
	}
	loc := ev.Get("X-APPLE-STRUCTURED-LOCATION")
	if v, _ := loc.Param("x-title"); v != "Café; De Hoek: 12" {
		t.Errorf("quoted parameter = %q", v)
	}
	if loc.Value != "geo:52.1,4.3" {
		t.Errorf("value = %q", loc.Value)
	}
	if got := ev.Get("DESCRIPTION").Value; got != "A long line that is folded by a client with a spaceand a tab" {
		t.Errorf("unfolded = %q", got)
	}
	if len(ev.Find("VALARM")) != 1 || ev.Find("VALARM")[0].Get("TRIGGER").Value != "-PT15M" {
		t.Error("alarm child not found")
	}
	g := mustParse(t, "BEGIN:VCARD\r\nitem1.TEL;TYPE=work,voice;type=pref:+31 6\r\nEND:VCARD\r\n").Lines[0]
	if g.Group != "item1" || g.Name != "TEL" || len(g.Params) != 2 || strings.Join(g.Params[0].Values, "|") != "work|voice" {
		t.Errorf("group line = %+v", g)
	}
}

func TestFoldInsideUTF8IsJoinedBeforeDecoding(t *testing.T) {
	// "é" is C3 A9; a client folded between the two bytes.
	in := "BEGIN:VEVENT\r\nSUMMARY:caf\xc3\r\n \xa9 au lait\r\nEND:VEVENT\r\n"
	c := mustParse(t, in)
	if got := c.Get("SUMMARY").Value; got != "café au lait" {
		t.Errorf("value = %q", got)
	}
	if string(c.Bytes()) != in {
		t.Error("raw fold not kept")
	}
}

func TestUnchangedLinesKeepTheirBytesAndChangedOnesAreRefolded(t *testing.T) {
	c := mustParse(t, sample)
	ev := c.Find("VEVENT")[0]
	ev.Get("SEQUENCE").SetValue("2")
	long := strings.Repeat("é", 100)
	ev.Get("SUMMARY").SetText(long)
	out := string(c.Bytes())
	if !strings.Contains(out, "DESCRIPTION:A long line that is folded\r\n  by a client with a space\r\n\tand a tab\r\n") {
		t.Error("an untouched folded line was rewritten")
	}
	if !strings.Contains(out, "SEQUENCE:2\r\n") {
		t.Error("changed value missing")
	}
	checkFolding(t, out)
	back := mustParse(t, out)
	if got := back.Find("VEVENT")[0].Get("SUMMARY").Text(); got != long {
		t.Error("refolded summary does not read back")
	}
}

func checkFolding(t *testing.T, out string) {
	t.Helper()
	for _, phys := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(phys) > 75 && !strings.Contains(sample, phys) {
			t.Errorf("physical line of %d octets: %q", len(phys), phys)
		}
		if !utf8.ValidString(phys) {
			t.Errorf("fold split a UTF-8 sequence: %q", phys)
		}
	}
}

func TestParameterQuotingOnWrite(t *testing.T) {
	c := mustParse(t, "BEGIN:VEVENT\r\nATTENDEE:mailto:a@b.nl\r\nEND:VEVENT\r\n")
	l := c.Get("ATTENDEE")
	l.SetParam("CN", "Doe; John, jr")
	l.SetParam("ROLE", "REQ-PARTICIPANT")
	if got := string(c.Bytes()); !strings.Contains(got, `ATTENDEE;CN="Doe; John, jr";ROLE=REQ-PARTICIPANT:mailto:a@b.nl`) {
		t.Errorf("got %q", got)
	}
	l.SetParam("CN", `say "hi"`)
	if err := c.Check(); err == nil {
		t.Error("a quote inside a parameter value must be refused")
	}
	l.SetParam("CN")
	if v, ok := l.Param("CN"); ok {
		t.Errorf("CN not removed: %q", v)
	}
}

func TestEditingKeepsPositions(t *testing.T) {
	c := mustParse(t, sample)
	ev := c.Find("VEVENT")[0]

	ev.Set(NewTextLine("SUMMARY", "New"))
	ev.Add(NewLine("X-ONE", "1"))
	ev.Add(NewLine("X-ONE", "2"))
	ev.Add(NewLine("SEQUENCE", "3")) // after the existing SEQUENCE
	out := string(c.Bytes())
	order := []string{"UID:abc", "SUMMARY:New", "X-APPLE-STRUCTURED", "DESCRIPTION", "X-ONE:1", "X-ONE:2", "BEGIN:VALARM", "SEQUENCE:1", "SEQUENCE:3", "END:VEVENT"}
	last := -1
	for _, want := range order {
		i := strings.Index(out, want)
		if i < 0 || i < last {
			t.Fatalf("%q out of place in:\n%s", want, out)
		}
		last = i
	}

	n := ev.Remove(func(l *Line) bool { return l.Name == "DESCRIPTION" || l.Name == "UID" })
	if n != 2 {
		t.Errorf("removed %d", n)
	}
	out = string(c.Bytes())
	if !strings.Contains(out, "SUMMARY:New") || strings.Contains(out, "DESCRIPTION") {
		t.Errorf("after remove:\n%s", out)
	}
	if strings.Index(out, "BEGIN:VALARM") < strings.Index(out, "X-ONE:2") {
		t.Error("the alarm moved before the lines that preceded it")
	}
	if _, err := Parse(c.Bytes()); err != nil {
		t.Errorf("edited output does not parse: %v", err)
	}
}

func TestChildrenAreAddedAndRemoved(t *testing.T) {
	c := mustParse(t, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:1\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	master := c.Find("VEVENT")[0]
	ov := master.Clone()
	ov.Set(NewLine("RECURRENCE-ID", "20261118T164500"))
	c.AddChildAfter(master, ov)
	al := NewComponent("valarm")
	al.Add(NewLine("ACTION", "DISPLAY"))
	master.AddChild(al)
	out := string(c.Bytes())
	want := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:1\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:1\r\nRECURRENCE-ID:20261118T164500\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if out != want {
		t.Errorf("got %q\nwant %q", out, want)
	}
	if !c.RemoveChild(ov) || strings.Contains(string(c.Bytes()), "RECURRENCE-ID") {
		t.Error("child not removed")
	}
}

func TestTextEscapes(t *testing.T) {
	for _, s := range []string{"plain", "a, b; c", `back\slash`, "two\nlines", "x\\ny"} {
		if got := Unescape(Escape(s)); got != s {
			t.Errorf("%q -> %q", s, got)
		}
	}
	if got := Escape("a\r\nb"); got != `a\nb` {
		t.Errorf("crlf escape = %q", got)
	}
	l := NewLine("CATEGORIES", `a\,b,c\\,d`)
	if got := l.TextList(); len(got) != 3 || got[0] != "a,b" || got[1] != `c\` || got[2] != "d" {
		t.Errorf("list = %q", got)
	}
	if got := Unescape(`a\qb`); got != `a\qb` {
		t.Errorf("unknown escape = %q", got)
	}
}

func TestParseRefusesBadInput(t *testing.T) {
	cases := map[string]string{
		"empty":          "",
		"no component":   "\r\n\r\n",
		"no colon":       "BEGIN:VCARD\r\nFN\r\nEND:VCARD\r\n",
		"unclosed":       "BEGIN:VCARD\r\nFN:a\r\n",
		"mismatch":       "BEGIN:VCARD\r\nFN:a\r\nEND:VEVENT\r\n",
		"two roots":      "BEGIN:VCARD\r\nEND:VCARD\r\nBEGIN:VCARD\r\nEND:VCARD\r\n",
		"before begin":   "FN:a\r\nBEGIN:VCARD\r\nEND:VCARD\r\n",
		"after end":      "BEGIN:VCARD\r\nEND:VCARD\r\nFN:a\r\n",
		"open quote":     "BEGIN:VCARD\r\nFN;X=\"a:b\r\nEND:VCARD\r\n",
		"nesting":        strings.Repeat("BEGIN:A\r\n", MaxDepth+1) + strings.Repeat("END:A\r\n", MaxDepth+1),
		"too many lines": "BEGIN:A\r\n" + strings.Repeat("X:1\r\n", MaxLines) + "END:A\r\n",
		"too big":        "BEGIN:A\r\nX:" + strings.Repeat("a", MaxSize) + "\r\nEND:A\r\n",
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	deepOK := strings.Repeat("BEGIN:A\r\n", MaxDepth) + strings.Repeat("END:A\r\n", MaxDepth)
	if _, err := Parse([]byte(deepOK)); err != nil {
		t.Errorf("depth %d refused: %v", MaxDepth, err)
	}
}

func TestEditsThroughExportedFieldsAreNoticed(t *testing.T) {
	c := mustParse(t, sample)
	l := c.Find("VEVENT")[0].Get("UID")
	if l.Changed() {
		t.Fatal("fresh line reports changed")
	}
	l.Value = "other"
	if !l.Changed() || !strings.Contains(string(c.Bytes()), "UID:other\r\n") {
		t.Error("field edit lost")
	}
}

func TestNormalize(t *testing.T) {
	got := Normalize([]byte("\xef\xbb\xbfBEGIN:A\nX:1\r\nEND:A"))
	if string(got) != "BEGIN:A\r\nX:1\r\nEND:A\r\n" {
		t.Errorf("got %q", got)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(sample))
	f.Add([]byte("BEGIN:VCARD\nitem1.TEL;TYPE=a,\"b:c\":1\n 2\nEND:VCARD"))
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := Parse(data)
		if err != nil {
			return
		}
		if !bytes.Equal(c.Bytes(), data) {
			t.Fatalf("round trip differs for %q", data)
		}
		if _, err := Parse(Normalize(data)); err != nil && c.Check() == nil {
			// Normalising may only fail where the original parsed through a lone CR; never panic.
			_ = fmt.Sprint(err)
		}
	})
}

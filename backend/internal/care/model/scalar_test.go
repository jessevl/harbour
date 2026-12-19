// @file scalar_test.go
// @description Tests of the date and time helpers and of the null-when-empty encodings.
// Used by: go test.
package model

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDateArithmetic(t *testing.T) {
	cases := []struct {
		d       Date
		weekday int
		monday  Date
	}{
		{"2026-11-09", 1, "2026-11-09"},
		{"2026-11-15", 7, "2026-11-09"},
		{"2027-01-01", 5, "2026-12-28"},
		{"2024-02-29", 4, "2024-02-26"},
	}
	for _, c := range cases {
		if got := c.d.Weekday(); got != c.weekday {
			t.Errorf("%s weekday = %d, want %d", c.d, got, c.weekday)
		}
		if got := c.d.Monday(); got != c.monday {
			t.Errorf("%s monday = %s, want %s", c.d, got, c.monday)
		}
	}
	if got := Date("2026-12-28").AddDays(7); got != "2027-01-04" {
		t.Errorf("AddDays across the year = %s", got)
	}
	if got := Date("2026-11-20").DaysUntil("2026-12-04"); got != 14 {
		t.Errorf("DaysUntil = %d", got)
	}
	if Date("nonsense").Valid() || !Date("nonsense").Day().IsZero() {
		t.Errorf("an invalid date must not parse")
	}
	if got := Date("2026-11-09").Month(); got != "2026-11" {
		t.Errorf("Month = %q", got)
	}
}

func TestTimeMinutes(t *testing.T) {
	if got := Time("12:30").Minutes(); got != 750 {
		t.Errorf("12:30 = %d", got)
	}
	if got := TimeOf(750); got != "12:30" {
		t.Errorf("TimeOf(750) = %s", got)
	}
	if Time("bad").Minutes() != 0 || TimeOf(-5) != "00:00" || TimeOf(5000) != "23:59" {
		t.Errorf("out of range times must clamp")
	}
}

func TestNullWhenEmpty(t *testing.T) {
	type row struct {
		By  Opt  `json:"by"`
		End Date `json:"end"`
	}
	b, err := json.Marshal(row{})
	if err != nil || string(b) != `{"by":null,"end":null}` {
		t.Fatalf("marshal empty = %s, %v", b, err)
	}
	b, _ = json.Marshal(row{By: "jelle", End: "2027-01-01"})
	if string(b) != `{"by":"jelle","end":"2027-01-01"}` {
		t.Fatalf("marshal set = %s", b)
	}
	var r row
	if err := json.Unmarshal([]byte(`{"by":null,"end":null}`), &r); err != nil || r.By != "" || r.End != "" {
		t.Fatalf("unmarshal null = %+v, %v", r, err)
	}
	if err := json.Unmarshal([]byte(`{"by":3}`), &r); err == nil {
		t.Fatalf("a number is not a person")
	}
}

func TestMarkPersonNullDiffersFromAbsent(t *testing.T) {
	var absent, null, set Mark
	for raw, m := range map[string]*Mark{
		`{"leg":"r:a:2026-11-09:drop","state":"asked"}`:                &absent,
		`{"leg":"r:a:2026-11-09:drop","state":"asked","person":null}`:  &null,
		`{"leg":"r:a:2026-11-09:drop","state":"yes","person":"jelle"}`: &set,
	} {
		if err := json.Unmarshal([]byte(raw), m); err != nil {
			t.Fatal(err)
		}
	}
	if absent.PersonSet || !null.PersonSet || null.Person != "" || !set.PersonSet || set.Person != "jelle" {
		t.Fatalf("absent=%+v null=%+v set=%+v", absent, null, set)
	}
	for m, want := range map[*Mark]string{
		&absent: `{"leg":"r:a:2026-11-09:drop","state":"asked"}`,
		&null:   `{"leg":"r:a:2026-11-09:drop","state":"asked","person":null}`,
		&set:    `{"leg":"r:a:2026-11-09:drop","state":"yes","person":"jelle"}`,
	} {
		b, err := json.Marshal(m)
		if err != nil || string(b) != want {
			t.Errorf("marshal = %s, %v; want %s", b, err, want)
		}
	}
	if err := json.Unmarshal([]byte(`{"person":5}`), &absent); err == nil {
		t.Errorf("a number is not a person")
	}
}

func TestRangeContains(t *testing.T) {
	r := Range{From: "2026-12-19", To: "2027-01-03"}
	if !r.Contains("2026-12-19") || !r.Contains("2027-01-03") || r.Contains("2027-01-04") || r.Contains("2026-12-18") {
		t.Errorf("both ends are inside, the days around are not")
	}
}

func TestWeekStart(t *testing.T) {
	for _, c := range []struct {
		d     Date
		first time.Weekday
		want  Date
	}{
		{"2026-11-11", time.Monday, "2026-11-09"},
		{"2026-11-09", time.Monday, "2026-11-09"},
		{"2026-11-15", time.Monday, "2026-11-09"},
		{"2026-11-11", time.Sunday, "2026-11-08"},
		{"2026-11-15", time.Sunday, "2026-11-15"},
		{"2026-11-14", time.Sunday, "2026-11-08"},
		{"2027-01-01", time.Sunday, "2026-12-27"},
	} {
		if got := c.d.WeekStart(c.first); got != c.want {
			t.Errorf("%s from %v: %s, want %s", c.d, c.first, got, c.want)
		}
	}
}

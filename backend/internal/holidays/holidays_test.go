// @file holidays_test.go
// @description Tests of the holiday rules: Easter against known dates, the Dutch days with Koningsdag's Sunday rule and Bevrijdingsdag's lustrum, Belgium and Germany, the country of a zone and of the setting, and the shipped school holidays.
package holidays

import (
	"strings"
	"testing"
)

func TestEaster(t *testing.T) {
	for year, want := range map[int]string{2000: "2000-04-23", 2008: "2008-03-23", 2011: "2011-04-24", 2019: "2019-04-21", 2024: "2024-03-31", 2025: "2025-04-20", 2026: "2026-04-05", 2027: "2027-03-28", 2038: "2038-04-25", 2285: "2285-03-22"} {
		if got := Easter(year).Format("2006-01-02"); got != want {
			t.Errorf("Easter %d = %s, want %s", year, got, want)
		}
	}
}

func byKey(days []Day) map[string]Day {
	out := map[string]Day{}
	for _, d := range days {
		out[d.Key] = d
	}
	return out
}

func TestNetherlands2026(t *testing.T) {
	days := Year("NL", 2026)
	want := map[string]string{
		"nieuwjaarsdag": "2026-01-01", "goede-vrijdag": "2026-04-03", "eerste-paasdag": "2026-04-05", "tweede-paasdag": "2026-04-06",
		"koningsdag": "2026-04-27", "bevrijdingsdag": "2026-05-05", "hemelvaartsdag": "2026-05-14", "eerste-pinksterdag": "2026-05-24",
		"tweede-pinksterdag": "2026-05-25", "eerste-kerstdag": "2026-12-25", "tweede-kerstdag": "2026-12-26",
	}
	if len(days) != len(want) {
		t.Fatalf("%d days, want %d: %+v", len(days), len(want), days)
	}
	got := byKey(days)
	for k, d := range want {
		if got[k].Date != d {
			t.Errorf("%s = %q, want %s", k, got[k].Date, d)
		}
	}
	for i := 1; i < len(days); i++ {
		if days[i].Date < days[i-1].Date {
			t.Errorf("not in date order: %s before %s", days[i-1].Date, days[i].Date)
		}
	}
	if !strings.Contains(got["goede-vrijdag"].Note, "Not a day off for everyone") {
		t.Errorf("Goede Vrijdag is not marked: %q", got["goede-vrijdag"].Note)
	}
	if !strings.Contains(got["bevrijdingsdag"].Note, "next in 2030") {
		t.Errorf("Bevrijdingsdag 2026 note: %q", got["bevrijdingsdag"].Note)
	}
}

func TestKingsDayMovesOffSunday(t *testing.T) {
	// 27 April is a Sunday in 2025 and 2031: Koningsdag is on Saturday the 26th.
	for year, want := range map[int]string{2025: "2025-04-26", 2031: "2031-04-26", 2027: "2027-04-27", 2014: "2014-04-26", 2013: "2013-04-30", 2006: "2006-04-29"} {
		if got := byKey(Year("NL", year))["koningsdag"].Date; got != want {
			t.Errorf("Koningsdag %d = %s, want %s", year, got, want)
		}
	}
}

func TestLiberationDayLustrum(t *testing.T) {
	for _, year := range []int{2025, 2030} {
		if n := byKey(Year("NL", year))["bevrijdingsdag"].Note; !strings.HasPrefix(n, "Lustrum") {
			t.Errorf("%d: %q", year, n)
		}
	}
	if n := byKey(Year("NL", 2031))["bevrijdingsdag"].Note; !strings.Contains(n, "next in 2035") {
		t.Errorf("2031: %q", n)
	}
}

func TestBelgiumAndGermany(t *testing.T) {
	be := byKey(Year("BE", 2026))
	if len(be) != 10 || be["nationale-feestdag"].Date != "2026-07-21" || be["paasmaandag"].Date != "2026-04-06" || be["pinkstermaandag"].Date != "2026-05-25" {
		t.Errorf("Belgium 2026: %+v", be)
	}
	de := byKey(Year("DE", 2026))
	if len(de) != 9 || de["tag-der-deutschen-einheit"].Date != "2026-10-03" || de["karfreitag"].Date != "2026-04-03" || de["christi-himmelfahrt"].Date != "2026-05-14" {
		t.Errorf("Germany 2026: %+v", de)
	}
	if Year("FR", 2026) != nil {
		t.Error("a country without rules has days")
	}
}

func TestCountryFor(t *testing.T) {
	cases := []struct{ setting, zone, want string }{
		{"", "Europe/Amsterdam", "NL"},
		{"", "Europe/Brussels", "BE"},
		{"", "Europe/London", ""},
		{"DE", "Europe/Amsterdam", "DE"},
		{None, "Europe/Amsterdam", ""},
		{"XX", "Europe/Berlin", "DE"},
	}
	for _, c := range cases {
		if got := CountryFor(c.setting, c.zone); got != c.want {
			t.Errorf("CountryFor(%q, %q) = %q, want %q", c.setting, c.zone, got, c.want)
		}
	}
	if cs := Countries(); len(cs) != 3 || cs[0].Name != "Belgium" || cs[2].Code != "NL" {
		t.Errorf("Countries = %+v", cs)
	}
}

func TestBetweenCrossesYears(t *testing.T) {
	got := Between("NL", "2026-12-20", "2027-01-05")
	if len(got) != 3 || got[0].Key != "eerste-kerstdag" || got[2].Date != "2027-01-01" {
		t.Errorf("Between = %+v", got)
	}
	if Between("NL", "2026-12-25", "2026-12-25") != nil {
		t.Error("an empty window has days")
	}
}

func TestShippedSchoolHolidays(t *testing.T) {
	cals := SchoolCalendars()
	if len(cals) != 3 || cals[0].Region != "noord" || cals[1].ID != "builtin:school-nl-midden" || cals[2].Region != "zuid" {
		t.Fatalf("calendars: %+v", cals)
	}
	if SchoolVersion() == "" || !strings.HasPrefix(SchoolVersion(), "nl:20") {
		t.Errorf("version %q", SchoolVersion())
	}
	for _, c := range cals {
		if c.Name != "School holidays · Netherlands, region "+c.Region || c.Until < "2028-01-01" {
			t.Errorf("%s: %q until %s", c.ID, c.Name, c.Until)
		}
		ps := c.Periods()
		if len(ps) < 10 {
			t.Errorf("%s has %d holidays", c.ID, len(ps))
		}
		for i, p := range ps {
			if p.To < p.From || len(p.From) != 10 || p.Name == "" {
				t.Errorf("%s: bad period %+v", c.ID, p)
			}
			if i > 0 && p.From <= ps[i-1].To {
				t.Errorf("%s: %s overlaps %s", c.ID, p.Name, ps[i-1].Name)
			}
		}
	}
	// The published Christmas holiday of 2026-2027 is the same everywhere; the autumn holiday of midden is 17 to 25 October 2026.
	midden, ok := School("builtin:school-nl-midden")
	if !ok {
		t.Fatal("no midden")
	}
	found := map[string]Period{}
	for _, p := range midden.Periods() {
		found[p.SchoolYear+" "+p.Name] = p
	}
	if p := found["2026-2027 Kerstvakantie"]; p.From != "2026-12-19" || p.To != "2027-01-03" || !p.Compulsory {
		t.Errorf("Kerstvakantie 2026-2027: %+v", p)
	}
	if p := found["2026-2027 Herfstvakantie"]; p.From != "2026-10-17" || p.To != "2026-10-25" || p.Compulsory {
		t.Errorf("Herfstvakantie 2026-2027 midden: %+v", p)
	}
	if _, ok := School("builtin:school-nl-west"); ok || !IsBuiltin("builtin:school-nl-west") || IsBuiltin("abc123") {
		t.Error("ids")
	}
}

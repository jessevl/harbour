// @file holidays.go
// @description Public holidays by country, computed by rule with no network: the countries Harbour has rules for, the household's country (its setting, else the one its zone is in), and the days of a year.
// Used by: internal/calendar (the Public holidays calendar and the range answer), internal/family (Settings › Family space).
//
// Each country is a small rule file (nl.go, be.go, de.go) that lists a year's days; Easter-based days come from
// easter.go. A country is added by writing its file and an entry in `countries`; names are the country's own.
package holidays

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Day is one public holiday.
type Day struct {
	// Date is YYYY-MM-DD.
	Date string `json:"date"`
	// Key is stable across years ("koningsdag"): the computed calendar's UIDs and hrefs are made from it.
	Key  string `json:"key"`
	Name string `json:"name"`
	// Note says what to know about the day, such as that it is not a day off for everyone; often empty.
	Note string `json:"note"`
}

// Country is a country Harbour has holiday rules for.
type Country struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type rules struct {
	name string
	days func(year int) []Day
}

var countries = map[string]rules{
	"NL": {"Netherlands", netherlands},
	"BE": {"Belgium", belgium},
	"DE": {"Germany", germany},
}

// zones are the time zones that point at a country when the household has not chosen one.
var zones = map[string]string{
	"Europe/Amsterdam": "NL",
	"Europe/Brussels":  "BE",
	"Europe/Berlin":    "DE",
	"Europe/Busingen":  "DE",
}

// None is the stored setting of a household that wants no public holidays.
const None = "none"

// Countries lists the countries with rules, by name.
func Countries() []Country {
	out := make([]Country, 0, len(countries))
	for code, r := range countries {
		out = append(out, Country{Code: code, Name: r.name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Known says whether there are rules for a country code.
func Known(code string) bool {
	_, ok := countries[code]
	return ok
}

// OfZone is the country a time zone points at, "" when Harbour has no rules for it.
func OfZone(zone string) string { return zones[zone] }

// CountryFor is the household's country: the stored setting when it names a country, none when it is None, else the
// country of the zone. "" means no public holidays.
func CountryFor(setting, zone string) string {
	switch {
	case setting == None:
		return ""
	case Known(setting):
		return setting
	}
	return OfZone(zone)
}

// Year lists a country's public holidays of a year, in date order; nil for a country without rules.
func Year(code string, year int) []Day {
	r, ok := countries[code]
	if !ok {
		return nil
	}
	days := r.days(year)
	sort.SliceStable(days, func(i, j int) bool { return days[i].Date < days[j].Date })
	return days
}

// Between lists a country's public holidays from from (inclusive) to to (exclusive), both YYYY-MM-DD.
func Between(code, from, to string) []Day {
	a, errA := time.Parse("2006-01-02", from)
	b, errB := time.Parse("2006-01-02", to)
	if errA != nil || errB != nil || !Known(code) {
		return nil
	}
	var out []Day
	for y := a.Year(); y <= b.Year(); y++ {
		for _, d := range Year(code, y) {
			if d.Date >= from && d.Date < to {
				out = append(out, d)
			}
		}
	}
	return out
}

var fingerprint = sync.OnceValue(func() string {
	h := sha256.New()
	for _, c := range Countries() {
		for y := 2000; y <= 2100; y++ {
			for _, d := range Year(c.Code, y) {
				fmt.Fprintf(h, "%s|%s|%s|%s|%s;", c.Code, d.Date, d.Key, d.Name, d.Note)
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
})

// Fingerprint changes whenever a rule does (a new build with other days or names), so the answers and sync tokens made
// from the rules move with it while staying the same across restarts.
func Fingerprint() string { return fingerprint() }

// on makes a Day for a date.
func on(t time.Time, key, name, note string) Day {
	return Day{Date: t.Format("2006-01-02"), Key: key, Name: name, Note: note}
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// @file publicholidays.go
// @description Public holidays: the days of the household's country that fall in a window (the range answer's quiet chips) and the computed, read-only Public holidays calendar phones see (one all-day transparent event per day, last year to two years ahead).
// Used by: range.go, calstore (computed collections), origin.go.
//
// The days come from internal/holidays, computed by rule; the country is the household's setting, else the one its zone
// is in (holidays.CountryFor). Who sees the calendar follows the collection's level, as Dinners do.
package calendar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/holidays"
	"harbour/internal/recur"
	"harbour/internal/visibility"
)

// HolidaysKind is the `computed` kind of the Public holidays calendar; HolidaysSlug is its slug in the family space.
const (
	HolidaysKind = "holidays"
	HolidaysSlug = "public-holidays"
)

// HolidayJSON is one public holiday in a range answer.
type HolidayJSON struct {
	Date    string `json:"date"`
	Name    string `json:"name"`
	Note    string `json:"note"`
	Country string `json:"country"`
}

// country is the household's country for public holidays, "" for none.
func (f facts) country() string { return holidays.CountryFor(f.Settings.Country, f.TZ.String()) }

// holidaysVisible says whether the viewer sees the Public holidays calendar.
func (s *Service) holidaysVisible(ctx context.Context, v visibility.Viewer) bool {
	c, err := s.store.CollectionBySlug(ctx, "", "calendar", HolidaysSlug)
	if err != nil {
		return false
	}
	lvl, err := s.vis.CollectionLevel(ctx, v, c)
	return err == nil && lvl >= visibility.Titles
}

// holidaysBetween lists the public holidays from from (inclusive) to to (exclusive) that the viewer may see.
func (s *Service) holidaysBetween(ctx context.Context, v visibility.Viewer, f facts, from, to recur.Date) []HolidayJSON {
	out := []HolidayJSON{}
	code := f.country()
	if code == "" || !s.holidaysVisible(ctx, v) {
		return out
	}
	for _, d := range holidays.Between(code, dateString(from), dateString(to)) {
		out = append(out, HolidayJSON{Date: d.Date, Name: d.Name, Note: d.Note, Country: code})
	}
	return out
}

// holidaysVersion is what the range answer's holidays are made of: the country and the rules.
func holidaysVersion(f facts) string { return f.country() + ":" + holidays.Fingerprint() }

// ---- the computed Public holidays calendar --------------------------------------------------------------------------

type holidaysProvider struct{ s *Service }

// years are the years the phones' calendar holds: last year to two years ahead, in the household's zone.
func holidayYears(f facts) (int, int) {
	y := Now().In(f.TZ).Year()
	return y - 1, y + 2
}

// Version is a hash of the country, the years held and the rules.
func (p *holidaysProvider) Version(ctx context.Context, viewer string, c *calstore.Collection) (string, error) {
	f, err := p.s.basics()
	if err != nil {
		return "", err
	}
	a, b := holidayYears(f)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d|%s", holidaysVersion(f), a, b, f.TZ)))
	return hex.EncodeToString(sum[:8]), nil
}

// List returns one event per public holiday of the years held.
func (p *holidaysProvider) List(ctx context.Context, viewer string, c *calstore.Collection) ([]calstore.ComputedObject, error) {
	f, err := p.s.basics()
	if err != nil {
		return nil, err
	}
	code := f.country()
	var out []calstore.ComputedObject
	if code == "" {
		return out, nil
	}
	a, b := holidayYears(f)
	for y := a; y <= b; y++ {
		for _, d := range holidays.Year(code, y) {
			root, err := holidayEvent(code, y, d)
			if err != nil {
				continue
			}
			ix, err := ical.ReadIndex(root, f.TZ)
			if err != nil {
				continue
			}
			data := root.Bytes()
			name := holidayName(code, y, d)
			out = append(out, calstore.ComputedObject{Href: name + ".ics", UID: name + "@harbour", ETag: calstore.ETagOf(data), Data: data, Index: ix})
		}
	}
	return out, nil
}

// holidayName is the href and UID stem: "holiday-nl-2026-koningsdag".
func holidayName(code string, year int, d holidays.Day) string {
	return "holiday-" + strings.ToLower(code) + "-" + strconv.Itoa(year) + "-" + d.Key
}

// holidayEvent is the phone's view of a public holiday: an all-day event, transparent so it makes nobody busy, with the
// note (Goede Vrijdag is not a day off for everyone) as its description.
func holidayEvent(code string, year int, d holidays.Day) (*contentline.Component, error) {
	day, err := time.Parse("2006-01-02", d.Date)
	if err != nil {
		return nil, err
	}
	root := contentline.NewComponent("VCALENDAR")
	root.Add(contentline.NewLine("VERSION", "2.0"))
	root.Add(contentline.NewLine("PRODID", ProdID))
	ev := contentline.NewComponent("VEVENT")
	root.AddChild(ev)
	ev.Add(contentline.NewTextLine("UID", holidayName(code, year, d)+"@harbour"))
	ev.Add(contentline.NewLine("DTSTAMP", "20260101T000000Z"))
	ds := contentline.NewLine("DTSTART", day.Format("20060102"))
	ds.SetParam("VALUE", "DATE")
	de := contentline.NewLine("DTEND", day.AddDate(0, 0, 1).Format("20060102"))
	de.SetParam("VALUE", "DATE")
	ev.Add(ds)
	ev.Add(de)
	ev.Add(contentline.NewTextLine("SUMMARY", d.Name))
	if d.Note != "" {
		ev.Add(contentline.NewTextLine("DESCRIPTION", d.Note))
	}
	ev.Add(contentline.NewLine("TRANSP", "TRANSPARENT"))
	if err := root.Check(); err != nil {
		return nil, err
	}
	return root, nil
}

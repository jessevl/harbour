// @file scalar.go
// @description The small value types of the care model: dates and wall-clock times as the strings the API carries, and a
// string that is JSON null when empty ("nobody yet", "no override"). Wall-clock values never meet a time zone here: the
// engine works on the household's own calendar (care.md "Words used here").
// Used by: care/engine, and care (the store and the API) through the types of this package.
package model

import (
	"encoding/json"
	"fmt"
	"time"
)

// Date is a calendar date, "YYYY-MM-DD". The zero value (empty) means "no date" and encodes as JSON null.
type Date string

// Time is a wall-clock time, "HH:MM", in the household's zone.
type Time string

// Opt is a string that is JSON null when empty: a person who is not set yet ("Who?"), an override a block does not have.
type Opt string

// Who is an optional person id: empty is "Who?", JSON null.
type Who = Opt

// MarshalJSON writes null for the empty string.
func (o Opt) MarshalJSON() ([]byte, error) {
	if o == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(o))
}

// UnmarshalJSON reads null as the empty string.
func (o *Opt) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*o = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("optional text: %w", err)
	}
	*o = Opt(s)
	return nil
}

// MarshalJSON writes null for the empty date, so an open-ended rule has "end": null.
func (d Date) MarshalJSON() ([]byte, error) {
	if d == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(d))
}

// UnmarshalJSON reads null as the empty date.
func (d *Date) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*d = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("date: %w", err)
	}
	*d = Date(s)
	return nil
}

const dateLayout = "2006-01-02"

// DateOf formats a time's calendar date in the time's own zone.
func DateOf(t time.Time) Date { return Date(t.Format(dateLayout)) }

// Valid reports whether the date parses.
func (d Date) Valid() bool {
	_, err := time.Parse(dateLayout, string(d))
	return err == nil
}

// Day returns the date as midnight UTC, which makes date arithmetic free of daylight saving. An invalid date is the zero time.
func (d Date) Day() time.Time {
	t, err := time.Parse(dateLayout, string(d))
	if err != nil {
		return time.Time{}
	}
	return t
}

// AddDays moves the date by n days.
func (d Date) AddDays(n int) Date {
	t := d.Day()
	if t.IsZero() {
		return d
	}
	return DateOf(t.AddDate(0, 0, n))
}

// Weekday is 1 for Monday to 7 for Sunday.
func (d Date) Weekday() int {
	w := int(d.Day().Weekday())
	if w == 0 {
		return 7
	}
	return w
}

// Monday is the Monday of the week holding the date. The plan's A and B weeks count from it whatever the household's
// first day of the week is.
func (d Date) Monday() Date { return d.AddDays(1 - d.Weekday()) }

// WeekStart is the first day (first: time.Monday or time.Sunday) of the week holding the date: the household's weeks.
func (d Date) WeekStart(first time.Weekday) Date {
	return d.AddDays(-((int(d.Day().Weekday()) - int(first) + 7) % 7))
}

// Month is "YYYY-MM".
func (d Date) Month() string {
	if len(d) < 7 {
		return ""
	}
	return string(d[:7])
}

// DaysUntil is the number of days from d to other (negative when other is earlier).
func (d Date) DaysUntil(other Date) int {
	return int(other.Day().Sub(d.Day()).Hours() / 24)
}

// Minutes is the minutes since midnight; an invalid time is 0.
func (t Time) Minutes() int {
	var h, m int
	if len(t) != 5 || t[2] != ':' {
		return 0
	}
	if _, err := fmt.Sscanf(string(t), "%d:%d", &h, &m); err != nil {
		return 0
	}
	return h*60 + m
}

// TimeOf formats minutes since midnight as "HH:MM", clamped to the day.
func TimeOf(minutes int) Time {
	if minutes < 0 {
		minutes = 0
	}
	if minutes > 23*60+59 {
		minutes = 23*60 + 59
	}
	return Time(fmt.Sprintf("%02d:%02d", minutes/60, minutes%60))
}

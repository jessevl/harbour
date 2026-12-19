// @file nl.go
// @description The public holidays of the Netherlands (the national days of the Algemene termijnenwet and the collective agreements), with their Dutch names.
// Used by: holidays.go.
//
// Goede Vrijdag and Bevrijdingsdag are national days, but whether they are a day off depends on the employer's
// collective agreement: Goede Vrijdag is a day off for some, Bevrijdingsdag for most only every five years (the
// lustrum, 2025, 2030). Both carry a note saying so.
package holidays

import (
	"fmt"
	"time"
)

func netherlands(year int) []Day {
	easter := Easter(year)
	days := []Day{
		on(date(year, time.January, 1), "nieuwjaarsdag", "Nieuwjaarsdag", ""),
		on(easter.AddDate(0, 0, -2), "goede-vrijdag", "Goede Vrijdag", "Not a day off for everyone."),
		on(easter, "eerste-paasdag", "Eerste Paasdag", ""),
		on(easter.AddDate(0, 0, 1), "tweede-paasdag", "Tweede Paasdag", ""),
		kingsDay(year),
		liberationDay(year),
		on(easter.AddDate(0, 0, 39), "hemelvaartsdag", "Hemelvaartsdag", ""),
		on(easter.AddDate(0, 0, 49), "eerste-pinksterdag", "Eerste Pinksterdag", ""),
		on(easter.AddDate(0, 0, 50), "tweede-pinksterdag", "Tweede Pinksterdag", ""),
		on(date(year, time.December, 25), "eerste-kerstdag", "Eerste Kerstdag", ""),
		on(date(year, time.December, 26), "tweede-kerstdag", "Tweede Kerstdag", ""),
	}
	return days
}

// kingsDay is Koningsdag, 27 April, or the 26th when the 27th is a Sunday; before 2014 it was Koninginnedag on 30
// April, or the 29th when the 30th was a Sunday.
func kingsDay(year int) Day {
	if year < 2014 {
		d := date(year, time.April, 30)
		if d.Weekday() == time.Sunday {
			d = d.AddDate(0, 0, -1)
		}
		return on(d, "koningsdag", "Koninginnedag", "")
	}
	d := date(year, time.April, 27)
	if d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, -1)
	}
	return on(d, "koningsdag", "Koningsdag", "")
}

// liberationDay is Bevrijdingsdag, 5 May every year; a day off for most only in a lustrum year.
func liberationDay(year int) Day {
	note := "Lustrum year: a day off for most."
	if year%5 != 0 {
		note = fmt.Sprintf("Not a day off for everyone; for most only every five years (next in %d).", year+5-year%5)
	}
	return on(date(year, time.May, 5), "bevrijdingsdag", "Bevrijdingsdag", note)
}

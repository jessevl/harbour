// @file de.go
// @description The nationwide public holidays of Germany, with their German names.
// Used by: holidays.go.
//
// Germany's states add days of their own (Heilige Drei Könige, Fronleichnam, Reformationstag and others); Harbour has
// no state setting, so only the nine days kept everywhere are listed.
package holidays

import "time"

func germany(year int) []Day {
	easter := Easter(year)
	return []Day{
		on(date(year, time.January, 1), "neujahr", "Neujahr", ""),
		on(easter.AddDate(0, 0, -2), "karfreitag", "Karfreitag", ""),
		on(easter.AddDate(0, 0, 1), "ostermontag", "Ostermontag", ""),
		on(date(year, time.May, 1), "tag-der-arbeit", "Tag der Arbeit", ""),
		on(easter.AddDate(0, 0, 39), "christi-himmelfahrt", "Christi Himmelfahrt", ""),
		on(easter.AddDate(0, 0, 50), "pfingstmontag", "Pfingstmontag", ""),
		on(date(year, time.October, 3), "tag-der-deutschen-einheit", "Tag der Deutschen Einheit", ""),
		on(date(year, time.December, 25), "erster-weihnachtstag", "1. Weihnachtstag", ""),
		on(date(year, time.December, 26), "zweiter-weihnachtstag", "2. Weihnachtstag", ""),
	}
}

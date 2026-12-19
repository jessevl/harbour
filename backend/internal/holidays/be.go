// @file be.go
// @description The ten legal public holidays of Belgium, with their Dutch names.
// Used by: holidays.go.
//
// Belgium's holidays are the same across the country; the regional and community days (11 July, 27 September, 15
// November) are not days off by law and are left out.
package holidays

import "time"

func belgium(year int) []Day {
	easter := Easter(year)
	return []Day{
		on(date(year, time.January, 1), "nieuwjaar", "Nieuwjaar", ""),
		on(easter.AddDate(0, 0, 1), "paasmaandag", "Paasmaandag", ""),
		on(date(year, time.May, 1), "dag-van-de-arbeid", "Dag van de Arbeid", ""),
		on(easter.AddDate(0, 0, 39), "olh-hemelvaart", "O.L.H. Hemelvaart", ""),
		on(easter.AddDate(0, 0, 50), "pinkstermaandag", "Pinkstermaandag", ""),
		on(date(year, time.July, 21), "nationale-feestdag", "Nationale feestdag", ""),
		on(date(year, time.August, 15), "olv-hemelvaart", "O.L.V. Hemelvaart", ""),
		on(date(year, time.November, 1), "allerheiligen", "Allerheiligen", ""),
		on(date(year, time.November, 11), "wapenstilstand", "Wapenstilstand", ""),
		on(date(year, time.December, 25), "kerstmis", "Kerstmis", ""),
	}
}

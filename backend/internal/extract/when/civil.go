// civil.go: calendar arithmetic on whole days since 1970-01-01 (proleptic Gregorian), so date maths needs no time.Time
// and no zone: the parser works on local wall-clock days. Weekdays count from Monday = 0 because weeks start on
// Monday (rule 16). Mirrors frontend/src/lib/when/civil.ts.

package when

import "fmt"

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// daysFromCivil is the number of days since 1970-01-01 of a civil date (Hinnant's algorithm).
func daysFromCivil(y, m, d int) int {
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	mp := m - 3
	if m <= 2 {
		mp = m + 9
	}
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

func civilFromDays(z int) (y, m, d int) {
	z += 719468
	era := floorDiv(z, 146097)
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d = doy - (153*mp+2)/5 + 1
	if mp < 10 {
		m = mp + 3
	} else {
		m = mp - 9
	}
	y = yoe + era*400
	if m <= 2 {
		y++
	}
	return y, m, d
}

// weekdayOf is Monday = 0 ... Sunday = 6.
func weekdayOf(days int) int { return ((days % 7) + 7 + 3) % 7 }

func daysInMonth(y, m int) int {
	ny, nm := y, m+1
	if m == 12 {
		ny, nm = y+1, 1
	}
	return daysFromCivil(ny, nm, 1) - daysFromCivil(y, m, 1)
}

func fmtDate(days int) string {
	y, m, d := civilFromDays(days)
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}

func fmtDateTime(days, minutes int) string {
	return fmt.Sprintf("%sT%02d:%02d:00", fmtDate(days), minutes/60, minutes%60)
}

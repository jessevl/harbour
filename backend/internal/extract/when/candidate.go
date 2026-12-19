// candidate.go: a candidate is one possible span found by a matcher: a token range, how many connector tokens before it
// leave the title with it (lead), the tie-break priority and the data derive needs. data.role names what it is. The
// overlap pass in select.go keeps the longest candidates first and then the lowest priority number.

package when

// Tie-break order at equal length: calendar phrase, place, repeat, date, time, person.
const (
	prioCalendar = iota
	prioPlace
	prioRepeat
	prioDate
	prioTime
	prioFor
	prioZone
)

// cdata holds the payload of every role; only the fields of its role are used. Roles: date, time, duration, repeat,
// until, term, for, place, calendar.
type cdata struct {
	role string

	// date
	days       int
	ordinalDay int // 0 = none
	mismatch   bool
	word       string // "today", "tonight" or ""
	bareWd     int    // weekday index of a bare weekday, -1 = none

	// time (start and end are minutes, -1 = none) and duration
	start, end int
	hint       string
	allDay     bool
	minutes    int

	// repeat
	freq     string
	interval int
	wds      []int
	nth      int // 1..4, -1 = last, 0 = none

	// for
	ids        []string
	withAuthor bool

	// place
	ref *string

	// calendar
	calendar string

	// zone
	tzid string
}

type candidate struct {
	kind                  string
	start, end, lead, pri int
	data                  cdata
}

func dateData(days int) cdata { return cdata{role: "date", days: days, bareWd: -1} }

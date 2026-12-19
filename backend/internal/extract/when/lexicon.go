// lexicon.go: English and Dutch word tables, all in folded form (lower case, no diacritics). Two-letter Dutch weekday
// forms (ma, di, wo, do, vr, za, zo) are left out on purpose: they are ordinary words too often. Mirrors
// frontend/src/lib/when/lexicon.ts.

package when

import "strings"

func table(entries map[string]int) map[string]int {
	m := map[string]int{}
	for words, v := range entries {
		for _, w := range strings.Fields(words) {
			m[w] = v
		}
	}
	return m
}

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// weekdays maps a word to its index, Monday = 0.
var weekdays = table(map[string]int{
	"monday mon maandag":                0,
	"tuesday tue tues dinsdag":          1,
	"wednesday wed woensdag woe":        2,
	"thursday thu thur thurs donderdag": 3,
	"friday fri vrijdag":                4,
	"saturday sat zaterdag":             5,
	"sunday sun zondag":                 6,
})

var months = table(map[string]int{
	"january jan januari":     1,
	"february feb februari":   2,
	"march mar maart mrt":     3,
	"april apr":               4,
	"may mei":                 5,
	"june jun juni":           6,
	"july jul juli":           7,
	"august aug augustus":     8,
	"september sep sept":      9,
	"october oct oktober okt": 10,
	"november nov":            11,
	"december dec":            12,
})

// numberWords are for "half vijf" and "om de twee weken".
var numberWords = table(map[string]int{
	"one een": 1, "two twee": 2, "three drie": 3, "four vier": 4, "five vijf": 5, "six zes": 6,
	"seven zeven": 7, "eight acht": 8, "nine negen": 9, "ten tien": 10, "eleven elf": 11, "twelve twaalf": 12,
})

// timeQualifier is the hint a qualifier word sets and whether a bare number may follow ("at 5").
type timeQualifier struct {
	hint string
	bare bool
}

var timeQualifiers = map[string]timeQualifier{
	"at": {"", true}, "om": {"", true}, "from": {"", false}, "vanaf": {"", false}, "van": {"", false},
	"around": {"around", false}, "rond": {"around", false}, "omstreeks": {"around", false},
	"by": {"by", false}, "uiterlijk": {"by", false},
}

var (
	rangeSeparators = set("to tot")
	untilWords      = set("until tot")
	everyWords      = set("every each elke iedere ieder")
	andWords        = set("and en & ,")
	dateConnectors  = set("on op")
	weekWords       = set("week weeks weken")
	dayWords        = set("day days dag dagen")
)

// durationUnits holds minutes per unit word.
var durationUnits = table(map[string]int{
	"hour hours hr hrs h uur uren":           60,
	"min mins minute minutes minuut minuten": 1,
})

// ordinalWords are the positions of a monthly weekday: 1..4, last = -1.
var ordinalWords = table(map[string]int{
	"first eerste": 1, "second tweede": 2, "third derde": 3, "fourth vierde": 4, "last laatste": -1,
})

type repeatWord struct {
	freq     string
	weekdays bool
}

var repeatWords = map[string]repeatWord{
	"daily": {"DAILY", false}, "dagelijks": {"DAILY", false}, "weekly": {"WEEKLY", false}, "wekelijks": {"WEEKLY", false},
	"monthly": {"MONTHLY", false}, "maandelijks": {"MONTHLY", false}, "yearly": {"YEARLY", false},
	"annually": {"YEARLY", false}, "jaarlijks": {"YEARLY", false},
	"weekdays": {"WEEKLY", true}, "doordeweeks": {"WEEKLY", true},
}

// unitAfterEvery are the words after "every" that name a unit.
var unitAfterEvery = map[string]repeatWord{
	"day": {"DAILY", false}, "dag": {"DAILY", false}, "week": {"WEEKLY", false}, "month": {"MONTHLY", false},
	"maand": {"MONTHLY", false}, "year": {"YEARLY", false}, "jaar": {"YEARLY", false},
	"weekday": {"WEEKLY", true}, "weekdays": {"WEEKLY", true},
}

// termPhrases are the "term time only" phrases.
var termPhrases = [][]string{
	{"not", "in", "the", "holidays"}, {"niet", "in", "de", "vakanties"}, {"niet", "in", "de", "vakantie"},
	{"only", "in", "term", "time"}, {"school", "weeks", "only"}, {"alleen", "schoolweken"},
	{"term", "time"}, {"school", "weeks"}, {"schoolweken"},
}

var (
	placeFreeConnectors  = set("at bij @")
	placeKnownConnectors = set("in op")
	withWords            = set("with met")
	forWords             = set("for voor")
	groupWords           = set("group groep")
	everyoneWords        = set("everyone iedereen family familie gezin")
	kidsWords            = set("kids kinderen")
	determiners          = set("the de het")

	calendarWords        = set("calendar agenda kalender")
	familyCalendarOne    = set("familieagenda familiekalender gezinsagenda gezinskalender")
	familyAdjectives     = set("family familie gezins")
	personalAdjectives   = set("personal persoonlijke private")
	calendarPrepositions = set("in op on to")
	calendarDeterminers  = set("my mijn the de het our onze")
	myWords              = set("my mijn")
)

// @file words.go
// @description The word lists of the extraction rules as Go data: event words in two tiers, closure cues, verbs, connectors. Every entry is lower case and unique (words_test.go).
//
// Phrases are written as typed ("sports day", "parents' evening"); matching folds them and ignores apostrophes.
package extract

import "strings"

// splitList splits a comma separated list of phrases.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// tier1Words are event words that name the event by themselves (English, then Dutch).
var tier1Words = splitList(`sports day, parents' evening, parents evening, parent-teacher meeting, information evening,
school trip, field trip, excursion, school photographer, school photos, open day, open house, birthday party, party,
play date, playdate, sleepover, football, football training, football match, match, hockey, swimming lesson, swimming,
dentist, doctor, haircut, vet, rehearsal, performance, concert, musical, christmas dinner, christmas market, bake sale,
book fair, lice check, sinterklaas, tournament,
sportdag, ouderavond, informatieavond, tienminutengesprek, tienminutengesprekken, oudergesprek, schoolreisje, schoolreis,
excursie, schoolfoto, schoolfotograaf, open dag, verjaardagsfeestje, kinderfeestje, feestje, feest, partijtje,
speelafspraak, logeerpartij, voetbal, voetbaltraining, wedstrijd, zwemles, zwemmen, tandarts, huisarts, dokter,
consultatiebureau, kapper, dierenarts, repetitie, uitvoering, voorstelling, kerstdiner, kerstmarkt,
kerstviering, sinterklaasfeest, sinterklaasviering, luizencontrole, toernooi`)

// tier2Words are general event words, used when no tier-1 word is there.
var tier2Words = splitList(`appointment, meeting, training, dinner, lunch, drinks, afspraak, vergadering, etentje, borrel, overleg`)

// closureWords are the closure cues as phrases; "vakantie" compounds and "holiday" with a modifier are handled in closure.go (a closure makes no finding; its sentence keeps its dates and times from becoming events).
var closureWords = splitList(`closed, closes, study day, teacher training day, inset day, no school, strike, holiday, holidays,
half term, half-term, are free, are off, studiedag, studiedagen, gesloten, dicht, geen school, staking, staken, vrij, lesvrij`)

// holidayModifiers may stand before "holiday(s)" and are part of the cue as written.
var holidayModifiers = set(`christmas autumn spring summer winter easter`)

// notClosureBefore words, within two words before a closure cue, say it is not a closure ("na de herfstvakantie").
var notClosureBefore = set(`na after voor before tijdens during since sinds`)

// deadlineWords stand directly before a deadline date.
var deadlineWords = splitList(`before, by, until, till, no later than, voor, uiterlijk, tot`)

// arriveBefore words stand before a time that says when to be there.
var arriveBefore = splitList(`before, voor, no later than, be there, gather, verzamelen, aanwezig`)

var driveVerbs = set(`drive driving rijden rijd rijdt rij`)

var negations = set(`not cannot niet geen nooit never`)

var placePrepositions = set(`at in bij op to naar`)

// placeStops end a place that starts with a capital, besides punctuation, dates and times.
var placeStops = set(`and en on op from van at om with met is are zijn was will wordt we ik jij je u kan can please graag`)

var dutchMarkers = set(`de het een en van voor niet wij jullie zijn op met graag groet uw je`)

var firstPerson = set(`i i'll i'd i'm i've we we'll we're we'd we've ik wij`)

var subjectPronouns = set(`i i'll i'd i'm i've we we'll we're we'd we've you he she they ik wij jij je u jullie hij ze zij`)

var youWords = set(`you your je jij jou jouw jullie u`)

var modalsEN = set(`can could would will`)

var modalsNL = set(`kun kan kunnen kunt wil wilt willen zou zouden`)

var pronounObjects = set(`him her them hem haar hen`)

var conjunctions = set(`and en but maar so dus then dan while terwijl`)

// homeCuePhrases say the event is at the sender's home.
var homeCuePhrases = [][]string{
	{"come", "over"}, {"come", "round"}, {"our", "place"}, {"our", "house"}, {"bij", "ons"}, {"komen", "spelen"}, {"komt", "spelen"},
}

// comeWords in the reader's own message give the recipients' home as the place ("Nina can come", "Nina komt").
var comeWords = set(`come komt komen`)

var monthWords = set(`january february march april may june july august september october november december januari februari maart mei juni juli augustus oktober jan feb mar mrt apr jun jul aug sep sept oct okt nov dec`)

var weekdayWords = set(`monday tuesday wednesday thursday friday saturday sunday maandag dinsdag woensdag donderdag vrijdag zaterdag zondag mon tue tues wed thu thur thurs fri sat sun woe`)

// automatedLocalParts are sender local parts of machines (tray rule 4); "info" is not one.
var automatedLocalParts = set(`noreply no-reply donotreply do-not-reply mailer-daemon postmaster notifications notification newsletter news nieuwsbrief billing invoice factuur receipts orders bestellingen`)

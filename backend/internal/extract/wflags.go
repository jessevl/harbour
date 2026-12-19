// @file wflags.go
// @description Word classes read once per word: the rules ask the same few word lists about every word of every sentence, so scanWords looks a word up once and keeps the answer in its flags.
//
// A flag stands for a membership in a word list (date trigger, phrase start,
// Dutch marker, "every", closure cue start, negation, conjunction, subject pronoun). The lists stay where they are
// (words.go and the files that own them); this file only combines them.
package extract

// wflag is a set of word classes.
type wflag uint16

const (
	fDateTrigger    wflag = 1 << iota // dateTriggers: starts a date or time in extract/when
	fPhraseStart                      // phraseStarts: first word of an event, sign-up phrase
	fDutch                            // dutchMarkers
	fEvery                            // everyWords
	fClosureStart                     // first word of a closure cue phrase
	fNegation                         // negations
	fConjunction                      // conjunctions
	fSubjectPronoun                   // subjectPronouns, tested on the folded word with apostrophes
	fHomeStart                        // first word of a homeCuePhrases entry
	fCome                             // comeWords
)

// flagsByKey holds the classes tested on the key (apostrophes removed); flagsByNorm the one tested on the norm.
var (
	flagsByKey  map[string]wflag
	flagsByNorm map[string]wflag
	flagsBoth   map[string]wflag // words whose key and norm are the same string, which is nearly all of them
)

func init() {
	flagsByKey, flagsByNorm, flagsBoth = map[string]wflag{}, map[string]wflag{}, map[string]wflag{}
	add := func(m map[string]bool, f wflag) {
		for k := range m {
			flagsByKey[k] |= f
		}
	}
	add(dateTriggers, fDateTrigger)
	add(phraseStarts, fPhraseStart)
	add(dutchMarkers, fDutch)
	add(everyWords, fEvery)
	add(negations, fNegation)
	add(conjunctions, fConjunction)
	for k := range closureCuePhrases {
		flagsByKey[k] |= fClosureStart
	}
	for _, p := range homeCuePhrases {
		flagsByKey[p[0]] |= fHomeStart
	}
	add(comeWords, fCome)
	for k := range subjectPronouns {
		flagsByNorm[k] |= fSubjectPronoun
	}
	for k, f := range flagsByKey {
		flagsBoth[k] |= f
	}
	for k, f := range flagsByNorm {
		flagsBoth[k] |= f
	}
	for k := range flagsBoth {
		gate[k[0]] |= 1 << min(len(k), 31)
	}
}

// gate is a cheap filter in front of the map lookup: for each first byte, the word lengths at which some listed word
// exists. Most words of a text fail it and cost no hashing.
var gate [256]uint32

// classify returns the classes of a word.
func classify(norm, key string) wflag {
	if key == "" {
		return 0
	}
	if norm == key {
		if gate[key[0]]&(1<<min(len(key), 31)) == 0 {
			return 0
		}
		return flagsBoth[key]
	}
	return flagsByKey[key] | flagsByNorm[norm]
}

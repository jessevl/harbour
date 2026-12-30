// @file extract.go
// @description Mail findings for the household: events and invitations read from a message (Find) and the rollup of a thread (Thread). Pure: no database, no clock, no network; English and Dutch.
// Used by: internal/mail (findings, rollup, classification).
//
// Findings are suggestions: nothing is created from mail without a person's action. The rules below are the ones
// shared/extract-vectors.json pins (73 cases); when a rule and a vector disagree, the vector wins. Dates and times come
// from extract/when's matchers (when.Dates, when.Times) and mean what they mean in the typed-entry grammar.
//
//  1. Text: the plain text without quoted lines, without a reply header and everything after it, without a signature;
//     forwarded blocks are kept without their header lines. Only the first 256 KiB is read (text.go).
//  2. Sentences: paragraphs at blank lines, bullets on their own, ends at . ! ? before an upper-case letter or digit.
//  3. Language: Dutch with three or more Dutch marker words, else English; it chooses titles and splits "en"/"of".
//  4. Dates: the message's date in the household's zone is the reference. Lists ("11 and 25 November"), ranges ("from X to
//     Y", "X tot en met Y"), weekly repeats ("on Wednesdays", "vanaf <date>" with a weekday), "week of <date>" is no
//     day, and a day before the reference day is dropped (sent.go).
//  5. Times: a time after "instead of" is ignored; an arrive-by time (by, before, be there at, uiterlijk, verzamelen)
//     sets arriveBy; of the rest the first starts and the second ends.
//  6. People: groups and first names of the children; the sender card's children; a request to the reader or the reader
//     writing in the first person with an actor verb adds that person; a first person from outside the household is
//     "they" and never a finding; a negation cancels the cue (people.go).
//  7. Per sentence, in order: closed days (closure.go), deadlines and arrive-by (arrive.go), then events (event.go). A
//     sentence's dates and times are used once; a deadline date ("before Friday 6 November") makes no event, and neither
//     does a closure ("school closes at 12:00"): it is no finding, its sentence only claims its dates and times.
//     An event without an event word that falls on another event of the message repeats it and is dropped (same.go).
//  8. Matching against the events the reader sees (match.go): same day, same first word through the synonyms, within
//     30 minutes; a drive cue by the reader marks the instance as needing the car.
//  9. Confidence: event 0.6 plus 0.1 each for a time, an event word, a place and a "for"; invite 1.0. Only 0.6 and above is returned.
//     9b. A calendar file that came with the message (no METHOD, or PUBLISH: a school year, a club season) is one finding that
//     carries its events not yet over; the person picks which to add (ics.go). The message is read for nothing else, and
//     automated mail is read for it too: a file is sent on purpose.
//  10. Not read: automated mail (lang.go Automated), mail with an iMIP REQUEST or CANCEL (the invitation is its finding),
//     and quoted text.
//  11. The thread: a later finding with the same key, or the same invitation (UID) sent again, supersedes the earlier; an
//     event at an invitation's time, or on its day without a time, only mentions it and is left out (same.go); a release (someone outside the household says
//     they will drive on a day) supersedes the reader's car finding of that day (thread.go).
package extract

import "time"

// minConfidence is the lowest confidence that is returned.
const minConfidence = 0.595

// analyze finds the findings of one message and the days outsiders released the reader's car on.
func analyze(m Message, cx *Context, h *household) ([]Finding, []time.Time) {
	a := newAnalysis(m, cx, h)
	if f, ok := a.invite(); ok {
		return []Finding{f}, nil
	}
	if f, ok := a.icsFinding(); ok {
		return []Finding{f}, nil
	}
	if m.Calendar != nil {
		if method := icalMethod(*m.Calendar); method == "REQUEST" || method == "CANCEL" {
			return nil, nil
		}
	}
	if Automated(m) {
		return nil, nil
	}
	a.run()
	out := make([]Finding, 0, len(a.out))
	for _, l := range a.out {
		if l.f.Confidence >= minConfidence {
			out = append(out, l.f)
		}
	}
	return out, a.releases
}

// Find returns the findings of one message, in the order of the sentences they come from (then event, invite).
// The context is read, never kept.
func Find(m Message, cx Context) []Finding {
	fs, _ := analyze(m, &cx, newHousehold(&cx))
	return fs
}

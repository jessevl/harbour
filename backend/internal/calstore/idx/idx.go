// @file idx.go
// @description The index columns that calstore keeps beside an object's text, as one value type shared by the ical and vcard readers and the store.
// Used by: internal/calstore (aliased as calstore.Index), calstore/ical, calstore/vcard.
//
// Every field is derived from the stored text and written only together with it (data rule). The type lives in its
// own package so the readers can return it without importing calstore, which imports them.
package idx

import "time"

// Index holds the columns of one object. Event fields are empty for cards and card fields for events.
type Index struct {
	// Events.
	DTStart, DTEnd, RangeStart, RangeEnd time.Time
	AllDay, Recurs                       bool
	TZID, Summary, Location, Notes       string
	Place, Transp, Status, Class         string
	For                                  []string
	// SourceMessage is the Message-ID of the mail the event was made from (X-HARBOUR-SOURCE), without angle brackets.
	SourceMessage string
	// Cards.
	FN, SortName, Kind, BDay, BDayMD, UserRef, Version string
	Members                                            []string
	Keys                                               []ContactKey // email and phone keys (contacts.md, Duplicates)
}

// ContactKey is one email address or phone number of a card, normalised.
type ContactKey struct{ Kind, Value string }

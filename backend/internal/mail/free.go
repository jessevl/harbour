// @file free.go
// @description Insert a time you're free (compose.md): up to three slots on weekdays 09:00 to 17:00 and Saturdays 10:00 to 16:00 that avoid the busy time of the caller and of the household people among the recipients, found by the calendar's slot engine (calendar.FreeSlots), and the sentence to insert in English or Dutch.
// Used by: routes_compose.go (GET /api/mail/free).
package mail

import (
	"context"
	"fmt"
	"strings"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/household"
)

// Slot is one free stretch.
type Slot struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// FreeResult is the answer of GET /api/mail/free.
type FreeResult struct {
	Slots []Slot `json:"slots"`
	Text  string `json:"text"`
}

var (
	weekdaysEN = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	weekdaysNL = []string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}
	monthsEN   = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	monthsNL   = []string{"januari", "februari", "maart", "april", "mei", "juni", "juli", "augustus", "september", "oktober", "november", "december"}
)

// FreeTimes finds up to three slots of at least minutes in the days from `from`.
func (s *Service) FreeTimes(ctx context.Context, p *household.Person, from string, days, minutes int, people []string, lang string) (FreeResult, error) {
	if _, err := time.ParseInLocation("2006-01-02", from, s.householdZone()); err != nil {
		return FreeResult{}, fieldErr("from", "Give the first day as 2026-11-10.")
	}
	if s.cal == nil {
		return FreeResult{}, fmt.Errorf("the calendar is not available")
	}
	spans, err := s.cal.FreeSlots(ctx, viewerOfPerson(p), calendar.FreeQuery{
		From: from, Days: days, Minutes: minutes, People: people, Max: 3,
		Hours: func(d time.Weekday) (int, int, bool) {
			switch d {
			case time.Sunday:
				return 0, 0, false
			case time.Saturday:
				return 10 * 60, 16 * 60, true
			}
			return 9 * 60, 17 * 60, true
		},
	})
	if err != nil {
		return FreeResult{}, calendar.APIError(err)
	}
	out := FreeResult{Slots: []Slot{}}
	for _, sp := range spans {
		out.Slots = append(out.Slots, Slot{Start: sp.From.Format(time.RFC3339), End: sp.To.Format(time.RFC3339)})
	}
	out.Text = freeText(spans, lang)
	return out, nil
}

// freeText writes the sentence to insert at the cursor.
func freeText(slots []calendar.Span, lang string) string {
	if len(slots) == 0 {
		if lang == "nl" {
			return "Ik heb in die periode helaas geen vrij moment."
		}
		return "I don't have a free moment in that period."
	}
	var parts []string
	for _, sp := range slots {
		a, b := sp.From, sp.To
		if lang == "nl" {
			parts = append(parts, fmt.Sprintf("op %s %d %s van %s tot %s", weekdaysNL[a.Weekday()], a.Day(), monthsNL[a.Month()-1], a.Format("15:04"), b.Format("15:04")))
		} else {
			parts = append(parts, fmt.Sprintf("on %s %d %s from %s to %s", weekdaysEN[a.Weekday()], a.Day(), monthsEN[a.Month()-1], a.Format("15:04"), b.Format("15:04")))
		}
	}
	or, lead := "or", "I'm free"
	if lang == "nl" {
		or, lead = "of", "Ik ben vrij"
	}
	if len(parts) == 1 {
		return lead + " " + parts[0] + "."
	}
	return lead + " " + strings.Join(parts[:len(parts)-1], ", ") + ", " + or + " " + parts[len(parts)-1] + "."
}

// @file homeversion.go
// @description The home page's version from its inputs: the calendar's range version for the day, the care and mail stamps, the meals, the calendar collections, the household and people, and the minute. A caller that has the answer gets 304 before anything is computed.
// Used by: home.go, routes.go.
//
// The page shows where each person is and what is next at the moment of the request, to the minute, so the minute is
// part of the version: within a minute a revalidation is a 304, after it the answer is built again (and is usually the
// same body under a new ETag). Anything the build reads that is not covered by the range version is stamped by name:
// care (Days, Question) through CareToday's optional Stamp, mail's offered findings through MailFacts' optional Stamp,
// dinners (the question looks a week ahead) and the household and people.
package family

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/household"
	"harbour/internal/stamp"
	"harbour/internal/visibility"
)

type stamper interface {
	Stamp(ctx context.Context) (string, error)
}

// HomeVersion is the version Home would answer with. ok is false when it cannot be told cheaply (a care or mail source
// without a stamp, or a bad date); the caller then builds the answer and hashes it.
func (s *Service) HomeVersion(ctx context.Context, p *household.Person, date string) (string, bool) {
	tz, err := s.cal.Zone()
	if err != nil {
		return "", false
	}
	now := calendar.Now().In(tz)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, tz)
	if date != "" {
		if day, err = parseDay(date, "date", tz); err != nil {
			return "", false
		}
	}
	v := visibility.FamilyPage(visibility.ViewerOf(p.Record()))
	rv, err := s.cal.RangeVersion(ctx, v, calendar.RangeQuery{From: day.Format(dateLayout), To: addDays(day, 1).Format(dateLayout)})
	if err != nil {
		return "", false
	}
	parts := []string{rv}
	for _, src := range []any{s.care, s.mail} {
		if src == nil {
			continue
		}
		st, ok := src.(stamper)
		if !ok {
			return "", false
		}
		sv, err := st.Stamp(ctx)
		if err != nil {
			return "", false
		}
		parts = append(parts, sv)
	}
	own, err := stamp.Tables(s.app, "meals", "household", "users")
	if err != nil {
		return "", false
	}
	cols, err := stamp.Collections(s.app)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("home|%v|%s|%s|%s|%s|%s|%s|%d", parts, own, cols, p.ID, p.Role, day.Format(dateLayout), tz, now.Unix()/60)))
	return hex.EncodeToString(sum[:])[:24], true
}

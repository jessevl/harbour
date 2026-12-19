// @file family.go
// @description The family service: Today, Plan dinner's dish suggestions and the family-space settings (docs/api/family.md), over calendar and visibility.
// Used by: internal/server (registerRoutes, the single wiring block); mail calls SetMail and care calls SetCare.
//
// family stores nothing of its own: Today is computed from the range answer, the
// dinners, the birthdays and, once they exist, mail and care. Mail and care arrive through the two small interfaces
// below, so mail and care fill a seam instead of editing this package; until then they are nil and their parts are empty.
package family

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/visibility"
)

// Question is the open question of Today: what the household should look at next.
type Question struct {
	Kind   string `json:"kind"` // care, finding or dinner
	Text   string `json:"text"`
	Date   string `json:"date,omitempty"`
	Thread string `json:"thread,omitempty"`
	Action string `json:"action"` // plan-dinner, open-mail, ...
}

// MailFacts is what mail tells family. Until mail wires it, Today has no finding.
type MailFacts interface {
	// OfferedToday is the oldest finding offered today in the viewer's mail, or nil.
	OfferedToday(ctx context.Context, viewer *core.Record, day time.Time) (*Question, error)
}

// CareToday is what care tells family: a care gap or an unanswered handoff today or tomorrow, or nil, and the days
// of care as a viewer sees them (visibility.RedactCare: a kid's own, the family page under a person), for Today's `where`
// and the family page's `next`.
type CareToday interface {
	Days(ctx context.Context, v visibility.Viewer, from, to time.Time) ([]CareDay, error)
	Question(ctx context.Context, viewer *core.Record, day time.Time) (*Question, error)
}

// Service is the family API.
type Service struct {
	app   core.App
	store *calstore.Store
	vis   *visibility.Service
	cal   *calendar.Service

	mail MailFacts
	care CareToday
}

// New creates the service.
func New(app core.App, store *calstore.Store, vis *visibility.Service, cal *calendar.Service) *Service {
	return &Service{app: app, store: store, vis: vis, cal: cal}
}

// SetMail plugs in mail's facts; call it before the server starts.
func (s *Service) SetMail(m MailFacts) { s.mail = m }

// SetCare plugs in care's facts; call it before the server starts.
func (s *Service) SetCare(c CareToday) { s.care = c }

// ---- shared helpers ------------------------------------------------------------------------------------------------

// versionOf hashes an answer (built with an empty version) into the version that is also its ETag. Hashing the
// answer rather than its inputs keeps it right for things that depend on the clock, such as where someone is now.
func versionOf(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:24], nil
}

// etagMatches compares an If-None-Match header with a version; the quotes and a weak mark are optional.
func etagMatches(header, version string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.Trim(strings.TrimPrefix(strings.TrimSpace(part), "W/"), `"`)
		if part == version {
			return true
		}
	}
	return false
}

// respond writes the answer with its ETag, or 304 when the caller already has this version.
func respond(e *core.RequestEvent, version string, body any) error {
	e.Response.Header().Set("ETag", `"`+version+`"`)
	e.Response.Header().Set("Cache-Control", "private, no-cache")
	if inm := e.Request.Header.Get("If-None-Match"); inm != "" && etagMatches(inm, version) {
		return e.NoContent(http.StatusNotModified)
	}
	return e.JSON(http.StatusOK, body)
}

// fieldsError is a 400 whose data.fields names what is wrong (the shape calendar uses).
func fieldsError(e *core.RequestEvent, message string, fields map[string]string) error {
	return e.JSON(http.StatusBadRequest, map[string]any{"status": http.StatusBadRequest, "message": message, "data": map[string]any{"fields": fields}})
}

// fieldError is a refusal a service function decides itself; the handler turns it into a 400.
type fieldError struct{ Field, Message string }

func (f *fieldError) Error() string { return f.Field + ": " + f.Message }

const dateLayout = "2006-01-02"

// parseDay reads YYYY-MM-DD as midnight in tz; field names the parameter in the error.
func parseDay(s, field string, tz *time.Location) (time.Time, error) {
	t, err := time.ParseInLocation(dateLayout, strings.TrimSpace(s), tz)
	if err != nil || t.Format(dateLayout) != strings.TrimSpace(s) {
		return time.Time{}, &fieldError{field, "must be a date, YYYY-MM-DD"}
	}
	return t, nil
}

// addDays moves a midnight by whole calendar days (DST-safe).
func addDays(t time.Time, n int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+n, 0, 0, 0, 0, t.Location())
}

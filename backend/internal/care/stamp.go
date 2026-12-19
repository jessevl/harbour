// @file stamp.go
// @description Cheap versions of care's inputs: one string that changes whenever a care table, the household, a person or a calendar collection changes, so the Care calendar's sync token and the Care week's ETag cost a few indexed reads instead of a full load and hash.
// Used by: projection.go (Version), week.go (getWeek), family (home, through Stamp).
//
// What the answers read, and what covers it: the care tables, places, the household row (settings, zone, term
// calendar) and the people (roles, names) by table fingerprint plus a counter that every record write through the API
// bumps (two writes in one millisecond leave `updated` equal); the term and places' calendars, the plan's events on the
// Family calendar and the Family book by the collections' modseq. The adults' busy events (the week only) are covered by
// the calendar's own range version for the window, asked through BusyVersioner. A stamp is a superset: it may move
// without the answer moving, never the other way round. The process start salts it, so a new build never matches an old
// ETag.
package care

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/model"
	"harbour/internal/stamp"
)

var processStart = time.Now().UnixNano()

// errNoBusyVersion means the events source cannot version its answer; the caller computes the full answer instead.
var errNoBusyVersion = errors.New("care: the events source has no version")

// stampTables are the tables care's answers are read from (rows.go, load.go) and the people and household around them.
var stampTables = []string{tPlaces, tRules, tOverrides, tClosures, tHandoffs, tMarks, tAway, tAsks, "household", "users"}

// BusyVersioner is what BusyEvents may add: the version of the adults' events in a window at a viewer's level.
type BusyVersioner interface {
	BusyVersion(ctx context.Context, viewer *core.Record, from, to model.Date) (string, error)
}

// watchWrites counts the record writes to the stamped tables, so a stamp moves on a write even inside one millisecond.
func watchWrites(app core.App, n *atomic.Uint64) {
	bump := func(e *core.RecordEvent) error {
		n.Add(1)
		return e.Next()
	}
	app.OnRecordAfterCreateSuccess(stampTables...).BindFunc(bump)
	app.OnRecordAfterUpdateSuccess(stampTables...).BindFunc(bump)
	app.OnRecordAfterDeleteSuccess(stampTables...).BindFunc(bump)
}

// Stamp is the cheap version of everything care reads except the adults' busy events.
func (s *Service) Stamp(_ context.Context) (string, error) {
	t, err := stamp.Tables(s.app, stampTables...)
	if err != nil {
		return "", err
	}
	c, err := stamp.Collections(s.app)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%d|%s|%s", processStart, s.writes.Load(), t, c)))
	return hex.EncodeToString(sum[:])[:24], nil
}

// stampOf salts the stamp with what names one answer (kind, dates, viewer) and, for answers that carry the adults' busy
// events, with their version over [from, to] (empty to skip).
func (s *Service) stampOf(ctx context.Context, viewer *core.Record, salt string, from, to model.Date) (string, error) {
	base, err := s.Stamp(ctx)
	if err != nil {
		return "", err
	}
	busy := ""
	if viewer != nil && s.deps.Events != nil && from != "" {
		if bv, ok := s.deps.Events.(BusyVersioner); ok {
			if limit := from.AddDays(maxEventDays); to > limit {
				to = limit
			}
			if busy, err = bv.BusyVersion(ctx, viewer, from, to); err != nil {
				return "", err
			}
		} else {
			return "", errNoBusyVersion
		}
	}
	sum := sha256.Sum256([]byte(base + "|" + busy + "|" + salt))
	return hex.EncodeToString(sum[:])[:24], nil
}

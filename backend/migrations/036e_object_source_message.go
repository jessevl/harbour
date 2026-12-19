// @file 036e_object_source_message.go
// @description Migration 036e: the index column `sourceMessage` of `dav_objects`, the Message-ID in an event's X-HARBOUR-SOURCE without angle brackets, with a partial index, and a backfill from the stored text of the live events that carry the property. A thread finds its events through it (mail.md, `events`).
// Used by: the migration runner; calstore writes the column from the text on every write. Idempotent; there is no down migration.
//
// The text stays the truth (data rule): the backfill reads it with the same reader calstore uses and writes only the
// index column, so no ETag or modseq changes.
package migrations

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"

	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
)

// sourceMessageIndex is the partial index of `sourceMessage` over live objects.
const sourceMessageIndex = "idx_dav_objects_source"

func init() {
	m.Register(RunObjectSourceMessage, nil)
}

// RunObjectSourceMessage applies migration 036e; it is idempotent (the test runs it twice).
func RunObjectSourceMessage(app core.App) error {
	c, err := app.FindCollectionByNameOrId("dav_objects")
	if err != nil {
		return fmt.Errorf("find dav_objects: %w", err)
	}
	changed := false
	if c.Fields.GetByName("sourceMessage") == nil {
		c.Fields.Add(&core.TextField{Name: "sourceMessage", Max: 998})
		changed = true
	}
	hasIndex := false
	for _, idx := range c.Indexes {
		if strings.Contains(idx, sourceMessageIndex) {
			hasIndex = true
			break
		}
	}
	if !hasIndex {
		c.AddIndex(sourceMessageIndex, false, "`sourceMessage`", "`sourceMessage` != '' AND `deletedAt` = ''")
		changed = true
	}
	if changed {
		if err := app.Save(c); err != nil {
			return fmt.Errorf("036e: save dav_objects: %w", err)
		}
	}
	return backfillSourceMessages(app)
}

type sourceRow struct {
	ID            string `db:"id"`
	Data          string `db:"data"`
	SourceMessage string `db:"sourceMessage"`
}

// backfillSourceMessages sets the column of every live event whose text names a source. Property names are
// case-insensitive in iCalendar, as LIKE is for ASCII, so the filter misses none; a row already right is left alone.
func backfillSourceMessages(app core.App) error {
	var rows []sourceRow
	err := app.DB().NewQuery("SELECT id, data, sourceMessage FROM dav_objects WHERE component = 'VEVENT' AND deletedAt = '' AND data LIKE {:p}").
		Bind(dbx.Params{"p": "%X-HARBOUR-SOURCE%"}).All(&rows)
	if err != nil {
		return fmt.Errorf("036e: list events with a source: %w", err)
	}
	for _, r := range rows {
		root, err := contentline.Parse([]byte(r.Data))
		if err != nil {
			continue // unreadable text keeps an empty column, as a write of it would have been refused
		}
		src := ical.SourceMessage(root)
		if src == r.SourceMessage {
			continue
		}
		if _, err := app.DB().NewQuery("UPDATE dav_objects SET sourceMessage = {:s} WHERE id = {:id}").Bind(dbx.Params{"s": src, "id": r.ID}).Execute(); err != nil {
			return fmt.Errorf("036e: backfill %s: %w", r.ID, err)
		}
	}
	return nil
}

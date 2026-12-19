// @file rezone.go
// @description ReindexTimes: rebuilds the time columns of every stored calendar object from its text with the household's current zone, after the zone changed.
// Used by: internal/zonechange (the household-zone job).
//
// Floating times and dates have no zone of their own: their instants in the index (dtstart, dtend, rangeStart,
// rangeEnd) are read in the household's zone, and so is a TZID nobody knows. When the zone changes those columns
// are stale. They are rebuilt here from the stored text, which does not change: the ETag, the modseq and what a phone
// holds stay, as they do for ReindexSearch. Only rows whose columns differ are written, in batches of their own
// transaction, so a large store does not hold the database for long and a restarted job picks up where the zone is.
package calstore

import (
	"context"
	"fmt"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
)

const reindexBatch = 500

type timesRow struct {
	RowID      int64  `db:"rowid"`
	ID         string `db:"id"`
	Collection string `db:"collection"`
	Data       string `db:"data"`
	DTStart    string `db:"dtstart"`
	DTEnd      string `db:"dtend"`
	RangeStart string `db:"rangeStart"`
	RangeEnd   string `db:"rangeEnd"`
	AllDay     bool   `db:"allDay"`
	Recurs     bool   `db:"recurs"`
}

// ReindexTimes rebuilds the time columns of the live calendar objects with the household's zone as it is now and
// returns the collections in which a row changed. progress is told how many objects of the total were read.
func (s *Store) ReindexTimes(ctx context.Context, progress func(done, total int)) ([]string, error) {
	var total int
	if err := s.app.DB().NewQuery("SELECT COUNT(*) FROM dav_objects WHERE deletedAt = '' AND component != 'VCARD'").Row(&total); err != nil {
		return nil, fmt.Errorf("count calendar objects: %w", err)
	}
	display, _ := s.household(s.app)
	changed := map[string]bool{}
	var after int64
	done := 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("reindex times: %w", err)
		}
		var rows []timesRow
		err := s.app.DB().NewQuery("SELECT rowid, id, collection, data, dtstart, dtend, rangeStart, rangeEnd, allDay, recurs FROM dav_objects " +
			"WHERE deletedAt = '' AND component != 'VCARD' AND rowid > {:after} ORDER BY rowid LIMIT {:n}").
			Bind(dbx.Params{"after": after, "n": reindexBatch}).All(&rows)
		if err != nil {
			return nil, fmt.Errorf("read calendar objects: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		err = s.app.RunInTransaction(func(tx core.App) error {
			for _, r := range rows {
				root, err := contentline.Parse([]byte(r.Data))
				if err != nil {
					continue // stored text always parsed once; an object that no longer does keeps its columns
				}
				ix, err := ical.ReadIndex(root, display)
				if err != nil {
					continue
				}
				p := dbx.Params{"dtstart": fmtTime(ix.DTStart), "dtend": fmtTime(ix.DTEnd), "rangeStart": fmtTime(ix.RangeStart),
					"rangeEnd": fmtTime(ix.RangeEnd), "allDay": ix.AllDay, "recurs": ix.Recurs, "id": r.ID}
				if p["dtstart"] == r.DTStart && p["dtend"] == r.DTEnd && p["rangeStart"] == r.RangeStart && p["rangeEnd"] == r.RangeEnd &&
					ix.AllDay == r.AllDay && ix.Recurs == r.Recurs {
					continue
				}
				_, err = tx.DB().NewQuery("UPDATE dav_objects SET dtstart = {:dtstart}, dtend = {:dtend}, rangeStart = {:rangeStart}, " +
					"rangeEnd = {:rangeEnd}, allDay = {:allDay}, recurs = {:recurs} WHERE id = {:id}").Bind(p).Execute()
				if err != nil {
					return fmt.Errorf("reindex %s: %w", r.ID, err)
				}
				changed[r.Collection] = true
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		after = rows[len(rows)-1].RowID
		done += len(rows)
		if progress != nil {
			progress(min(done, total), total)
		}
	}
	out := make([]string, 0, len(changed))
	for id := range changed {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// @file purge.go
// @description Tombstone purging: the body of the daily dav-purge job; deletes a connector has not pushed are kept.
// Used by: internal/calendar (RegisterJobs registers the job).
package calstore

import (
	"context"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// PurgeTombstones deletes the tombstones older than olderThan and remembers, per collection, the highest modseq it
// purged (purgedModseq): a sync token older than that cannot be answered incrementally and gets a full listing. A
// tombstone a connector has not pushed yet (it still has its connector_items row) stays, however old: purged, its delete
// would never reach the provider and the next pull would bring the object back. It also removes keys and preferences
// whose collection or object no longer exists. It returns the number of tombstones removed.
func (s *Store) PurgeTombstones(ctx context.Context, olderThan time.Duration) (int, error) {
	cutoff := fmtTime(time.Now().Add(-olderThan))
	var purged int
	err := s.app.RunInTransaction(func(tx core.App) error {
		var rows []struct {
			Collection string `db:"collection"`
			Modseq     int64  `db:"modseq"`
		}
		if err := tx.DB().NewQuery(qTombstones()).Bind(dbx.Params{"t": cutoff}).All(&rows); err != nil {
			return fmt.Errorf("find tombstones: %w", err)
		}
		highest := map[string]int64{} // per collection, computed here so the query can use the tombstone index
		for _, r := range rows {
			highest[r.Collection] = max(highest[r.Collection], r.Modseq)
		}
		for coll, m := range highest {
			_, err := tx.DB().NewQuery("UPDATE dav_collections SET purgedModseq = MAX(purgedModseq, {:m}) WHERE id = {:id}").Bind(dbx.Params{"m": m, "id": coll}).Execute()
			if err != nil {
				return fmt.Errorf("record purged modseq: %w", err)
			}
		}
		res, err := tx.DB().NewQuery(qPurgeRows).Bind(dbx.Params{"t": cutoff}).Execute()
		if err != nil {
			return fmt.Errorf("purge tombstones: %w", err)
		}
		n, _ := res.RowsAffected()
		purged = int(n)
		for _, q := range []string{
			"DELETE FROM dav_contact_keys WHERE collection NOT IN (SELECT id FROM dav_collections)",
			"DELETE FROM dav_collection_prefs WHERE collection NOT IN (SELECT id FROM dav_collections)",
		} {
			if _, err := tx.DB().NewQuery(q).Execute(); err != nil {
				return fmt.Errorf("clean orphans: %w", err)
			}
		}
		return nil
	})
	return purged, err
}

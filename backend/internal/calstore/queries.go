// @file queries.go
// @description The SQL of every indexed query of the store, as functions so the query-plan tests run exactly what the store runs.
// Used by: objects.go, put.go, purge.go, deleted.go, queries_test.go.
//
// Partial indexes only apply when the query repeats their condition, so `deletedAt = ”`,
// `bdayMD != ”`, `place != ”`, `sourceMessage != ”` are written as literals here, never bound.
package calstore

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

func qHref(cols string) string {
	return "SELECT " + cols + " FROM dav_objects WHERE collection = {:c} AND href = {:h}"
}

func qUIDLive(cols string) string {
	return "SELECT " + cols + " FROM dav_objects WHERE collection = {:c} AND uid = {:u} AND deletedAt = ''"
}

func qChanges(cols string) string {
	return "SELECT " + cols + " FROM dav_objects WHERE collection = {:c} AND modseq > {:since} ORDER BY modseq LIMIT {:limit}"
}

// qWindow lists live objects of n collections whose span overlaps [from, to).
func qWindow(cols string, n int) string {
	return "SELECT " + cols + " FROM dav_objects WHERE collection IN (" + placeholders("c", n) + ") AND deletedAt = '' AND rangeStart < {:to} AND rangeEnd > {:from} ORDER BY rangeStart, id"
}

func qByUID(cols string) string {
	return "SELECT " + cols + " FROM dav_objects WHERE uid = {:u} AND deletedAt = ''"
}

func qBirthdays(cols string) string {
	return "SELECT " + cols + " FROM dav_objects WHERE bdayMD BETWEEN {:a} AND {:b} AND bdayMD != '' AND deletedAt = '' ORDER BY bdayMD, id"
}

func qPlace(cols string) string {
	return "SELECT " + cols + " FROM dav_objects WHERE place = {:p} AND place != '' AND deletedAt = '' ORDER BY rangeStart, id"
}

// qBySource lists the live events made from any of n messages (X-HARBOUR-SOURCE).
func qBySource(cols string, n int) string {
	return "SELECT " + cols + " FROM dav_objects WHERE sourceMessage IN (" + placeholders("m", n) + ") AND sourceMessage != '' AND deletedAt = '' ORDER BY rangeStart, id"
}

const qFolderCount = "SELECT COUNT(*) FROM dav_objects WHERE folder = {:f} AND folder != '' AND deletedAt = ''"

// qUnpushed keeps a tombstone whose delete a connector has not sent yet: its connector_items row is still there (the
// push of a delete, and a pull's own delete, drop it). The lookup is by connector_items' primary key.
const qUnpushed = " AND NOT EXISTS (SELECT 1 FROM connector_items i WHERE i.collection = dav_objects.collection AND i.href = dav_objects.href)"

func qTombstones() string {
	return "SELECT collection, modseq FROM dav_objects WHERE deletedAt != '' AND deletedAt < {:t}" + qUnpushed
}

const qPurgeRows = "DELETE FROM dav_objects WHERE deletedAt != '' AND deletedAt < {:t}" + qUnpushed

// deletedCols are the columns of deleted_objects as deletedRow reads them.
const deletedCols = "id, object, collection, href, uid, data, deletedBy, via, deletedAt"

// qDeletedIn lists the kept copies of n collections deleted at or after {:since}, newest first.
func qDeletedIn(n int) string {
	return "SELECT " + deletedCols + " FROM deleted_objects WHERE collection IN (" + placeholders("c", n) + ") AND deletedAt >= {:since} ORDER BY deletedAt DESC, id LIMIT {:limit}"
}

const qDeletedByID = "SELECT " + deletedCols + " FROM deleted_objects WHERE id = {:id}"

// qDeletedOfObject is the newest kept copy of one object: what Undo restores.
const qDeletedOfObject = "SELECT " + deletedCols + " FROM deleted_objects WHERE object = {:o} ORDER BY deletedAt DESC LIMIT 1"

const qPurgeDeleted = "DELETE FROM deleted_objects WHERE deletedAt < {:t}"

const qKeysByValue = "SELECT object, collection, kind FROM dav_contact_keys WHERE value = {:v}"

// qSearch finds objects by words. With ranged it keeps those whose span [rangeStart, rangeEnd) overlaps [{:from}, {:to}), so
// a search for the past or the future leaves the other half out in SQL.
func qSearch(cols string, n int, ranged bool) string {
	range_ := ""
	if ranged {
		range_ = " AND o.rangeStart < {:to} AND o.rangeEnd > {:from}"
	}
	return "SELECT " + cols + " FROM dav_objects_fts f JOIN dav_objects o ON o.rowid = f.rowid WHERE dav_objects_fts MATCH {:q} AND o.collection IN (" +
		placeholders("c", n) + ") AND o.deletedAt = ''" + range_ + " ORDER BY f.rank LIMIT {:limit}"
}

func placeholders(prefix string, n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fmt.Sprintf("{:%s%d}", prefix, i)
	}
	return strings.Join(parts, ", ")
}

func bindList(p dbx.Params, prefix string, values []string) dbx.Params {
	for i, v := range values {
		p[fmt.Sprintf("%s%d", prefix, i)] = v
	}
	return p
}

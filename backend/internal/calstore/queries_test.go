// @file queries_test.go
// @description Query-plan tests: every indexed query of the store runs the SQL the store runs and must use its index.
package calstore

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/testutil"
)

func TestEveryQueryUsesItsIndex(t *testing.T) {
	e := newEnv(t)
	// A few hundred rows so the planner's choice does not depend on an empty table.
	ctx := context.Background()
	for i := 0; i < 40; i++ {
		e.put(t, fmt.Sprintf("e%d.ics", i), ics(fmt.Sprintf("u%d", i), "x", "RRULE:FREQ=WEEKLY\r\nX-HARBOUR-PLACE:urn:uuid:p\r\n"+fmt.Sprintf("X-HARBOUR-SOURCE:<m%d@x>\r\n", i)), PutOptions{})
	}
	for i := 0; i < 10; i++ {
		if err := e.store.DeleteKeeping(ctx, e.family.ID, fmt.Sprintf("e%d.ics", 30+i), "", Deleter{Via: "api"}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 20; i++ {
		if _, err := e.store.Put(ctx, e.book.ID, fmt.Sprintf("c%d.vcf", i), vcf(fmt.Sprintf("00000000-0000-4000-8000-%012d", i), "Card", "BDAY:2018-12-02\r\nEMAIL:a@b.nl\r\n"), PutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	cols := objectCols("", true)
	two := bindList(dbx.Params{"from": "2026-11-01 00:00:00.000Z", "to": "2026-12-01 00:00:00.000Z"}, "c", []string{e.family.ID, "other"})

	cases := []struct {
		name, sql string
		params    dbx.Params
		index     string
	}{
		{"by href", qHref(cols), dbx.Params{"c": e.family.ID, "h": "e1.ics"}, "idx_dav_objects_href"},
		{"live by uid in a collection", qUIDLive(cols), dbx.Params{"c": e.family.ID, "u": "u1"}, "idx_dav_objects_uid_live"},
		{"changes since a modseq", qChanges(cols), dbx.Params{"c": e.family.ID, "since": 5, "limit": 100}, "idx_dav_objects_modseq"},
		{"window over collections", qWindow(cols, 2), two, "idx_dav_objects_range"},
		{"by uid across collections", qByUID(cols), dbx.Params{"u": "u1"}, "idx_dav_objects_uid"},
		{"birthdays", qBirthdays(cols), dbx.Params{"a": "11-01", "b": "12-31"}, "idx_dav_objects_bday"},
		{"by place", qPlace(cols), dbx.Params{"p": "urn:uuid:p"}, "idx_dav_objects_place"},
		{"by source message", qBySource(cols, 2), dbx.Params{"m0": "a@b", "m1": "c@d"}, "idx_dav_objects_source"},
		{"folder counts", qFolderCount, dbx.Params{"f": "f1"}, "idx_dav_objects_folder"},
		{"tombstones to purge", qTombstones(), dbx.Params{"t": "2026-01-01 00:00:00.000Z"}, "idx_dav_objects_tombstones"},
		{"purge delete", "SELECT id FROM dav_objects WHERE deletedAt != '' AND deletedAt < {:t}" + qUnpushed, dbx.Params{"t": "2026-01-01 00:00:00.000Z"}, "idx_dav_objects_tombstones"},
		{"contact keys by value", qKeysByValue, dbx.Params{"v": "a@b.nl"}, "idx_dav_contact_keys_value"},
		{"recently deleted of calendars", qDeletedIn(2), bindList(dbx.Params{"since": "2026-10-01 00:00:00.000Z", "limit": 200}, "c", []string{e.family.ID, "other"}), "idx_deleted_objects_collection"},
		{"newest copy of an object", qDeletedOfObject, dbx.Params{"o": "x"}, "idx_deleted_objects_object"},
		{"deleted copies to purge", "SELECT id FROM deleted_objects WHERE deletedAt < {:t}", dbx.Params{"t": "2026-10-01 00:00:00.000Z"}, "idx_deleted_objects_at"},
	}
	for _, c := range cases {
		plan := testutil.ExplainPlan(t, e.app, c.sql, c.params)
		if strings.Contains(c.sql, "connector_items") && (!strings.Contains(plan, "SEARCH i USING PRIMARY KEY") || strings.Contains(plan, "SCAN i")) {
			t.Errorf("%s does not look the item up by its key:\n%s", c.name, plan)
		}
		if !strings.Contains(plan, c.index) {
			t.Errorf("%s does not use %s:\n%s", c.name, c.index, plan)
		}
		if (strings.Contains(plan, "SCAN dav_objects") || strings.Contains(plan, "SCAN deleted_objects")) && !strings.Contains(plan, "USING") {
			t.Errorf("%s scans the table:\n%s", c.name, plan)
		}
	}
}

func TestSearchUsesTheFullTextIndexNotATableScan(t *testing.T) {
	e := newEnv(t)
	plan := testutil.ExplainPlan(t, e.app, qSearch(objectCols("o.", true), 2, false), bindList(dbx.Params{"q": `"x"*`, "limit": 10}, "c", []string{"a", "b"}))
	if !strings.Contains(plan, "VIRTUAL TABLE INDEX") || !strings.Contains(plan, "SEARCH o USING INTEGER PRIMARY KEY") {
		t.Errorf("search plan:\n%s", plan)
	}
}

func TestRangedSearchStillUsesTheFullTextIndex(t *testing.T) {
	e := newEnv(t)
	p := bindList(dbx.Params{"q": `"x"*`, "limit": 10, "from": "2026-11-01 00:00:00.000Z", "to": "2026-12-01 00:00:00.000Z"}, "c", []string{"a", "b"})
	plan := testutil.ExplainPlan(t, e.app, qSearch(objectCols("o.", true), 2, true), p)
	if !strings.Contains(plan, "VIRTUAL TABLE INDEX") || !strings.Contains(plan, "SEARCH o USING INTEGER PRIMARY KEY") {
		t.Errorf("ranged search plan:\n%s", plan)
	}
}
